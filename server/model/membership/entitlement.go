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

// UserMembership 用户的会员实例。
//
// 一个用户同一时间只有一条 active 记录，但历史记录全部保留——
// 续费、升级都是新增记录，不是改旧记录。改旧记录的话，
// "这个用户上个月是什么等级"就查不出来了。
type UserMembership struct {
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

func (UserMembership) TableName() string {
	return "user_memberships"
}

// IsActive 会员是否在有效期内。
//
// 同时判状态和时间：只判状态会把"到期任务还没跑到"的会员算成有效，
// 只判时间会把已作废（cancelled）的会员算成有效。
func (m UserMembership) IsActive(now time.Time) bool {
	if m.Status != MembershipActive {
		return false
	}
	if m.ExpiresAt == nil {
		return true
	}
	return now.Before(*m.ExpiresAt)
}

// EntitlementLot 权益批次。
//
// 这是消费的唯一扣减对象。会员套餐和独立包都发放成批次，
// 走同一套消费逻辑——分成两套的话，「会员额度优先、用完再用独立包」
// 这个顺序要在两段代码里各实现一次，迟早不一致。
//
// 规格里叫 entitlement_lots / user_entitlements 两个名字，描述的是同一张表。
// 统一用 lot：其他表的外键字段名已经是 entitlement_lot_id。
type EntitlementLot struct {
	global.GVA_MODEL

	UserID uint `json:"userId" gorm:"index:idx_lot_consume,priority:1;comment:用户ID(sys_users.id)"`
	// EntitlementType 权益类型，取值见 Entitlement*。
	EntitlementType string `json:"entitlementType" gorm:"size:32;index:idx_lot_consume,priority:2;comment:权益类型"`
	// SourceKind membership 或 package，决定消费优先级。
	SourceKind string `json:"sourceKind" gorm:"size:32;comment:批次来源"`

	// SourceProductID 来源商品 ID（membership_plans.id 或 entitlement_packages.id）。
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
	// AllocatedAmount 当前占用中的额度。只有槽位型权益（录入、推广）用这个。
	// 和 UsedAmount 分开是因为语义不同：这个会减回去，那个不会。
	AllocatedAmount int `json:"allocatedAmount" gorm:"default:0;comment:当前占用"`
	// ReservedAmount 预占额度。本期不使用（产品确认不做预占），
	// 建表时保留字段备用。所有读写逻辑都不碰它。
	ReservedAmount int `json:"reservedAmount" gorm:"default:0;comment:预占额度，本期不用"`

	StartsAt  time.Time  `json:"startsAt" gorm:"comment:生效时间"`
	ExpiresAt *time.Time `json:"expiresAt" gorm:"index:idx_lot_expiry,priority:2;comment:到期时间，空为不过期"`
	Status    string     `json:"status" gorm:"size:32;index:idx_lot_expiry,priority:1;index:idx_lot_consume,priority:3;comment:状态"`

	// ExpireAction 到期动作，取值见 ExpireAction*。
	ExpireAction string `json:"expireAction" gorm:"size:32;comment:到期动作"`
	// ProductSnapshot 购买时的商品快照（JSON），同 UserMembership.PlanSnapshot。
	ProductSnapshot string `json:"productSnapshot" gorm:"type:text;comment:商品快照"`
}

func (EntitlementLot) TableName() string {
	return "entitlement_lots"
}

// Remaining 本批次剩余可用额度。
//
// 槽位型和消耗型都用这一个公式：总额度减掉已永久消费、减掉当前占用。
// 两种类型各自只会用到其中一个减项（另一个恒为 0），
// 但写成一个公式比按类型分支安全——分支写错会让额度凭空多出来。
func (l EntitlementLot) Remaining() int {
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
func (l EntitlementLot) IsUsable(now time.Time) bool {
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
func (l EntitlementLot) ConsumePriority() int {
	return consumePriority(l.SourceKind)
}

// EntitlementAllocation 槽位分配记录。
//
// 只有槽位型权益（录入、推广）用这张表。消耗型（直租查看）走流水表。
//
// 一个房源同时只能有一条 allocated 记录（规格：「一个房源只能有一个有效
// 录房额度分配，避免同一房源重复占用」）。这个约束没法用唯一索引表达——
// released 的历史记录会和新的 allocated 记录在同一个
// (resource_id, entitlement_type) 上，所以靠服务层事务保证。
type EntitlementAllocation struct {
	global.GVA_MODEL

	EntitlementLotID uint   `json:"entitlementLotId" gorm:"index;comment:权益批次ID"`
	UserID           uint   `json:"userId" gorm:"index:idx_alloc_lookup,priority:1;comment:用户ID"`
	EntitlementType  string `json:"entitlementType" gorm:"size:32;index:idx_alloc_lookup,priority:2;comment:权益类型"`
	ResourceID       uint   `json:"resourceId" gorm:"index:idx_alloc_lookup,priority:3;comment:房源ID"`

	Amount int `json:"amount" gorm:"default:1;comment:占用数量"`
	// AllocationStatus 取值见 Allocation*。
	AllocationStatus string `json:"allocationStatus" gorm:"size:32;index:idx_alloc_lookup,priority:4;comment:分配状态"`

	ReservedAt    *time.Time `json:"reservedAt" gorm:"comment:预占时间，本期不用"`
	AllocatedAt   *time.Time `json:"allocatedAt" gorm:"comment:分配时间"`
	ReleasedAt    *time.Time `json:"releasedAt" gorm:"comment:释放时间"`
	ReleaseReason string     `json:"releaseReason" gorm:"size:32;comment:释放原因"`

	// IdempotencyKey 幂等键。同一个 key 重复提交不重复占槽。
	// 唯一索引是幂等的保障，不能只靠服务层先查后写——并发下会双写。
	IdempotencyKey string `json:"idempotencyKey" gorm:"size:128;uniqueIndex;comment:幂等键"`
}

func (EntitlementAllocation) TableName() string {
	return "entitlement_allocations"
}

// EntitlementUsageLog 权益消费流水。
//
// 消耗型权益（直租查看次数）的扣减记录。这张表是对账的依据：
// 汇总余额可以放缓存，但最终必须能从批次 + 这张表重算出来。
type EntitlementUsageLog struct {
	global.GVA_MODEL

	EntitlementLotID uint   `json:"entitlementLotId" gorm:"index;comment:权益批次ID"`
	UserID           uint   `json:"userId" gorm:"index;comment:用户ID"`
	EntitlementType  string `json:"entitlementType" gorm:"size:32;comment:权益类型"`

	// Amount 本次扣减数量，正数。方向由表语义固定（这张表只记扣减），
	// 不用正负表示方向——那样容易在求和时漏掉符号。
	Amount     int  `json:"amount" gorm:"comment:扣减数量"`
	ResourceID uint `json:"resourceId" gorm:"index;comment:关联房源ID"`

	// DedupeKey 业务去重键，比如"用户+房源+24小时窗口"。
	// 和 IdempotencyKey 的区别：这个是业务规则（R-24 的 24 小时窗口），
	// 那个是请求重放保护。两者都要有：同一个用户第二天再看同一房源，
	// 业务上该扣次（DedupeKey 不同），但如果是同一次请求重放则不该扣。
	DedupeKey      string `json:"dedupeKey" gorm:"size:128;index;comment:业务去重键"`
	IdempotencyKey string `json:"idempotencyKey" gorm:"size:128;uniqueIndex;comment:幂等键"`

	// BalanceAfter 扣减后该批次的剩余额度。排查时不用重算整条流水。
	BalanceAfter int `json:"balanceAfter" gorm:"comment:扣减后批次剩余"`
}

func (EntitlementUsageLog) TableName() string {
	return "entitlement_usage_logs"
}

// EntitlementGrantLog 权益发放流水。
//
// 和消费流水分开：发放是运营动作（有操作人），消费是用户动作（无操作人）。
// 合成一张表的话，operator_id 在一半记录里是空的，
// 而且"这个用户的额度是怎么来的"要在同一张表里按符号过滤。
type EntitlementGrantLog struct {
	global.GVA_MODEL

	UserID          uint   `json:"userId" gorm:"index;comment:用户ID"`
	EntitlementType string `json:"entitlementType" gorm:"size:32;comment:权益类型"`
	// SourceType 发放来源：membership / package / admin_adjust / reverse。
	SourceType string `json:"sourceType" gorm:"size:32;comment:发放来源"`
	SourceID   uint   `json:"sourceId" gorm:"comment:来源ID"`
	// EntitlementLotID 产生的批次 ID。反向流水指向被作废的批次。
	EntitlementLotID uint `json:"entitlementLotId" gorm:"index;comment:权益批次ID"`

	// ChangeAmount 变更数量。发放为正，作废为负。
	// 这张表允许负数，因为作废必须生成反向流水而不是改原记录
	//（规格：「不能直接把 used_amount 改成负数」）。
	ChangeAmount int `json:"changeAmount" gorm:"comment:变更数量"`
	BalanceAfter int `json:"balanceAfter" gorm:"comment:变更后总可用"`

	OperatorID     uint   `json:"operatorId" gorm:"comment:操作人ID"`
	IdempotencyKey string `json:"idempotencyKey" gorm:"size:128;uniqueIndex;comment:幂等键"`
	Remark         string `json:"remark" gorm:"size:255;comment:备注"`
}

func (EntitlementGrantLog) TableName() string {
	return "entitlement_grant_logs"
}
