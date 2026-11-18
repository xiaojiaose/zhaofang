package house

import (
	"strings"
	"time"
)

// R-11：虚拟号外呼。
//
// 本期无供应商，但流程全部写完，供应商到位后只需填 VirtualCallProvider 的方法体。
//
// 外呼是单向的：经纪人经虚拟号呼房东，房东侧看到的是经纪人真实号码，
// 来电显示「找房集市」。房东不能反向通过虚拟号呼经纪人。
//
// 真实号码只在授权域内保存（密文），外部任何接口都只能拿到呼叫 token。
const (
	// VirtualNumberParamKey 功能开关的配置键，存 sys_params。
	// 供应商到位前默认关闭——开关打开但没有供应商会让用户点了拨打没反应，
	// 不如明确告诉他功能未开放。
	VirtualNumberParamKey = "virtual_number_enabled"

	// CallTokenTTL 呼叫 token 的有效期。
	// 短期有效：token 泄露的窗口要尽量小，而用户从拿到 token 到点拨打
	// 只需要几秒。5 分钟留给网络和用户犹豫。
	CallTokenTTL = 5 * time.Minute
)

// 绑定状态。
const (
	// VirtualBindingActive 绑定生效中，可以发 token。
	VirtualBindingActive = "active"
	// VirtualBindingReleased 已解绑。房源下架、到期、授权失效都会到这个状态。
	// 不物理删除：供应商那边的号码回收有延迟，留着记录才能对账。
	VirtualBindingReleased = "released"
)

// 呼叫状态。
const (
	CallStatusPending  = "pending"  // token 已发，还没拨
	CallStatusCalling  = "calling"  // 供应商已接单
	CallStatusFinished = "finished" // 通话结束
	CallStatusFailed   = "failed"   // 供应商返回失败
	CallStatusExpired  = "expired"  // token 过期未使用
)

// VirtualNumberBinding 房源和虚拟号的绑定关系。
//
// 一套房源同一时间只有一个 active 绑定，但历史上可以有多条 released 记录
// （下架再上架会重新绑一个号）。查询当前绑定必须带 status = active。
type VirtualNumberBinding struct {
	ID        uint      `gorm:"primarykey" json:"ID"`
	CreatedAt time.Time // 创建时间
	UpdatedAt time.Time // 更新时间

	// 不带 DeletedAt：解绑用 status 表达，不软删。
	// 呼叫记录要能回溯到当时的绑定，软删会让关联查询踩空。

	ResourceID     uint `json:"resourceId" gorm:"index:idx_binding_resource_status,priority:1;comment:房源ID"`
	LandlordUserID uint `json:"landlordUserId" gorm:"index;comment:房东用户ID"`

	// RealPhoneCipher 房东真实号码的密文。
	//
	// 这个字段是整张表最敏感的东西，三条硬约束：
	//   1. 不进日志（日志里只允许出现 masked_phone）。
	//   2. 不返回前端，任何响应体都不带它。
	//   3. 只在调用供应商绑定接口时解密一次，用完即弃。
	RealPhoneCipher string `json:"-" gorm:"type:text;comment:真实号码密文"`
	// MaskedPhone 脱敏号码，给后台和日志用，例如 138****8000。
	MaskedPhone string `json:"maskedPhone" gorm:"comment:脱敏号码"`

	// VirtualNumber 供应商分配的虚拟号。这个可以对外，它就是给人拨的。
	VirtualNumber string `json:"virtualNumber" gorm:"index;comment:虚拟号"`

	Provider          string `json:"provider" gorm:"comment:供应商标识"`
	ProviderBindingID string `json:"providerBindingId" gorm:"comment:供应商侧绑定ID，解绑时要回传"`

	Status string `json:"status" gorm:"index:idx_binding_resource_status,priority:2;comment:绑定状态 active/released"`

	// ExpiresAt 绑定有效期。到期由 VirtualNumberExpiry 任务解绑。
	// 可空：供应商不支持有效期时为 nil，只靠房源下架触发解绑。
	ExpiresAt  *time.Time `json:"expiresAt" gorm:"index;comment:绑定到期时间"`
	ReleasedAt *time.Time `json:"releasedAt" gorm:"comment:解绑时间"`
	// ReleaseReason 解绑原因，排查「号码为什么突然打不通」时要用。
	ReleaseReason string `json:"releaseReason" gorm:"comment:解绑原因"`
}

func (VirtualNumberBinding) TableName() string {
	return "house_virtual_number_bindings"
}

// CallRecord 一次外呼。token 发放即落库，便于呼叫失败后排查。
type CallRecord struct {
	ID        uint      `gorm:"primarykey" json:"ID"`
	CreatedAt time.Time // 创建时间
	UpdatedAt time.Time // 更新时间

	// CallToken 发给前端的呼叫凭证。
	// 存哈希而不是原文：和密码一个道理，库被读走也不能直接拿来拨号。
	CallTokenHash string `json:"-" gorm:"uniqueIndex;comment:呼叫token的哈希"`

	ResourceID     uint `json:"resourceId" gorm:"index;comment:房源ID"`
	CallerUserID   uint `json:"callerUserId" gorm:"index;comment:发起人（经纪人）ID"`
	BindingID      uint `json:"bindingId" gorm:"index;comment:使用的绑定ID"`
	ContactEventID uint `json:"contactEventId" gorm:"comment:对应的联系方式事件ID"`

	Provider          string `json:"provider" gorm:"comment:供应商标识"`
	ProviderRequestID string `json:"providerRequestId" gorm:"index;comment:供应商请求号，对账用"`

	Status string `json:"status" gorm:"index;comment:呼叫状态"`
	// FailReason 供应商返回的失败原因，原样存着，便于对账时和供应商对话。
	FailReason string `json:"failReason" gorm:"type:text;comment:失败原因"`

	// ExpiresAt token 失效时间。房源下架会把未使用的 token 提前置为失效。
	ExpiresAt time.Time  `json:"expiresAt" gorm:"index;comment:token失效时间"`
	StartedAt *time.Time `json:"startedAt" gorm:"comment:通话开始时间"`
	EndedAt   *time.Time `json:"endedAt" gorm:"comment:通话结束时间"`
}

func (CallRecord) TableName() string {
	return "house_call_records"
}

// MaskPhone 把手机号脱敏成 138****8000。
//
// 非 11 位的输入（固话、脏数据、空串）不猜结构，一律只留前后各 2 位，
// 中间全部替换。宁可多遮也不要少遮。
func MaskPhone(phone string) string {
	runes := []rune(phone)
	if len(runes) == 0 {
		return ""
	}
	if len(runes) == 11 {
		return string(runes[:3]) + "****" + string(runes[7:])
	}
	if len(runes) <= 4 {
		// 太短了，遮住全部——留两位等于没遮。
		return strings.Repeat("*", len(runes))
	}
	return string(runes[:2]) + strings.Repeat("*", len(runes)-4) + string(runes[len(runes)-2:])
}

// IsBindingUsable 绑定当前能不能用来发 token。
//
// 单独抽成纯函数是为了把「什么情况下不能拨」钉在单测里：
// 判松了会让下架房源还能拨通房东电话，这是产品明确要求失效的。
func IsBindingUsable(binding *VirtualNumberBinding, now time.Time) bool {
	if binding == nil {
		return false
	}
	if binding.Status != VirtualBindingActive {
		return false
	}
	if binding.VirtualNumber == "" {
		// 供应商没分配出号码，绑定是半成品，不能拨。
		return false
	}
	if binding.ExpiresAt != nil && !now.Before(*binding.ExpiresAt) {
		// 和联系方式窗口取同样的左闭右开语义。
		return false
	}
	return true
}

// IsCallTokenValid 呼叫 token 还能不能用。
func IsCallTokenValid(record *CallRecord, now time.Time) bool {
	if record == nil {
		return false
	}
	// 只有刚发放、还没拨出去的 token 能用。
	// 已完成/已失败/已过期的不能重放。
	if record.Status != CallStatusPending {
		return false
	}
	return now.Before(record.ExpiresAt)
}

// CalcCallTokenExpiry 按给定时刻算 token 失效时间。
func CalcCallTokenExpiry(now time.Time) time.Time {
	return now.Add(CallTokenTTL)
}
