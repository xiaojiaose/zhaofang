package popup

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 首页弹窗（原型 01b，R-23，规格 §7.7）。
//
// 规格要求的三件事：版本化配置、受众隔离、每人展示次数幂等。
// 三者都落在这个包里：PopupAd 是配置，PopupAdDelivery 是展示记录，
// 版本号把两者关联起来。

// PopupAd 一个弹窗配置版本。
//
// 为什么是"版本"而不是"一条可编辑的配置"：
// 展示次数是按人统计的（max_show_count=2 表示每个用户最多看两次）。
// 如果直接改同一条配置，运营换了内容之后，已经看过两次的老用户
// 再也看不到新内容——而运营的意图显然是让所有人看新弹窗。
//
// 所以每次保存产生新版本，展示记录按版本计数，新版本对所有人重新开始。
type PopupAd struct {
	global.GVA_MODEL

	// Version 配置版本号。递增，由服务层在保存时分配。
	//
	// 唯一索引：投放接口要按"最大的已启用版本"查，
	// 重复版本号会让"当前该投哪个"变成不确定的。
	Version int `json:"version" gorm:"uniqueIndex;comment:配置版本号"`

	Title string `json:"title" gorm:"size:128;comment:标题"`

	// ContentJSON 多行文本和图片列表（原型 01b 的 content_lines + images）。
	//
	// 存 JSON 而不是两个独立字段：文本行数和图片数量都不固定，
	// 拆成 content_line_1..n 这类字段每次改版都要加列。
	// 弹窗内容只整体读写、从不按内容查询，JSON 没有任何劣势。
	ContentJSON string `json:"contentJson" gorm:"type:text;comment:内容JSON"`

	// Audience 受众，取值见 Audience*。
	Audience string `json:"audience" gorm:"size:16;comment:受众"`

	// MaxShowCount 每个用户最多展示次数。
	//
	// 0 是特殊值，表示"每次打开都展示"（原型 01b 明确写了这个语义）。
	// 不能用 -1 或 null 表达——运营在后台看到的是一个数字输入框，
	// 填 0 是最自然的"不限制"写法。
	MaxShowCount int `json:"maxShowCount" gorm:"default:1;comment:每人最多展示次数，0为每次都展示"`

	Enabled bool `json:"enabled" gorm:"default:false;index;comment:是否启用"`

	// StartsAt / EndsAt 投放时间窗口。都为空表示不限时间。
	//
	// 分开存而不是存一个"有效期天数"：运营排期是按日历做的
	//（"双十一那周投这个"），存天数每次都要自己算起止日期。
	StartsAt *time.Time `json:"startsAt" gorm:"comment:投放开始时间"`
	EndsAt   *time.Time `json:"endsAt" gorm:"comment:投放结束时间"`

	// OperatorID 保存这个版本的运营。
	OperatorID uint `json:"operatorId" gorm:"comment:操作人ID"`
}

func (PopupAd) TableName() string {
	return "popup_ads"
}

// IsServable 这个版本当前是否可投放。
//
// 只判断配置本身（启用 + 在时间窗口内），不判断用户维度的次数——
// 那个要查展示记录，是服务层的事。分开是因为这个判断纯粹依赖
// 配置和当前时间，可以在内存里做，能写单测。
func (ad PopupAd) IsServable(now time.Time) bool {
	if !ad.Enabled {
		return false
	}
	if ad.StartsAt != nil && now.Before(*ad.StartsAt) {
		return false
	}
	if ad.EndsAt != nil && !now.Before(*ad.EndsAt) {
		// 用 !Before 而不是 After：结束时间是半开区间的右端点，
		// 到点那一刻就该停投。用 After 会让弹窗在结束时刻那一秒还能投出去。
		return false
	}
	return true
}

// MatchesAudience 受众是否匹配。
//
// identityType 取 IdentityTypeAgent / IdentityTypeLandlord
// （和 model/human 的身份类型同一套取值，但这里不 import 那个包——
// 弹窗不该依赖身份模型，两边都只是字符串比较）。
func (ad PopupAd) MatchesAudience(identityType string) bool {
	if ad.Audience == AudienceAll || ad.Audience == "" {
		// 空串按"全部"处理：历史数据和运营漏填都会是空串，
		// 按"谁都不匹配"处理会让弹窗静默不投，运营排查不到原因。
		return true
	}
	return ad.Audience == identityType
}

// PopupAdDelivery 一条展示记录。
//
// 幂等键是「用户 + 版本 + 会话」（原型 01b 明确要求）。
// 三者缺任何一个都不对：
//   - 缺用户：变成全局计数，一个人看完所有人都看不到了。
//   - 缺版本：运营改版后老用户看不到新内容。
//   - 缺会话：同一次打开里前端重复调接口会被计成两次展示，
//     max_show_count=1 的弹窗用户只能看到半秒就再也看不到。
type PopupAdDelivery struct {
	// 刻意不用 global.GVA_MODEL，也就是没有 DeletedAt。两个原因：
	//
	//  1. 唯一索引和软删除冲突。幂等靠 (user_id, version, session_id)
	//     的唯一索引保障，带上 DeletedAt 之后已软删的行仍然占着这个组合，
	//     而不带 DeletedAt 的唯一索引在软删后又会挡住新记录——两种都不对。
	//  2. 清理任务要真的释放空间。这张表是每人每次打开首页一行，
	//     日活一万就是一年三百多万行。软删除只是打标记，表只会越来越大，
	//     而清理它的全部意义就是让它别无限增长。
	ID        uint      `gorm:"primarykey" json:"ID"`
	CreatedAt time.Time `json:"createdAt"`

	PopupID uint `json:"popupId" gorm:"index;comment:弹窗ID"`
	// Version 冗余一份版本号。
	// 按版本统计展示量时不用联表，而且弹窗记录被清理后仍能看出版本。
	Version int `json:"version" gorm:"uniqueIndex:idx_delivery_dedupe,priority:2;comment:弹窗版本"`

	UserID uint `json:"userId" gorm:"uniqueIndex:idx_delivery_dedupe,priority:1;comment:用户ID"`
	// IdentityType 用户身份类型。经纪人 ID 来自 sys_users，
	// 房东 ID 来自 wx_users，两张表 ID 会撞，只存 UserID 分不出是谁。
	IdentityType string `json:"identityType" gorm:"size:16;comment:身份类型"`

	// SessionID 本次打开的会话标识，由前端生成。
	//
	// 唯一索引的第三列。前端不传时服务层会生成一个，
	// 那种情况下等于"每次调用都是新会话"，弹窗会按次数上限正常计数。
	SessionID string `json:"sessionId" gorm:"size:64;uniqueIndex:idx_delivery_dedupe,priority:3;comment:会话标识"`

	ShownAt time.Time `json:"shownAt" gorm:"index;comment:展示时间"`
	// ClosedAt 用户点关闭或"我知道了"的时间。空表示没关过。
	//
	// 单独记而不是只记一个布尔：运营要看"弹窗平均被看多久"
	// 来判断内容是否过长，只有布尔算不出来。
	ClosedAt *time.Time `json:"closedAt" gorm:"comment:关闭时间"`
}

func (PopupAdDelivery) TableName() string {
	return "popup_ad_deliveries"
}

// 受众取值。
const (
	// AudienceAll 全部用户。
	AudienceAll = "all"
	// AudienceAgent 仅经纪人端。和 human.IdentityTypeAgent 同值。
	AudienceAgent = "agent"
	// AudienceLandlord 仅房东端。和 human.IdentityTypeLandlord 同值。
	AudienceLandlord = "landlord"
)

// IsValidAudience 受众取值是否合法。
func IsValidAudience(audience string) bool {
	switch audience {
	case AudienceAll, AudienceAgent, AudienceLandlord:
		return true
	default:
		return false
	}
}
