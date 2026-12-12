package house

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"go.uber.org/zap"
)

// 房源状态变更的审计留痕（规格 §10.3「房源下架必须有审计记录」）。
//
// 这几个方法都是 best-effort：审计失败不让状态变更失败。
// 和权益到期下架、房东自助下架不同——那两条路径的审计写在事务里，
// 因为它们是单条操作，回滚代价小且语义清晰。
//
// 批量路径不能这么做：一次改 50 套房源，其中一条审计写失败就整批回滚，
// 用户会看到"批量下架失败"而完全不知道原因，重试大概率在同一条上
// 再失败一次。所以这里选择让状态变更先成功。

// statusSnapshot 读出这批房源变更前的状态。
//
// 返回 map 而不是切片：调用方要按 ID 查，切片还得自己建索引。
// 读失败返回空 map 而不是报错——审计拿不到前值最多少记一个字段，
// 不该因此拦住状态变更。
func (service *ResourceService) statusSnapshot(ids []uint) map[uint]string {
	result := make(map[uint]string, len(ids))
	if len(ids) == 0 || global.GVA_DB == nil {
		return result
	}

	type row struct {
		ID     uint
		Status string
	}
	var rows []row
	err := global.GVA_DB.Model(&house.Resource{}).
		Select("id, status").
		Where("id IN ?", ids).
		Find(&rows).Error
	if err != nil {
		global.GVA_LOG.Error("读取房源变更前状态失败，审计将缺少前值", zap.Error(err))
		return result
	}
	for _, r := range rows {
		result[r.ID] = r.Status
	}
	return result
}

// recordStateAudit 记录批量状态变更。
//
// 只记真正变了状态的房源。没变的不记是刻意的：
// 批量上架 50 套里有 48 套本来就在架，全记下来会让审计表里
// 充满无意义的 on_shelf → on_shelf，真正的状态变更被淹没在里面。
func (service *ResourceService) recordStateAudit(ids []uint, beforeStates map[uint]string, afterState string) {
	eventType := auditModel.EventResourceOnShelf
	reasonText := "上架"
	if afterState != house.ResourceStatusOnShelf {
		eventType = auditModel.EventResourceOffShelf
		reasonText = "下架"
	}

	recorder := auditService.RecorderService{}
	events := make([]auditService.Event, 0, len(ids))
	for _, id := range ids {
		before := beforeStates[id]
		if before == afterState {
			continue
		}
		events = append(events, auditService.Event{
			EventType:   eventType,
			ObjectType:  auditModel.ObjectResource,
			ObjectID:    id,
			BeforeState: before,
			AfterState:  afterState,
			ReasonText:  reasonText,
			// 操作人和来源这里填不出来：SetState 是 service 层方法，
			// 拿不到请求上下文。经纪人自助、后台运营、定时任务都会调它。
			//
			// 留空而不是猜：审计里写错操作人比留空更糟——
			// 追责会追到错误的人身上。要补上的话得让 API 层把身份传进来，
			// 那是个跨 7 个调用方的签名改动，不在本次范围内。
			// 请求级留痕由 middleware.OperationRecord 覆盖。
		})
	}
	recorder.RecordBatchQuietly(events)
}

// approvalSnapshot 读出这批房源变更前的审批状态。
func (service *ResourceService) approvalSnapshot(ids []uint) map[uint]string {
	result := make(map[uint]string, len(ids))
	if len(ids) == 0 || global.GVA_DB == nil {
		return result
	}

	type row struct {
		ID             uint
		ApprovalStatus string
	}
	var rows []row
	err := global.GVA_DB.Model(&house.Resource{}).
		Select("id, approval_status").
		Where("id IN ?", ids).
		Find(&rows).Error
	if err != nil {
		global.GVA_LOG.Error("读取房源变更前审批状态失败，审计将缺少前值", zap.Error(err))
		return result
	}
	for _, r := range rows {
		result[r.ID] = r.ApprovalStatus
	}
	return result
}

// recordApprovalAudit 记录批量审核结果（R-08：驳回原因要能追溯）。
//
// 通过和驳回分成两种事件类型而不是共用一个带状态字段的事件：
// 后台最常问的问题是"最近驳回了哪些房源"，分开之后按事件类型就能筛，
// 共用的话每次都要带上状态条件，而且容易漏。
func (service *ResourceService) recordApprovalAudit(ids []uint, beforeApprovals map[uint]string, afterApproval string, reasonCode, reasonText string) {
	eventType := auditModel.EventResourceApproved
	defaultReasonText := "审核通过"
	if afterApproval != house.ResourceApprovalPassed {
		eventType = auditModel.EventResourceRejected
		defaultReasonText = "审核驳回"
	}

	recorder := auditService.RecorderService{}
	events := make([]auditService.Event, 0, len(ids))
	for _, id := range ids {
		before := beforeApprovals[id]
		if before == afterApproval {
			continue
		}
		eventReasonText := defaultReasonText
		if afterApproval == house.ResourceApprovalRejected {
			eventReasonText = house.RejectReasonLabel(reasonCode)
			if reasonText != "" {
				eventReasonText += "：" + reasonText
			}
		}
		events = append(events, auditService.Event{
			EventType:   eventType,
			ObjectType:  auditModel.ObjectResource,
			ObjectID:    id,
			Source:      auditModel.SourceAdmin,
			BeforeState: before,
			AfterState:  afterApproval,
			ReasonText:  eventReasonText,
			Reason:      reasonCode,
			Detail:      map[string]string{"reasonCode": reasonCode, "reasonText": reasonText},
		})
	}
	recorder.RecordBatchQuietly(events)
}
