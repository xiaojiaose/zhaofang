package audit

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/audit"
)

// 审计查询（规格 §8.2「操作记录」）。
//
// 写接口在 recorder.go。分成两个文件是因为两者的使用场景完全不同：
// 写是业务路径上的旁路动作（失败不该影响业务），
// 读是后台的排查工具（失败就该报错让人看到）。

// QueryRequest 审计查询条件。
//
// 全部可选。都不填就是按时间倒序翻全表——这是最常用的方式
// （"最近发生了什么"），不该要求必填任何条件。
type QueryRequest struct {
	// ObjectType / ObjectID 按对象查。
	//
	// 这是最主要的查询方式："这套房源经历了什么"。
	// 两者配合走 idx_audit_object 复合索引。
	ObjectType string `json:"objectType"`
	ObjectID   uint   `json:"objectId"`

	EventType  string `json:"eventType"`
	OperatorID uint   `json:"operatorId"`
	Source     string `json:"source"`
	Reason     string `json:"reason"`
	RequestID  string `json:"requestId"`

	// Start / End 发生时间区间，半开 [Start, End)。
	// 和数据中心统计同一个口径，避免两处对"一天"的理解不一致。
	Start *time.Time `json:"-"`
	End   *time.Time `json:"-"`

	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

type QueryService struct{}

// Query 按条件翻审计记录。
func (service *QueryService) Query(req QueryRequest) ([]audit.AuditEvent, int64, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 200 {
		// 上限 200：审计记录的 Detail 是 text 字段，
		// 一页拉几千条会把几兆 JSON 读进内存再序列化出去。
		req.PageSize = 20
	}

	db := global.GVA_DB.Model(&audit.AuditEvent{})

	// ObjectID 必须配合 ObjectType 才有意义：ID 是各表自己的自增值，
	// 房源 123 和收款 123 是两个完全不同的东西。
	// 只传 ID 不传类型会把它们混在一起返回。
	if req.ObjectType != "" {
		db = db.Where("object_type = ?", req.ObjectType)
		if req.ObjectID != 0 {
			db = db.Where("object_id = ?", req.ObjectID)
		}
	}
	if req.EventType != "" {
		db = db.Where("event_type = ?", req.EventType)
	}
	if req.OperatorID != 0 {
		db = db.Where("operator_id = ?", req.OperatorID)
	}
	if req.Source != "" {
		db = db.Where("source = ?", req.Source)
	}
	if req.Reason != "" {
		db = db.Where("reason = ?", req.Reason)
	}
	if req.RequestID != "" {
		db = db.Where("request_id = ?", req.RequestID)
	}
	if req.Start != nil {
		db = db.Where("occurred_at >= ?", *req.Start)
	}
	if req.End != nil {
		db = db.Where("occurred_at < ?", *req.End)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []audit.AuditEvent
	// 按 occurred_at 倒序，id 兜底。
	//
	// 必须有 id 兜底：批量写入的审计（一次下架 50 套房源）
	// occurred_at 完全相同，只按它排序时翻页会出现重复和遗漏——
	// 第 1 页和第 2 页可能包含同一条记录。
	err := db.Order("occurred_at desc, id desc").
		Offset((req.Page - 1) * req.PageSize).
		Limit(req.PageSize).
		Find(&list).Error
	return list, total, err
}

// ObjectTimeline 取某个对象的完整事件时间线。
//
// 和 Query 的区别：这个按时间正序返回，不分页。
// 排查单个对象时要的是"从头到尾发生了什么"，倒序读起来是反的，
// 而分页会让人需要翻到最后一页才能看到最早的事件。
//
// limit 兜底防止单个对象有异常多的事件（比如一套房源被反复上下架几千次）。
func (service *QueryService) ObjectTimeline(objectType string, objectID uint, limit int) ([]audit.AuditEvent, error) {
	if objectType == "" || objectID == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}

	var list []audit.AuditEvent
	err := global.GVA_DB.
		Where("object_type = ? AND object_id = ?", objectType, objectID).
		Order("occurred_at asc, id asc").
		Limit(limit).
		Find(&list).Error
	return list, err
}
