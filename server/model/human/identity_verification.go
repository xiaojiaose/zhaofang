package human

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 实名认证记录（原型 10a / 10b，R-17 / R-18）。
//
// 这张表的核心约束是「不保存身份证原文」：
//   - 姓名按产品要求明文保存，接口仍只返回脱敏姓名。
//   - 证件号只存脱敏值，原文不落库、不进日志、不返回前端。
//     证件号原文只在调用第三方核验时存在于内存里，核验完就丢。
//
// 为什么证件号只存脱敏值：证件号不需要回显——
// 核验结论已经由第三方给出，保留原文只增加泄露面，不增加任何能力。

// IdentityType 实名记录的身份类型。
//
// 必须有这个字段，不能只靠 user_id：经纪人的 ID 来自 sys_users，
// 房东的 ID 来自 wx_users，两张表各自自增，所以 user_id=5 可能是
// 经纪人也可能是房东。只按 user_id 查实名记录会串号。
//
// 取值故意不复用 utils.ClaimTypeAgent（那个是 "wx"）：
// 那个字面量是历史遗留，改了会让所有人掉线，所以只能留在 JWT 里。
// 新表没有存量数据，用自解释的取值，不把历史包袱传下去。
const (
	IdentityTypeAgent    = "agent"    // 经纪人，user_id → sys_users.id
	IdentityTypeLandlord = "landlord" // 房东，user_id → wx_users.id
)

// IsValidIdentityType 身份类型是否合法。
// 写入前必须校验：取值错了会让这条实名记录永远查不出来。
func IsValidIdentityType(identityType string) bool {
	return identityType == IdentityTypeAgent || identityType == IdentityTypeLandlord
}

// 核验方式。本期没有供应商，真实核验走 noop 实现，
// 所以线上只会出现 manual（后台人工置为已实名）这一种。
const (
	IdentityProviderManual = "manual" // 后台人工核验
	IdentityProviderNoop   = "noop"   // 空实现，供应商未接入
)

type IdentityVerification struct {
	global.GVA_MODEL

	// UserID 配合 IdentityType 才能唯一定位用户，单独用没有意义。
	UserID       uint   `json:"userId" gorm:"index:idx_identity_user,priority:2;comment:用户ID"`
	IdentityType string `json:"identityType" gorm:"size:32;index:idx_identity_user,priority:1;comment:身份类型"`

	// RealName 真实姓名，按当前产品要求明文保存。
	RealName string `json:"-" gorm:"type:text;comment:真实姓名"`
	// RealNameMasked 脱敏姓名（张*、欧阳*），列表直接展示，不用解密。
	RealNameMasked string `json:"realNameMasked" gorm:"size:64;comment:姓名脱敏"`
	// MaskedIDNumber 脱敏证件号（110101********34）。原文不存，所以这是唯一留痕。
	MaskedIDNumber string `json:"maskedIdNumber" gorm:"size:32;comment:证件号脱敏"`

	// Result 核验结论，取值复用 Identity*（pending/verified/failed）。
	// 故意和 LandlordProfile.IdentityStatus 用同一套取值：
	// 两者表达的是同一件事，分两套取值迟早会出现"记录通过了但档案还是待核验"。
	Result string `json:"result" gorm:"size:32;index;comment:核验结果"`
	// FailReason 失败原因，给运营看。不放第三方的原始报文，那里可能带证件号。
	FailReason string `json:"failReason" gorm:"size:255;comment:失败原因"`

	Provider          string `json:"provider" gorm:"size:32;comment:核验方式"`
	ProviderRequestID string `json:"providerRequestId" gorm:"size:128;comment:第三方请求号"`

	// VerifiedAt 核验通过时间。失败或待核验时为空。
	VerifiedAt *time.Time `json:"verifiedAt" gorm:"comment:核验通过时间"`

	// OperatorID 后台人工核验或删除时的操作人（sys_users.id）。
	OperatorID uint   `json:"operatorId" gorm:"comment:操作人ID"`
	Phone      string `json:"phone" gorm:"-"`
}

func (IdentityVerification) TableName() string {
	return "identity_verifications"
}

// IsVerified 这条记录是否核验通过。
func (v IdentityVerification) IsVerified() bool {
	return v.Result == IdentityVerified
}
