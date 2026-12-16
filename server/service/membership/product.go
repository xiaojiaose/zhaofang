package membership

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
)

// 商品配置服务（规格 3.4.1：价格、周期和额度只能作为后台初始配置）。
//
// 这一层只做增删改查，没有事务和并发复杂度——改配置不影响已购买实例，
// 历史实例读自己的快照。

type ProductService struct{}

// ListPlans 会员套餐列表。
//
// onlyEnabled 给小程序会员中心用（只看在售的），
// 后台管理传 false 看全部——下架的套餐仍然要能编辑。
func (service *ProductService) ListPlans(onlyEnabled bool) ([]membership.MembershipLevelPackage, error) {
	db := global.GVA_DB.Model(&membership.MembershipLevelPackage{})
	if onlyEnabled {
		db = db.Where("enabled = ?", true)
	}
	var list []membership.MembershipLevelPackage
	err := db.Order("sort asc, id asc").Find(&list).Error
	return list, err
}

// ListPackages 独立权益包列表。
func (service *ProductService) ListPackages(onlyEnabled bool) ([]membership.MembershipBenefitPackage, error) {
	db := global.GVA_DB.Model(&membership.MembershipBenefitPackage{})
	if onlyEnabled {
		db = db.Where("enabled = ?", true)
	}
	var list []membership.MembershipBenefitPackage
	err := db.Order("sort asc, id asc").Find(&list).Error
	return list, err
}

// SavePlan 新增或更新会员套餐。
//
// 按 Code 判断新增还是更新，不按 ID：后台表单可能只填了编码。
// 更新时不动已购买实例——它们读自己的 PlanSnapshot。
func (service *ProductService) SavePlan(plan *membership.MembershipLevelPackage) error {
	if plan.Code == "" {
		return errors.New("套餐编码不能为空")
	}
	if plan.Name == "" {
		return errors.New("套餐名称不能为空")
	}
	if plan.Price < 0 {
		return errors.New("价格不能为负")
	}
	if plan.PublishQuota < 0 || plan.PromotionQuota < 0 || plan.RentContactQuota < 0 {
		return errors.New("额度不能为负")
	}
	if plan.PlanType != membership.PlanTypeFree && plan.PlanType != membership.PlanTypePaid {
		return errors.New("套餐类型不合法")
	}

	var existing membership.MembershipLevelPackage
	err := global.GVA_DB.Where("code = ?", plan.Code).First(&existing).Error
	if err == nil {
		plan.ID = existing.ID
		return global.GVA_DB.Model(&existing).Updates(plan).Error
	}
	return global.GVA_DB.Create(plan).Error
}

// SavePackage 新增或更新独立权益包。
func (service *ProductService) SavePackage(pkg *membership.MembershipBenefitPackage) error {
	if pkg.Code == "" {
		return errors.New("商品编码不能为空")
	}
	if pkg.Name == "" {
		return errors.New("商品名称不能为空")
	}
	if pkg.Quantity <= 0 {
		// 数量为 0 的包发放时一定失败，不如在配置阶段就拦掉。
		return errors.New("权益包数量必须大于 0")
	}
	if pkg.Price < 0 {
		return errors.New("价格不能为负")
	}
	if !membership.IsValidEntitlementType(pkg.EntitlementType) {
		return errors.New("权益类型不合法")
	}
	if pkg.PackageType == membership.PackagePromotion && pkg.EntitlementType != membership.EntitlementPromotionSlot {
		return errors.New("推广包的权益类型必须为 promotion_slot")
	}

	var existing membership.MembershipBenefitPackage
	err := global.GVA_DB.Where("code = ?", pkg.Code).First(&existing).Error
	if err == nil {
		pkg.ID = existing.ID
		return global.GVA_DB.Model(&existing).Updates(pkg).Error
	}
	return global.GVA_DB.Create(pkg).Error
}

// SetPlanEnabled 上架或下架套餐。
//
// 下架只影响新购买（R-27 同理：停用后不能选，但不影响已有成员）。
// 已经买了的用户不受影响——他们的会员实例和批次都独立于配置。
func (service *ProductService) SetPlanEnabled(code string, enabled bool) error {
	if code == "" {
		return errors.New("请指定套餐编码")
	}
	return global.GVA_DB.Model(&membership.MembershipLevelPackage{}).
		Where("code = ?", code).
		Update("enabled", enabled).Error
}

// SetPackageEnabled 上架或下架权益包。
func (service *ProductService) SetPackageEnabled(code string, enabled bool) error {
	if code == "" {
		return errors.New("请指定商品编码")
	}
	return global.GVA_DB.Model(&membership.MembershipBenefitPackage{}).
		Where("code = ?", code).
		Update("enabled", enabled).Error
}

// PaymentPage 收款记录分页（R-26 的数据来源）。
func (service *ProductService) PaymentPage(userID uint, info request.PageInfo) ([]membership.OfflinePayment, int64, error) {
	page := info.Page
	if page <= 0 {
		page = 1
	}
	pageSize := info.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}

	db := global.GVA_DB.Model(&membership.OfflinePayment{})
	if userID != 0 {
		db = db.Where("user_id = ?", userID)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []membership.OfflinePayment
	err := db.Order("payment_date desc, id desc").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error
	return list, total, err
}
