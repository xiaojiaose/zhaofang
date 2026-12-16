package audit

import (
	"encoding/json"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 审计写入服务。
//
// 这个包只写一张表，刻意不 import 任何业务 model 包——
// house、membership、human 和 task 都要写审计，反向依赖任何一个都会成环。

type RecorderService struct{}

// Event 一条待写入的审计事件。
//
// 单独定义一个入参结构而不是直接传 model：
// Detail 在业务侧是任意结构（下架带签约周期，权益到期带批次 ID），
// 让调用方自己 json.Marshal 会出现有人传了结构体、有人传了字符串、
// 有人忘了处理 error 的局面。这里统一收口。
type Event struct {
	EventType  string
	ObjectType string
	ObjectID   uint

	OperatorID   uint
	OperatorType string
	Source       string

	BeforeState string
	AfterState  string
	Reason      string
	ReasonText  string

	// Detail 任意可序列化结构。nil 表示不记。
	Detail interface{}

	RequestID string
	// OccurredAt 留零值时取当前时间。
	OccurredAt time.Time
}

// Record 写一条审计。
//
// tx 允许传 nil（用全局连接）。传入调用方已有的事务是推荐用法：
// 规格 §10.3 要求联系方式授权和房源下架"必须有审计记录"，
// 在同一个事务里写才能真正保证「动作发生了就一定有审计」——
// 分开写的话，审计失败时动作已经提交，记录永久缺失。
//
// 返回 error 由调用方决定如何处理。在事务内调用时应该让它冒泡
// 导致回滚；批量路径用 RecordQuietly。
func (service *RecorderService) Record(tx *gorm.DB, event Event) error {
	record, err := buildRecord(event)
	if err != nil {
		return err
	}
	db := tx
	if db == nil {
		db = global.GVA_DB
	}
	if db == nil {
		// 迁移脚本或单测环境下可能还没初始化连接。
		// 静默跳过而不是 panic——审计不该是启动期的硬依赖。
		return nil
	}
	return db.Create(record).Error
}

// RecordQuietly 写一条审计，失败只记日志。
//
// 用于定时任务这类批量路径：一轮要处理上百个对象，
// 其中一条审计写失败不该让整轮回滚——那样会导致已经处理好的
// 对象被反复重做，而且下一轮大概率在同一条上再失败一次，
// 任务就永远跑不完了。
//
// 代价是这些路径上的审计不是强保证。可以接受的前提是：
// 批量路径处理的是系统动作，对象的最终状态本身就在业务表里
// （房源的 status 和 off_shelf_reason），审计缺一条不影响定位，
// 只是少了一条时间线记录。
func (service *RecorderService) RecordQuietly(event Event) {
	if err := service.Record(nil, event); err != nil {
		global.GVA_LOG.Error("写审计事件失败",
			zap.String("eventType", event.EventType),
			zap.String("objectType", event.ObjectType),
			zap.Uint("objectID", event.ObjectID),
			zap.Error(err))
	}
}

// RecordBatchQuietly 批量写审计，失败只记日志。
//
// 一次 INSERT 写多条，用于定时任务一轮处理完之后统一落审计。
// 逐条写的话，处理 100 个房源要发 100 次 INSERT，
// 任务耗时会被审计写入主导。
func (service *RecorderService) RecordBatchQuietly(events []Event) {
	if len(events) == 0 {
		return
	}
	records := make([]*audit.AuditEvent, 0, len(events))
	for _, event := range events {
		record, err := buildRecord(event)
		if err != nil {
			global.GVA_LOG.Error("构造审计事件失败",
				zap.String("eventType", event.EventType), zap.Error(err))
			continue
		}
		records = append(records, record)
	}
	if len(records) == 0 || global.GVA_DB == nil {
		return
	}
	if err := global.GVA_DB.Create(&records).Error; err != nil {
		global.GVA_LOG.Error("批量写审计事件失败",
			zap.Int("count", len(records)), zap.Error(err))
	}
}

func buildRecord(event Event) (*audit.AuditEvent, error) {
	occurredAt := event.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now()
	}

	detail := ""
	if event.Detail != nil {
		raw, err := json.Marshal(event.Detail)
		if err != nil {
			return nil, err
		}
		detail = string(raw)
	}

	operatorType := event.OperatorType
	if operatorType == "" {
		// 没指定操作人类型时按 OperatorID 推断。
		//
		// 只有"有 ID 但没说类型"是真正的疏漏，这里不猜 agent 还是 landlord——
		// 猜错比留空更糟：审计里写着"房东 123 下架了房源"，而实际是经纪人，
		// 追责会追到错误的人身上。所以留空，让查询方知道这条记录类型不明。
		if event.OperatorID == 0 {
			operatorType = audit.OperatorSystem
		}
	}

	return &audit.AuditEvent{
		EventType:    event.EventType,
		ObjectType:   event.ObjectType,
		ObjectID:     event.ObjectID,
		OperatorID:   event.OperatorID,
		OperatorType: operatorType,
		Source:       event.Source,
		BeforeState:  event.BeforeState,
		AfterState:   event.AfterState,
		Reason:       event.Reason,
		ReasonText:   event.ReasonText,
		Detail:       detail,
		RequestID:    event.RequestID,
		OccurredAt:   occurredAt,
	}, nil
}
