package initialize

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// SeedMembershipProducts 写入会员套餐和权益包的初始配置。
//
// 数值来自规格 3.4.1 的原型示例配置表。规格明确要求：
// 价格、周期和额度只能作为后台初始配置，不能写死在 API 或前端。
// 所以这里只在商品**不存在**时插入，已存在的一律不动——
// 运营在后台改过的价格和额度不能被下次启动覆盖回去。
//
// 没有这份种子数据的话，Grant 永远返回「套餐不存在」，
// 整条发放链路跑不起来，后台也没有商品可选。
func SeedMembershipProducts() {
	db := global.GVA_DB
	if db == nil {
		return
	}

	// 价格单位是分。19.8 元写成 1980，不写 19.8——
	// 金额用浮点数存，累加几千条收款就会差出几分钱，和运营的流水对不上。
	plans := []membership.MembershipLevelPackage{
		{
			Code:     "free",
			Name:     "注册会员",
			PlanType: membership.PlanTypeFree,
			// 永久有效，三个额度都是 0（原型里写的"不可用"）。
			// 额度为 0 的套餐不会产生任何权益批次，所以注册会员
			// 既不能录入也不能推广，和原型一致。
			DurationDays:     0,
			RentContactQuota: 0,
			PublishQuota:     0,
			PromotionQuota:   0,
			Price:            0,
			Enabled:          true,
			Sort:             1,
		},
		{
			Code:             "basic",
			Name:             "初级会员",
			PlanType:         membership.PlanTypePaid,
			DurationDays:     30,
			RentContactQuota: 10,
			PublishQuota:     20,
			PromotionQuota:   2,
			Price:            1980,
			Enabled:          true,
			Sort:             2,
		},
		{
			Code:             "premium",
			Name:             "高级会员",
			PlanType:         membership.PlanTypePaid,
			DurationDays:     30,
			RentContactQuota: 25,
			PublishQuota:     80,
			PromotionQuota:   8,
			Price:            5980,
			Enabled:          true,
			Sort:             3,
		},
	}

	for i := range plans {
		seedPlan(db, &plans[i])
	}

	packages := []membership.MembershipBenefitPackage{
		{
			Code:            "publish_pack_10",
			Name:            "录房包·10套",
			PackageType:     membership.PackagePublish,
			EntitlementType: membership.EntitlementPublishSlot,
			Quantity:        10,
			// 原型里周期写的是"配置"。给 30 天而不是 0：
			// 0 表示跟随会员有效期，而没有会员的用户买了包会变成永不过期，
			// 等于白送。30 天是个具体的默认值，运营可以在后台改。
			DurationDays: 30,
			Price:        1000,
			Enabled:      true,
			// 录房包到期要把占用它槽位的房源下架。
			PurchaseCondition: "需为初级或高级会员",
			Sort:              1,
		},
		{
			Code:            "landlord_contact_5",
			Name:            "直租查看包·5次",
			PackageType:     membership.PackageContact,
			EntitlementType: membership.EntitlementLandlordContact,
			Quantity:        5,
			DurationDays:    30,
			Price:           1000,
			Enabled:         true,
			// 直租查看包到期不下架任何房源——它不拥有房源槽位，
			// 只影响后续还能不能看电话。
			PurchaseCondition: "需为初级或高级会员",
			Sort:              2,
		},
		{
			Code:              "promotion_pack_10",
			Name:              "推广包·10套",
			PackageType:       membership.PackagePromotion,
			EntitlementType:   membership.EntitlementPromotionSlot,
			Quantity:          10,
			DurationDays:      30,
			Price:             1000,
			Enabled:           true,
			PurchaseCondition: "需为初级或高级会员",
			Sort:              3,
		},
	}

	for i := range packages {
		seedPackage(db, &packages[i])
	}
}

// seedPlan 套餐不存在时插入，存在则跳过。
func seedPlan(db *gorm.DB, plan *membership.MembershipLevelPackage) {
	var existing membership.MembershipLevelPackage
	err := db.Where("code = ?", plan.Code).First(&existing).Error
	if err == nil {
		// 已存在。不更新——后台改过的配置不能被覆盖。
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		global.GVA_LOG.Error("查询会员套餐失败", zap.String("code", plan.Code), zap.Error(err))
		return
	}
	if err := db.Create(plan).Error; err != nil {
		global.GVA_LOG.Error("写入会员套餐初始配置失败", zap.String("code", plan.Code), zap.Error(err))
		return
	}
	global.GVA_LOG.Info("已写入会员套餐初始配置", zap.String("code", plan.Code))
}

// seedPackage 权益包不存在时插入，存在则跳过。
func seedPackage(db *gorm.DB, pkg *membership.MembershipBenefitPackage) {
	var existing membership.MembershipBenefitPackage
	err := db.Where("code = ?", pkg.Code).First(&existing).Error
	if err == nil {
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		global.GVA_LOG.Error("查询权益包失败", zap.String("code", pkg.Code), zap.Error(err))
		return
	}
	if err := db.Create(pkg).Error; err != nil {
		global.GVA_LOG.Error("写入权益包初始配置失败", zap.String("code", pkg.Code), zap.Error(err))
		return
	}
	global.GVA_LOG.Info("已写入权益包初始配置", zap.String("code", pkg.Code))
}
