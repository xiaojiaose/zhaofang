package house

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"gorm.io/gorm"
)

// 权益到期引起的房源下架和取消推广（规格「权益批次到期与关联房源下架」）。
//
// 为什么不复用 SetState：那个方法按 ID 批量改状态，不写下架原因，
// 也不区分"下架"和"只取消推广"。权益到期要写明 off_shelf_reason，
// 否则后台看到一堆没有原因的下架房源，没法解释为什么。
//
// 这两个方法放在 house 包而不是 membership 包：它们动的是房源表，
// 而房源的下架语义（虚拟号解绑、推广位释放、索引同步）都在这个包里。
// 反过来让 membership 包直接改房源表，会出现两处各写一半下架逻辑。

// OffShelfByEntitlementExpiry 因权益批次到期下架房源。
//
// 一套房源一个事务（规格明确要求不能只执行一条批量 SQL）：
// 每套房源都要产生下架记录、推广释放、虚拟号解绑。
// 几百套房源放一个事务里会把锁持有几十秒，期间所有上下架都被阻塞。
//
// 返回是否真的下架了。已经是下架状态时返回 false 且不报错——
// 到期任务会重试，重复调用必须是幂等成功。
func (service *ResourceService) OffShelfByEntitlementExpiry(resourceID uint, reason string) (bool, error) {
	if resourceID == 0 {
		return false, errors.New("请指定房源")
	}
	if reason == "" {
		reason = house.OffShelfReasonEntitlementExpired
	}

	var changed bool
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 条件更新 + RowsAffected：并发的手工下架和到期下架里只有一个生效，
		// 不会把对方的下架原因覆盖掉。
		result := tx.Model(&house.Resource{}).
			Where("id = ? AND status = ?", resourceID, house.ResourceStatusOnShelf).
			Updates(map[string]interface{}{
				"status":           house.ResourceStatusOffShelf,
				"off_shelf_reason": reason,
				"off_shelf_source": "system",
				"updated_last_at":  time.Now(),
				// 下架即释放推广位，和到期下架、房东自助下架同一个口径。
				"is_promoted": false,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			// 已经下架了。不是错误。
			return nil
		}
		changed = true

		// 审计写在事务里：§10.3 要求房源下架必须有审计记录。
		// 放在事务外的话，写失败时房源已经下架，记录永久缺失——
		// 而这条路径是系统自动触发的，没有任何请求日志能替代它。
		recorder := auditService.RecorderService{}
		err := recorder.Record(tx, auditService.Event{
			EventType:    auditModel.EventResourceOffShelf,
			ObjectType:   auditModel.ObjectResource,
			ObjectID:     resourceID,
			OperatorType: auditModel.OperatorSystem,
			Source:       auditModel.SourceTimer,
			BeforeState:  house.ResourceStatusOnShelf,
			AfterState:   house.ResourceStatusOffShelf,
			Reason:       reason,
			ReasonText:   "权益批次到期且无法迁移到其他批次",
		})
		if err != nil {
			return err
		}

		// R-11：下架和虚拟号失效是一个整体，挂在同一个事务上。
		// 不能出现"下架了但电话还能拨"的中间态。
		virtual := VirtualNumberService{}
		return virtual.ReleaseByResource(tx, resourceID, "权益到期下架")
	})
	if err != nil {
		return false, err
	}

	if changed {
		// 索引同步失败不回滚：房源确实已经下架了，
		// 这里只是索引滞后，下一轮任务或后续编辑会把它带上。
		if err := service.SyncIndexByIDs([]uint{resourceID}); err != nil {
			global.GVA_LOG.Error("权益到期下架后同步搜索索引失败")
		}
	}
	return changed, nil
}

// CancelPromotionByEntitlementExpiry 因推广位批次到期取消推广。
//
// 和下架的区别：房源保持在架，只是不再排前、不带"急租"标签。
// 推广位到期不该下架房源——房源本身还占着有效的录入槽位，
// 下架它等于因为推广过期而惩罚了一个正常房源。
func (service *ResourceService) CancelPromotionByEntitlementExpiry(resourceID uint) (bool, error) {
	if resourceID == 0 {
		return false, errors.New("请指定房源")
	}

	result := global.GVA_DB.Model(&house.Resource{}).
		Where("id = ? AND is_promoted = ?", resourceID, true).
		Updates(map[string]interface{}{
			"is_promoted": false,
			// promoted_at 不清空：保留用于追溯这套房源推广过多久。
			"updated_last_at": time.Now(),
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}

	// 取消推广的审计用 Quietly：房源没有下架，状态变化只影响排序，
	// 写失败不值得让整个取消动作回滚然后下一轮重试。
	recorder := auditService.RecorderService{}
	recorder.RecordQuietly(auditService.Event{
		EventType:    auditModel.EventEntitlementExpired,
		ObjectType:   auditModel.ObjectResource,
		ObjectID:     resourceID,
		OperatorType: auditModel.OperatorSystem,
		Source:       auditModel.SourceTimer,
		BeforeState:  "promoted",
		AfterState:   "not_promoted",
		Reason:       "promotion_entitlement_expired",
		ReasonText:   "推广位批次到期，房源保持在架",
	})

	// R-04：推广状态参与排序，必须同步索引。
	// 不同步的话房源会继续排在列表前部，推广过期等于没过期。
	if err := service.SyncIndexByIDs([]uint{resourceID}); err != nil {
		global.GVA_LOG.Error("取消推广后同步搜索索引失败")
	}
	return true, nil
}
