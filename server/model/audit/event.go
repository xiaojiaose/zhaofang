package audit

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 业务审计事件（规格 §8.2「操作记录」、§10.3「联系方式授权和房源下架必须有审计记录」）。
//
// 为什么不复用 sys_operation_records：那张表由 middleware.OperationRecord 写，
// 记的是 HTTP 请求本身（IP、路径、Body、响应）。它拿不到两类东西：
//
//  1. 定时任务触发的动作。房源到期下架、权益批次到期下架、邀约过期
//     都没有 HTTP 请求，中间件根本不会执行。而这几条恰好是房源下架
//     最主要的来源——只靠中间件，审计里会缺掉大部分下架记录。
//  2. 业务语义。中间件只能记下"POST /house/admin/off-shelf 返回 200"，
//     记不出"哪套房源从在架变成下架、因为什么原因、谁操作的"。
//     排查"这套房怎么没了"时，前者帮不上忙。
//
// 所以这张表是业务层主动写的，和中间件并存：中间件负责请求级留痕，
// 这张表负责业务动作留痕。两者都保留，因为排查方向不同——
// 一个回答"谁调了什么接口"，一个回答"这个对象经历了什么"。
//
// 这个包刻意不 import 任何其他 model 包：审计要被 house、membership、
// human 和 task 多方写入，一旦反向依赖其中任何一个就会出现 import 环。
type AuditEvent struct {
	global.GVA_MODEL

	// EventType 事件类型，取值见 Event*。
	EventType string `json:"eventType" gorm:"size:64;index:idx_audit_object,priority:3;comment:事件类型"`

	// ObjectType / ObjectID 被操作的对象。
	// 分成两个字段而不是拼成字符串：按对象查历史是最主要的查询方式
	//（"这套房源经历了什么"），拼字符串没法走索引。
	ObjectType string `json:"objectType" gorm:"size:32;index:idx_audit_object,priority:1;comment:对象类型"`
	ObjectID   uint   `json:"objectId" gorm:"index:idx_audit_object,priority:2;comment:对象ID"`

	// OperatorID 操作人。系统动作为 0。
	//
	// 必须配合 OperatorType 一起读：经纪人 ID 来自 sys_users，
	// 房东 ID 来自 wx_users，两张表各自自增，ID 会撞。
	// 只存 OperatorID 的话，审计记录里的"用户 123"指谁是不确定的。
	OperatorID uint `json:"operatorId" gorm:"index;comment:操作人ID"`
	// OperatorType 操作人类型，取值见 Operator*。
	OperatorType string `json:"operatorType" gorm:"size:32;comment:操作人类型"`

	// Source 触发来源，取值见 Source*。
	//
	// 和 OperatorType 不是一回事：后台运营下架是 operator=admin + source=admin，
	// 定时任务下架是 operator=system + source=timer，
	// 而经纪人自己在小程序下架是 operator=agent + source=api。
	// 合成一个字段的话，"运营在后台点的"和"任务自动跑的"就分不开了，
	// 而这正是追责时第一个要问的问题。
	Source string `json:"source" gorm:"size:32;index;comment:触发来源"`

	// BeforeState / AfterState 前后状态。
	// 规格明确要求记录前后状态——只记"下架了"没法判断这次操作是否真的生效，
	// 也看不出重复操作（两条都是 on_shelf → off_shelf 说明有一条是无效重试）。
	BeforeState string `json:"beforeState" gorm:"size:64;comment:操作前状态"`
	AfterState  string `json:"afterState" gorm:"size:64;comment:操作后状态"`

	// Reason 原因码，ReasonText 原因文本。
	// 原因码用于统计（后台要按下架原因分组），文本用于展示。
	Reason     string `json:"reason" gorm:"size:64;index;comment:原因码"`
	ReasonText string `json:"reasonText" gorm:"size:255;comment:原因说明"`

	// Detail 补充信息（JSON）。
	//
	// 刻意是自由格式：不同事件要记的东西差别很大（下架要记签约周期，
	// 权益到期要记批次 ID 和迁移结果）。为每种事件加专用列会让这张表
	// 长出几十个大部分为空的字段，而且每加一种事件都要改表结构。
	//
	// 代价是不能按 Detail 内容做索引查询。可以接受——审计是按对象
	// 和时间查的，Detail 只在打开单条记录时看。
	Detail string `json:"detail" gorm:"type:text;comment:补充信息JSON"`

	// RequestID 请求号，用于把一次请求里的多条审计串起来（规格 §8.2 要求）。
	// 系统动作填任务的单轮标识。
	RequestID string `json:"requestId" gorm:"size:64;index;comment:请求号"`

	// OccurredAt 事件发生时间。
	//
	// 和 CreatedAt 分开：补写历史审计时（比如迁移脚本回填）
	// CreatedAt 是写入时间，而统计和排查要的是动作真正发生的时间。
	OccurredAt time.Time `json:"occurredAt" gorm:"index;comment:发生时间"`
}

func (AuditEvent) TableName() string {
	return "audit_events"
}
