package membership

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 用户购买实例层和批次层（规格 7.6 的第二、三层）。
//
// 这几张表都挂在 sys_users.id 上：会员和权益是经纪人的东西，
// 房东不买会员（房东发房源不占任何额度，见原型 04e 第 9 条）。
// 所以这里的 UserID 一律指向 sys_users.id，不会出现 wx_users 的 ID。

// MembershipUserLevelPackage 用户的会员实例。
//
// 一个用户同一时间只有一条 active 记录，但历史记录全部保留——
// 续费、升级都是新增记录，不是改旧记录。改旧记录的话，
// "这个用户上个月是什么等级"就查不出来了。
type MembershipUserLevelPackage struct {
	global.GVA_MODEL

	UserID uint `json:"userId" gorm:"index:idx_membership_user_status,priority:1;comment:用户ID(sys_users.id)"`
	PlanID uint `json:"planId" gorm:"comment:套餐ID"`
	// PlanCode 冗余一份套餐编码，列表和统计直接用，不用联表。
	PlanCode string `json:"planCode" gorm:"size:64;comment:套餐编码"`

	StartsAt  time.Time  `json:"startsAt" gorm:"comment:生效时间"`
	ExpiresAt *time.Time `json:"expiresAt" gorm:"index;comment:到期时间，空为永久"`
	Status    string     `json:"status" gorm:"size:32;index:idx_membership_user_status,priority:2;comment:状态"`

	// PlanSnapshot 购买时的套餐快照（JSON）。
	//
	// 这是整个商品配置层存在的理由：后台改套餐额度后，
	// 已购买的用户必须按买的时候的额度算。没有快照的话，
	// 后台把初级会员从 20 套改成 10 套，所有老用户的额度会一起缩水。
	PlanSnapshot string `json:"planSnapshot" gorm:"type:text;comment:套餐快照"`

	// PaymentID 来源收款单。对账时从会员反查收款。
	PaymentID uint `json:"paymentId" gorm:"index;comment:来源收款ID"`
}

func (MembershipUserLevelPackage) TableName() string {
	return "membership_user_level_packages"
}

// IsActive 会员是否在有效期内。
//
// 同时判状态和时间：只判状态会把"到期任务还没跑到"的会员算成有效，
// 只判时间会把已作废（cancelled）的会员算成有效。
func (m MembershipUserLevelPackage) IsActive(now time.Time) bool {
	if m.Status != MembershipActive && m.Status != MembershipPending {
		return false
	}
	if m.StartsAt.After(now) {
		return false
	}
	if m.ExpiresAt == nil {
		return true
	}
	return now.Before(*m.ExpiresAt)
}

// MembershipUserBenefit 权益批次。
//
// 这是消费的唯一扣减对象。会员套餐和独立包都发放成批次，
// 走同一套消费逻辑——分成两套的话，「会员额度优先、用完再用独立包」
// 这个顺序要在两段代码里各实现一次，迟早不一致。
//
// 每个批次独立记录有效期和数量。
type MembershipUserBenefit struct {
	global.GVA_MODEL

	UserID uint `json:"userId" gorm:"index:idx_lot_consume,priority:1;comment:用户ID(sys_users.id)"`
	// EntitlementType 权益类型，取值见 Entitlement*。
	EntitlementType string `json:"entitlementType" gorm:"size:32;index:idx_lot_consume,priority:2;comment:权益类型"`
	// SourceKind membership 或 package，决定消费优先级。
	SourceKind string `json:"sourceKind" gorm:"size:32;comment:批次来源"`

	// SourceProductID 来源商品 ID（membership_level_packages.id 或 membership_benefit_packages.id）。
	// 具体指哪张表由 SourceKind 决定。
	SourceProductID   uint   `json:"sourceProductId" gorm:"comment:来源商品ID"`
	SourceProductCode string `json:"sourceProductCode" gorm:"size:64;comment:来源商品编码"`
	SourcePaymentID   uint   `json:"sourcePaymentId" gorm:"index;comment:来源收款ID"`
	// SourceMembershipID 会员批次关联的会员实例。独立包为 0。
	// 会员到期时要把它名下的批次一起置为 expired，靠这个字段找。
	SourceMembershipID uint `json:"sourceMembershipId" gorm:"index;comment:来源会员实例ID"`

	// TotalAmount 本批次总额度。
	TotalAmount int `json:"totalAmount" gorm:"comment:总额度"`
	// UsedAmount 已永久消费的额度。只有消耗型权益（直租查看）用这个。
	UsedAmount int `json:"usedAmount" gorm:"default:0;comment:已永久消费"`
	// AllocatedAmount 仅用于接口中按实际房源数量计算的展示，不持久化。
	AllocatedAmount int `json:"allocatedAmount" gorm:"-"`

	StartsAt  time.Time  `json:"startsAt" gorm:"comment:生效时间"`
	ExpiresAt *time.Time `json:"expiresAt" gorm:"index:idx_lot_expiry,priority:2;comment:到期时间，空为不过期"`
	Status    string     `json:"status" gorm:"size:32;index:idx_lot_expiry,priority:1;index:idx_lot_consume,priority:3;comment:状态"`

	// A bounded lease allows another worker to recover a batch after a crash.
	ExpiryClaimToken string     `json:"-" gorm:"size:64;comment:到期处理租约"`
	ExpiryClaimUntil *time.Time `json:"-" gorm:"index;comment:到期处理租约截止时间"`
	ExpiryReconciled bool       `json:"-" gorm:"default:false;comment:到期容量核算完成"`
	// ProductSnapshot 购买时的商品快照（JSON），同 MembershipUserLevelPackage.PlanSnapshot。
	ProductSnapshot string `json:"productSnapshot" gorm:"type:text;comment:商品快照"`
}

func (MembershipUserBenefit) TableName() string {
	return "membership_user_benefits"
}

// MembershipUserBenefitRecord records grants, cancellations and consumption.
type MembershipUserBenefitRecord struct {
	global.GVA_MODEL
	UserID           uint   `json:"userId" gorm:"index;comment:用户ID"`
	EntitlementType  string `json:"entitlementType" gorm:"size:32;index;comment:权益类型"`
	EntitlementLotID uint   `json:"entitlementLotId" gorm:"index;comment:权益批次ID"`
	Action           string `json:"action" gorm:"size:32;index;comment:grant/consume/reverse"`
	ChangeAmount     int    `json:"changeAmount" gorm:"comment:变动数量"`
	SourceType       string `json:"sourceType" gorm:"size:32;comment:发放来源"`
	SourceID         uint   `json:"sourceId" gorm:"comment:来源ID"`
	ResourceID       uint   `json:"resourceId" gorm:"index;comment:关联房源ID"`
	DedupeKey        string `json:"dedupeKey" gorm:"size:128;index;comment:业务去重键"`
	IdempotencyKey   string `json:"idempotencyKey" gorm:"size:160;uniqueIndex;comment:幂等键"`
	BalanceAfter     int    `json:"balanceAfter" gorm:"comment:批次变动后余额"`
	OperatorID       uint   `json:"operatorId" gorm:"comment:操作人ID"`
	Remark           string `json:"remark" gorm:"size:255;comment:备注"`
}

func (MembershipUserBenefitRecord) TableName() string { return "membership_user_benefit_records" }

// Remaining 本批次剩余可用额度。
//
// 槽位型和消耗型都用这一个公式：总额度减掉已永久消费、减掉当前占用。
// 两种类型各自只会用到其中一个减项（另一个恒为 0），
// 但写成一个公式比按类型分支安全——分支写错会让额度凭空多出来。
func (l MembershipUserBenefit) Remaining() int {
	remaining := l.TotalAmount - l.UsedAmount - l.AllocatedAmount
	if remaining < 0 {
		// 理论上不会为负（扣减都带条件更新）。真出现了就当没有额度，
		// 不返回负数——负数会让上层的 `remaining > 0` 判断之外的
		// 任何算术（比如求和）悄悄出错。
		return 0
	}
	return remaining
}

// IsUsable 批次当前能否用于新的消费。
func (l MembershipUserBenefit) IsUsable(now time.Time) bool {
	if !IsLotConsumable(l.Status) {
		return false
	}
	if l.StartsAt.After(now) {
		return false
	}
	if l.ExpiresAt != nil && !now.Before(*l.ExpiresAt) {
		return false
	}
	return l.Remaining() > 0
}

// ConsumePriority 本批次的消费优先级，数字小的先消费。
func (l MembershipUserBenefit) ConsumePriority() int {
	return consumePriority(l.SourceKind)
}
