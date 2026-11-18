package membership

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 商品配置层（规格 7.6 的第一层）。
//
// 这一层是后台可改的"货架"。规格明确要求：
// 价格、周期和额度只能作为后台初始配置，不能写死在 API 或前端；
// 后台改套餐只影响新购买实例，历史实例必须保留购买时的额度快照。
//
// 后半句是这两张表存在的全部意义——如果不需要快照，
// 直接把额度写在用户身上就够了。

// MembershipPlan 会员套餐配置。
//
// 原型示例：注册会员（永久，无额度）、初级（30 天，10/20/2）、
// 高级（30 天，25/80/8）。这些数字是初始配置，不是常量。
type MembershipPlan struct {
	global.GVA_MODEL

	// Code 套餐编码，业务主键。后台登记收款时按它选商品。
	// 唯一索引：编码重复会让"按编码查套餐"随机取到一条。
	Code string `json:"code" gorm:"size:64;uniqueIndex;comment:套餐编码"`
	Name string `json:"name" gorm:"size:64;comment:套餐名称"`
	// PlanType free 或 paid。free 套餐不产生权益批次。
	PlanType string `json:"planType" gorm:"size:32;comment:套餐类型"`

	// DurationDays 有效天数。0 表示永久（注册会员）。
	DurationDays int `json:"durationDays" gorm:"comment:有效天数，0为永久"`

	// 三个额度。单位分别是"次"和"套"，0 表示该权益不可用。
	RentContactQuota int `json:"rentContactQuota" gorm:"default:0;comment:直租查看次数"`
	PublishQuota     int `json:"publishQuota" gorm:"default:0;comment:录入上架额度"`
	PromotionQuota   int `json:"promotionQuota" gorm:"default:0;comment:推广位额度"`

	// Price 单位分，不用 float。
	// 用元做浮点数会在累加收款金额时产生误差，对账时解释不清。
	Price int `json:"price" gorm:"default:0;comment:价格，单位分"`

	Enabled bool `json:"enabled" gorm:"default:true;index;comment:是否上架"`
	// PurchaseCondition 购买条件说明，纯文本给运营看。
	// 不做成结构化规则：本期条件只有"满足条件的会员才能买独立包"这一条，
	// 由人工在后台判断，做成规则引擎是过度设计。
	PurchaseCondition string `json:"purchaseCondition" gorm:"size:255;comment:购买条件"`
	Sort              int    `json:"sort" gorm:"default:0;comment:展示顺序"`
}

func (MembershipPlan) TableName() string {
	return "membership_plans"
}

// IsPermanent 是否永久有效（注册会员）。
func (p MembershipPlan) IsPermanent() bool {
	return p.DurationDays <= 0
}

// EntitlementPackage 独立权益包配置（录房包、直租查看包）。
//
// 和会员套餐分成两张表而不是用一个 type 字段区分：
// 会员套餐一次给三种额度，权益包只给一种。合成一张表的话，
// 权益包那三个额度字段里有两个永远是 0，而且"这个商品到底给哪种额度"
// 要靠约定而不是结构来表达。
type EntitlementPackage struct {
	global.GVA_MODEL

	Code string `json:"code" gorm:"size:64;uniqueIndex;comment:商品编码"`
	Name string `json:"name" gorm:"size:64;comment:商品名称"`
	// PackageType publish 或 contact，决定 EntitlementType。
	PackageType string `json:"packageType" gorm:"size:32;comment:权益包类型"`
	// EntitlementType 这个包发放哪种权益。由 PackageType 决定，
	// 但显式存一份：发放时直接读，不用再做一次映射。
	EntitlementType string `json:"entitlementType" gorm:"size:32;comment:权益类型"`

	// Quantity 本包提供的数量（10 套 / 5 次）。
	Quantity int `json:"quantity" gorm:"comment:数量"`
	// DurationDays 有效天数，0 表示跟随会员有效期。
	DurationDays int `json:"durationDays" gorm:"comment:有效天数"`
	Price        int `json:"price" gorm:"default:0;comment:价格，单位分"`

	Enabled bool `json:"enabled" gorm:"default:true;index;comment:是否上架"`
	// ExpireAction 到期动作，取值见 ExpireAction*。
	// 留空时发放服务按 DefaultExpireAction 补。
	ExpireAction      string `json:"expireAction" gorm:"size:32;comment:到期动作"`
	PurchaseCondition string `json:"purchaseCondition" gorm:"size:255;comment:购买条件"`
	Sort              int    `json:"sort" gorm:"default:0;comment:展示顺序"`
}

func (EntitlementPackage) TableName() string {
	return "entitlement_packages"
}
