package house

import (
	"time"
)

// R-10 / R-12 / R-13：经纪人邀约房东授权房源。
//
// 流程：经纪人填房源草稿 → 生成邀约和分享 token → 房东点卡片进授权页
// → 微信授权手机号 → 确认房源信息、填对外电话、选是否给佣金 → 提交待审核。
//
// 这张表是「谁邀约的」的唯一来源。房源表上不存邀约人——存了会让人
// 误以为那个经纪人对房源有归属权，而房东提交的房源跟邀约人没有归属关系
// （不占他额度、不进他的房源列表、他也不能编辑）。
// 佣金归属（R-13）和邀请记录页的统计都查这张表。
const (
	// InviteExpireWindow 邀约有效期，48 小时（R-12）。
	// 写成常量而不是配置：产品在原型里明确写了 48 小时，不是可调参数。
	InviteExpireWindow = 48 * time.Hour
)

// 邀约状态（§6.2 的状态机）。
//
//	pending_owner_auth -> authorized -> (房源进 pending_review)
//	        |-> expired
//	        |-> failed
//	        |-> cancelled
const (
	// InviteStatusPendingAuth 已创建，等房东授权。
	InviteStatusPendingAuth = "pending_owner_auth"
	// InviteStatusAuthorized 房东已授权，房源转入待审核。
	InviteStatusAuthorized = "authorized"
	// InviteStatusExpired 48 小时到期未授权。旧 token 不能再用。
	InviteStatusExpired = "expired"
	// InviteStatusFailed 授权被拒。目前唯一来源是角色冲突
	// （手机号已是经纪人账号）。
	//
	// 必须和 expired 分开：数据中心统计「邀约已过期」只算 expired，
	// failed 不计入（R-25）。合并成一个状态会让统计口径错。
	InviteStatusFailed = "failed"
	// InviteStatusCancelled 经纪人主动取消。
	InviteStatusCancelled = "cancelled"
)

// InviteFailReason failed 状态的原因码。
const (
	// InviteFailRoleConflict 手机号已是经纪人账号，不能作为业主授权。
	InviteFailRoleConflict = "ROLE_CONFLICT_AGENT_EXISTS"
)

type LandlordInvite struct {
	ID        uint      `gorm:"primarykey" json:"ID"`
	CreatedAt time.Time // 创建时间
	UpdatedAt time.Time // 更新时间

	// 不带 DeletedAt：邀约是业务事件，取消用 status 表达。
	// 软删会让 R-25 的统计漏掉记录。

	// InviteNo 对外的邀约编号，给运营和客服报单号用。
	// 不用自增 ID 对外：ID 连续可枚举，别人能猜出总量。
	InviteNo string `json:"inviteNo" gorm:"uniqueIndex;comment:邀约编号"`

	// ResourceID 在房东确认授权、创建房源后才有值。
	ResourceID uint `json:"resourceId" gorm:"index;comment:房源ID"`
	// 同一房源信息重新发起的邀约使用同一个组，确保只有一个有效邀约。
	InviteGroupID  uint   `json:"inviteGroupId" gorm:"index;comment:邀约组ID"`
	DraftResource  string `json:"-" gorm:"type:text;comment:邀约房源信息"`
	UploadedImages string `json:"-" gorm:"type:text;comment:本邀约上传的图片地址"`

	// InviterUserID 发起邀约的经纪人，指向 sys_users.id。
	InviterUserID  uint       `json:"inviterUserId" gorm:"index;comment:邀约人(sys_users.id)"`
	AgentPromiseAt *time.Time `json:"agentPromiseAt" gorm:"comment:经纪人真房源承诺时间"`
	// LandlordUserID 授权的房东，指向 wx_users.id（不是 sys_users.id）。
	// 授权前为 0——那时还不知道是谁，甚至账号可能还不存在。
	LandlordUserID uint `json:"landlordUserId" gorm:"index;comment:房东(wx_users.id)"`

	Status string `json:"status" gorm:"index:idx_invite_status_expires,priority:1;comment:邀约状态"`
	// FailReason status = failed 时的原因码。
	FailReason string `json:"failReason" gorm:"comment:失败原因码"`

	// ExpiresAt 创建时 +48 小时。过期任务按它和 status 一起判断。
	ExpiresAt    time.Time  `json:"expiresAt" gorm:"index:idx_invite_status_expires,priority:2;comment:邀约到期时间"`
	AuthorizedAt *time.Time `json:"authorizedAt" gorm:"comment:授权时间"`

	// AuthorizedPhoneCipher 授权时的手机号密文，授权事实的留档。
	AuthorizedPhoneCipher string `json:"-" gorm:"type:text;comment:授权手机号密文"`
	// PublicPhoneCipher 房东填的对外电话密文，虚拟号绑定的来源。
	PublicPhoneCipher string `json:"-" gorm:"type:text;comment:对外电话密文"`

	// CommissionEnabled 房东是否给经纪人佣金（R-13）。
	// 单独一个布尔而不是靠金额判零：金额为 0 和「不给佣金」语义不同，
	// 前者是填了 0，后者是没选这一项，前端展示也不一样。
	CommissionEnabled bool `json:"commissionEnabled" gorm:"comment:是否有佣金"`
	// CommissionAmount 佣金金额。平台不自动结算，只记录。
	CommissionAmount int `json:"commissionAmount" gorm:"comment:佣金金额"`

	// PromiseSnapshot 权利人和房源真实性承诺的快照（JSON）。
	//
	// 存快照而不是只存一个布尔：承诺文案以后会改版，
	// 要能证明房东当时勾的是哪个版本的文案。
	PromiseSnapshot               string `json:"promiseSnapshot" gorm:"type:text;comment:承诺快照"`
	AuthorizationResourceSnapshot string `json:"-" gorm:"type:text;comment:授权时房源快照"`

	// ShareTokenHash 分享 token 的哈希。
	//
	// 存哈希不存原文，同 call_token 的理由：库被读走也不能直接拿来授权。
	// 授权成功后 token 作废，不能复用（R-10）。
	ShareTokenHash string `json:"-" gorm:"uniqueIndex;comment:分享token哈希"`
}

func (LandlordInvite) TableName() string {
	return "house_landlord_invites"
}

// CalcInviteExpiry 按给定时刻算邀约到期时间。
func CalcInviteExpiry(now time.Time) time.Time {
	return now.Add(InviteExpireWindow)
}

// CanAuthorize 这条邀约现在能不能被授权。
//
// 抽成纯函数是为了把边界钉在单测里：判松了会让过期邀约还能授权，
// 等于 48 小时的限制形同虚设。
//
// 恰好等于 ExpiresAt 的时刻算已过期，和房源过期窗口取同样的左闭右开语义。
func CanAuthorize(invite *LandlordInvite, now time.Time) bool {
	if invite == nil {
		return false
	}
	// 只有待授权状态能授权。已授权的不能重复授权，
	// 已过期/已失败/已取消的都不能。
	if invite.Status != InviteStatusPendingAuth {
		return false
	}
	return now.Before(invite.ExpiresAt)
}

// IsInviteFinal 这条邀约是否已到终态，不会再变。
// 用于统计和「能否重新发起」的判断。
func IsInviteFinal(status string) bool {
	switch status {
	case InviteStatusAuthorized, InviteStatusExpired,
		InviteStatusFailed, InviteStatusCancelled:
		return true
	default:
		return false
	}
}
