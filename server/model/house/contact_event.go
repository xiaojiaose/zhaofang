package house

import (
	"time"
)

// R-24：联系方式查看的幂等事件表。
//
// 这张表存「谁在什么时候解锁了哪套房源的联系方式」，一次解锁一行。
// 它有两个用途，不只是流水：
//  1. 24 小时内重复查看不重复扣次——靠查这张表的有效窗口判断。
//  2. 门牌号是否解锁——扣次拿联系方式时一起解锁（见 1.1 确认口径），
//     详情接口要查这张表才知道该不该把门牌号放进响应体。
//
// 和 house_contact_quota_logs 的区别：那张表是额度账本（充值/扣减流水，
// 对账用），这张表是授权事实（解锁了什么，幂等判断用）。一次扣次会同时
// 写两张表，但重复查看命中去重时只有这张表的旧记录，不会新增账本流水。
const (
	// ContactEventReveal 查看联系方式（扣次的那次解锁）。
	ContactEventReveal = "reveal"
	// ContactEventCall 虚拟号外呼。本期无供应商，先留取值。
	ContactEventCall = "call"
)

// ContactDedupeWindow 去重窗口，24 小时。
// 产品已确认：窗口内重复查看返回同样内容、不重复扣次。
const ContactDedupeWindow = 24 * time.Hour

type ContactEvent struct {
	ID        uint      `gorm:"primarykey" json:"ID"` // 主键ID
	CreatedAt time.Time // 创建时间

	// 刻意不带 DeletedAt：房源「清除」是软删，但联系方式事件不跟删
	// （见 1.1 确认口径）。经纪人已经花掉的次数不能因为房源被删就消失，
	// 否则对账查不到，用户也会觉得次数无故被扣。

	ResourceID   uint `json:"resourceId" gorm:"index:idx_contact_dedupe,priority:2;comment:房源ID"`
	ViewerUserID uint `json:"viewerUserId" gorm:"index:idx_contact_dedupe,priority:1;comment:查看人ID"`

	// 房源两种来源下这两个字段的取值跟房源表保持一致：
	//   agent            PublisherUserID=经纪人  LandlordUserID=0
	//   landlord_direct  PublisherUserID=0        LandlordUserID=房东
	// 冗余存一份是为了房源被删后仍能查到当时联系的是谁。
	PublisherUserID uint `json:"publisherUserId" gorm:"index;comment:发布人（经纪人）ID"`
	LandlordUserID  uint `json:"landlordUserId" gorm:"index;comment:房东ID"`

	EventType string `json:"eventType" gorm:"index:idx_contact_dedupe,priority:3;comment:事件类型 reveal/call"`
	QuotaCost int    `json:"quotaCost" gorm:"comment:本次消耗次数，命中去重为0"`

	// DedupeUntilAt 去重窗口的截止时间。查询有效事件时按它过滤，
	// 不用 created_at + 24h 现算：窗口天数以后可能改，
	// 改了之后已经发生的事件应当按当时的窗口算，不能被追溯延长或缩短。
	DedupeUntilAt time.Time `json:"dedupeUntilAt" gorm:"index:idx_contact_dedupe,priority:4;comment:去重窗口截止时间"`

	// VirtualNumberID 关联的虚拟号绑定。本期无供应商，恒为 0。
	VirtualNumberID uint `json:"virtualNumberId" gorm:"comment:虚拟号绑定ID"`
}

func (ContactEvent) TableName() string {
	return "house_contact_events"
}

// CalcDedupeUntil 按给定时刻算出去重窗口的截止时间。
func CalcDedupeUntil(now time.Time) time.Time {
	return now.Add(ContactDedupeWindow)
}

// ShouldChargeContactView 判断这次查看要不要扣次。
//
// last 传库里查出的最近一条有效事件，没有就传 nil。
// 单独抽成纯函数是为了把边界钉在单测里——这里判错的后果是重复扣用户的钱，
// 或者该扣的不扣。
//
// 恰好等于 DedupeUntilAt 的时刻算窗口已过，要扣次：窗口语义取左闭右开，
// 跟「24 小时内」的说法一致。
func ShouldChargeContactView(last *ContactEvent, now time.Time) bool {
	if last == nil {
		return true
	}
	return !now.Before(last.DedupeUntilAt)
}
