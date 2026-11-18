package human

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// LandlordProfile 房东档案。
//
// 为什么不把这些字段堆在 wx_users 上：
// wx_users 是"微信身份"，任何微信登录的普通用户都有；
// 这张表是"房东业务属性"，只有真正发布过房源的人才有。
// 分开之后 wx_users 保持最小集合，以后出现别的普通用户角色也不受影响。
//
// 按 wx_user_id 一对一关联。没有授权过任何房源的微信用户不会有这张表的记录。
const (
	// 实名认证状态。R-16 的实名是可选项，房东不实名也能授权房源。
	IdentityNone     = ""         // 未发起
	IdentityPending  = "pending"  // 已提交待核验
	IdentityVerified = "verified" // 已通过
	IdentityFailed   = "failed"   // 核验失败
)

type LandlordProfile struct {
	global.GVA_MODEL

	// WxUserID 指向 wx_users.id。唯一索引：一个房东只有一份档案。
	WxUserID uint `json:"wxUserId" gorm:"uniqueIndex;comment:房东用户ID(wx_users.id)"`

	// AuthorizedPhoneCipher 微信一键授权拿到的手机号密文。
	//
	// 和 wx_users.mobile 的区别：那个是登录标识（明文，要用来查账号），
	// 这个是授权留档（密文，证明"这个号在某一刻完成了授权"）。
	// 两者通常相同，但授权是一次性事实，不该随账号手机号变更而改写。
	AuthorizedPhoneCipher string `json:"-" gorm:"type:text;comment:授权手机号密文"`

	// PublicPhoneCipher 房东填写的对外联系电话密文（R-11）。
	//
	// 这是虚拟号绑定的真实号码来源，可以和授权手机号不同——
	// 房东可能用自己的微信授权，但留家人的电话接看房咨询。
	//
	// 三条硬约束同 house.VirtualNumberBinding.RealPhoneCipher：
	// 不进日志、不返回前端、只在调用供应商绑定时解密一次。
	PublicPhoneCipher string `json:"-" gorm:"type:text;comment:对外联系电话密文"`
	// PublicPhoneMasked 脱敏后的对外电话，给房东自己核对用（138****8000）。
	PublicPhoneMasked string `json:"publicPhoneMasked" gorm:"comment:对外电话脱敏"`

	// IdentityStatus 实名状态。可选项，不影响授权和上架。
	IdentityStatus string `json:"identityStatus" gorm:"index;comment:实名状态"`
	// IdentityVerificationID 指向 identity_verifications 表（R-16，第 7 步建）。
	// 证件原文不落这张表，只存引用。
	IdentityVerificationID uint `json:"identityVerificationId" gorm:"comment:实名记录ID"`

	// FirstAuthorizedAt 首次完成授权的时间，用于运营统计房东留存。
	FirstAuthorizedAt *time.Time `json:"firstAuthorizedAt" gorm:"comment:首次授权时间"`
}

func (LandlordProfile) TableName() string {
	return "landlord_profiles"
}

// IsIdentityVerified 实名是否已通过。
// 实名是可选的，所以这个值为 false 不代表房东不可用。
func (p LandlordProfile) IsIdentityVerified() bool {
	return p.IdentityStatus == IdentityVerified
}
