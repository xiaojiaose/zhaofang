package membership

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 权益发放服务（R-19 / R-20 / R-21，规格「权益包发放」）。
//
// R-21 是这个文件的核心约束：收款和权益授予必须在一个事务中完成，支持幂等。
// 拆成两步的后果很直接——收款记了但权益没开，用户付钱用不了；
// 权益开了但收款没记，对账时查不到钱从哪来。

type GrantService struct{}

// GrantRequest 后台登记线下收款并开通权益。
type GrantRequest struct {
	UserID uint
	// ProductType membership 或 package。
	ProductType string
	// ProductCode 商品编码。按编码而不是 ID：后台下拉选的是编码，
	// ID 在不同环境（测试/生产）不一样，运营照着文档操作会填错。
	ProductCode string
	// Amount 收款金额，单位分。
	Amount int
	// PaymentDate 实际收款日期。
	PaymentDate time.Time
	// StartsAt 权益生效时间。零值表示从收款日期开始。
	StartsAt time.Time
	// DurationDays 覆盖商品默认天数。0 表示用商品配置的天数。
	DurationDays     int
	RentContactQuota *int
	PublishQuota     *int
	PromotionQuota   *int
	Quantity         *int
	OperatorID       uint
	Remark           string
	VoucherURL       string
	// IdempotencyKey 幂等键，必填（R-21）。
	IdempotencyKey string
}

// GrantResult 发放结果。
type GrantResult struct {
	Payment    *membership.OfflinePayment             `json:"payment"`
	Membership *membership.MembershipUserLevelPackage `json:"membership"`
	Lots       []membership.MembershipUserBenefit     `json:"lots"`
	// Replayed 命中幂等键返回的是原结果，不是本次新发放的。
	// 上层要据此决定提示文案——不区分的话，运营重复点一次会以为又开通了一份。
	Replayed bool `json:"replayed"`
}

// Grant 登记收款并开通权益。
//
// 整个流程在一个事务里：校验商品 → 建收款单 → 建会员实例或权益批次
// → 发放额度批次 → 写发放流水。任何一步失败全部回滚。
func (service *GrantService) Grant(req GrantRequest) (*GrantResult, error) {
	if req.UserID == 0 {
		return nil, errors.New("请指定用户")
	}
	if req.OperatorID == 0 {
		// 线下收款是纯人工动作，没有操作人就无法追责。
		return nil, errors.New("缺少操作人")
	}
	if req.IdempotencyKey == "" {
		return nil, errors.New("缺少幂等键")
	}
	if req.Amount < 0 {
		return nil, errors.New("收款金额不能为负")
	}
	for _, quota := range []*int{req.RentContactQuota, req.PublishQuota, req.PromotionQuota} {
		if quota != nil && *quota < 0 {
			return nil, errors.New("权益额度不能为负")
		}
	}
	if req.ProductType != membership.ProductTypeMembership && (req.RentContactQuota != nil || req.PublishQuota != nil || req.PromotionQuota != nil) {
		return nil, errors.New("仅会员套餐支持调整会员权益额度")
	}
	if req.Quantity != nil {
		if req.ProductType != membership.ProductTypePackage {
			return nil, errors.New("仅独立权益包支持调整权益包数量")
		}
		if *req.Quantity <= 0 {
			return nil, errors.New("权益包数量必须大于 0")
		}
	}
	if req.PaymentDate.IsZero() {
		return nil, errors.New("请填写收款日期")
	}

	result := &GrantResult{}
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// ===== 幂等（R-21）=====
		// 重复幂等键必须返回原发放结果，不能重复增加额度。
		var existing membership.OfflinePayment
		err := tx.Where("idempotency_key = ?", req.IdempotencyKey).First(&existing).Error
		if err == nil {
			result.Payment = &existing
			result.Replayed = true
			return service.loadGrantedByPayment(tx, existing.ID, result)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 用户必须存在。不校验的话，运营把用户 ID 填错一位，
		// 额度会发给一个不存在的用户，而且不报错。
		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", req.UserID).First(&user).Error; err != nil {
			return errors.New("用户不存在")
		}

		startsAt := req.StartsAt
		if startsAt.IsZero() {
			startsAt = req.PaymentDate
		}

		switch req.ProductType {
		case membership.ProductTypeMembership:
			return service.grantMembership(tx, req, user, startsAt, result)
		case membership.ProductTypePackage:
			return service.grantPackage(tx, req, user, startsAt, result)
		default:
			return errors.New("商品类型不合法")
		}
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// grantMembership 开通会员套餐，并按套餐额度发放三种权益批次。
func (service *GrantService) grantMembership(
	tx *gorm.DB,
	req GrantRequest,
	user system.SysUser,
	startsAt time.Time,
	result *GrantResult,
) error {
	var plan membership.MembershipLevelPackage
	if err := tx.Where("code = ?", req.ProductCode).First(&plan).Error; err != nil {
		return errors.New("套餐不存在：" + req.ProductCode)
	}
	if !plan.Enabled {
		return errors.New("套餐已下架：" + plan.Name)
	}
	// 仅修改本次发放快照，不修改商品配置。
	if req.RentContactQuota != nil {
		plan.RentContactQuota = *req.RentContactQuota
	}
	if req.PublishQuota != nil {
		plan.PublishQuota = *req.PublishQuota
	}
	if req.PromotionQuota != nil {
		plan.PromotionQuota = *req.PromotionQuota
	}

	duration := req.DurationDays
	if duration <= 0 {
		duration = plan.DurationDays
	}

	// ===== R-20：到期日自动计算 =====
	// 续费顺延：如果用户当前会员还没到期，新会员从原到期日接上，
	// 而不是从今天开始——否则用户续费会损失剩余时间。
	// 规格说这个行为"必须由后台配置，默认顺延"，这里实现默认值。
	var current membership.MembershipUserLevelPackage
	err := tx.Where("user_id = ? AND status IN ?", req.UserID, []string{membership.MembershipActive, membership.MembershipPending}).
		Where("expires_at IS NOT NULL AND expires_at > ?", time.Now()).
		Order("expires_at desc, id desc").First(&current).Error
	if err == nil && current.ExpiresAt != nil && current.ExpiresAt.After(startsAt) {
		startsAt = *current.ExpiresAt
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	var expiresAt *time.Time
	if duration > 0 {
		t := startsAt.AddDate(0, 0, duration)
		expiresAt = &t
	}

	payment, err := service.createPayment(tx, req, user, plan.ID, startsAt, duration)
	if err != nil {
		return err
	}

	snapshot, err := json.Marshal(plan)
	if err != nil {
		return err
	}

	status := membership.MembershipActive
	if startsAt.After(time.Now()) {
		status = membership.MembershipPending
	}
	instance := membership.MembershipUserLevelPackage{
		UserID:       req.UserID,
		PlanID:       plan.ID,
		PlanCode:     plan.Code,
		StartsAt:     startsAt,
		ExpiresAt:    expiresAt,
		Status:       status,
		PlanSnapshot: string(snapshot),
		PaymentID:    payment.ID,
	}
	if err := tx.Create(&instance).Error; err != nil {
		return err
	}

	// 按套餐额度发放三种批次。额度为 0 的不建批次——
	// 建一个 total=0 的批次会让汇总接口返回一堆没用的零行。
	quotas := []struct {
		entitlementType string
		amount          int
	}{
		{membership.EntitlementPublishSlot, plan.PublishQuota},
		{membership.EntitlementPromotionSlot, plan.PromotionQuota},
		{membership.EntitlementLandlordContact, plan.RentContactQuota},
	}
	for _, quota := range quotas {
		if quota.amount <= 0 {
			continue
		}
		lot := membership.MembershipUserBenefit{
			UserID:             req.UserID,
			EntitlementType:    quota.entitlementType,
			SourceKind:         membership.SourceKindMembership,
			SourceProductID:    plan.ID,
			SourceProductCode:  plan.Code,
			SourcePaymentID:    payment.ID,
			SourceMembershipID: instance.ID,
			TotalAmount:        quota.amount,
			StartsAt:           startsAt,
			ExpiresAt:          expiresAt,
			Status:             membership.LotStatusActive,
			ProductSnapshot:    string(snapshot),
		}
		if err := tx.Create(&lot).Error; err != nil {
			return err
		}
		if err := service.writeGrantLog(tx, req, lot, membership.SourceKindMembership, plan.ID); err != nil {
			return err
		}
		result.Lots = append(result.Lots, lot)
	}

	result.Payment = payment
	result.Membership = &instance
	return nil
}

// grantPackage 发放独立权益包（录房包、直租查看包、房源推广包）。
func (service *GrantService) grantPackage(
	tx *gorm.DB,
	req GrantRequest,
	user system.SysUser,
	startsAt time.Time,
	result *GrantResult,
) error {
	var pkg membership.MembershipBenefitPackage
	if err := tx.Where("code = ?", req.ProductCode).First(&pkg).Error; err != nil {
		return errors.New("权益包不存在：" + req.ProductCode)
	}
	if !pkg.Enabled {
		return errors.New("权益包已下架：" + pkg.Name)
	}
	if req.Quantity != nil {
		pkg.Quantity = *req.Quantity
	}
	if pkg.Quantity <= 0 {
		return errors.New("权益包数量配置为 0，无法发放")
	}
	if !membership.IsValidEntitlementType(pkg.EntitlementType) {
		return errors.New("权益包的权益类型配置不合法：" + pkg.EntitlementType)
	}
	if pkg.PackageType == membership.PackagePromotion && pkg.EntitlementType != membership.EntitlementPromotionSlot {
		return errors.New("推广包的权益类型必须为 promotion_slot")
	}
	// Independent packages are available only to an effective paid member.
	now := time.Now()
	var current membership.MembershipUserLevelPackage
	if err := tx.Where("user_id = ? AND status IN ? AND starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)",
		req.UserID, []string{membership.MembershipActive, membership.MembershipPending}, now, now).
		Order("starts_at desc, id desc").First(&current).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("请先开通有效会员")
		}
		return err
	}
	var memberPlan membership.MembershipLevelPackage
	if err := tx.First(&memberPlan, current.PlanID).Error; err != nil {
		return err
	}
	if memberPlan.PlanType != membership.PlanTypePaid {
		return errors.New("仅初级或高级会员可购买权益包")
	}

	duration := req.DurationDays
	if duration <= 0 {
		duration = pkg.DurationDays
	}

	var expiresAt *time.Time
	if duration > 0 {
		t := startsAt.AddDate(0, 0, duration)
		expiresAt = &t
	} else {
		// A zero package duration follows the effective membership.
		expiresAt = current.ExpiresAt
	}

	payment, err := service.createPayment(tx, req, user, pkg.ID, startsAt, duration)
	if err != nil {
		return err
	}

	snapshot, err := json.Marshal(pkg)
	if err != nil {
		return err
	}

	// 每次购买生成一个独立批次，不累加到已有批次上
	//（规格「多个录房包和直租查看包的叠加方案」）。
	// 累加的话，两个包的到期时间不同就没法分别处理。
	lot := membership.MembershipUserBenefit{
		UserID:            req.UserID,
		EntitlementType:   pkg.EntitlementType,
		SourceKind:        membership.SourceKindPackage,
		SourceProductID:   pkg.ID,
		SourceProductCode: pkg.Code,
		SourcePaymentID:   payment.ID,
		TotalAmount:       pkg.Quantity,
		StartsAt:          startsAt,
		ExpiresAt:         expiresAt,
		Status:            membership.LotStatusActive,
		ProductSnapshot:   string(snapshot),
	}
	if err := tx.Create(&lot).Error; err != nil {
		return err
	}
	if err := service.writeGrantLog(tx, req, lot, membership.SourceKindPackage, pkg.ID); err != nil {
		return err
	}

	result.Payment = payment
	result.Lots = append(result.Lots, lot)
	return nil
}

// createPayment 建收款单。
func (service *GrantService) createPayment(
	tx *gorm.DB,
	req GrantRequest,
	user system.SysUser,
	productID uint,
	startsAt time.Time,
	duration int,
) (*membership.OfflinePayment, error) {
	payment := membership.OfflinePayment{
		UserID: req.UserID,
		// 冗余当时的手机号：用户以后改号不影响这条收款记录，
		// 对账要的是"当时付钱的是谁"。
		UserPhone:      user.Phone,
		ProductType:    req.ProductType,
		ProductID:      productID,
		ProductCode:    req.ProductCode,
		Amount:         req.Amount,
		PaymentDate:    req.PaymentDate,
		StartsAt:       startsAt,
		DurationDays:   duration,
		Status:         membership.PaymentActive,
		OperatorID:     req.OperatorID,
		Remark:         req.Remark,
		VoucherURL:     req.VoucherURL,
		IdempotencyKey: req.IdempotencyKey,
	}
	if err := tx.Create(&payment).Error; err != nil {
		return nil, err
	}
	return &payment, nil
}

// writeGrantLog 写发放流水。
//
// 幂等键里带上权益类型：一次会员开通会产生三条发放流水
// （录入、推广、直租各一条），它们共用收款单的幂等键，
// 但流水表的幂等键是唯一索引，不加后缀会插入失败。
func (service *GrantService) writeGrantLog(
	tx *gorm.DB,
	req GrantRequest,
	lot membership.MembershipUserBenefit,
	sourceType string,
	sourceID uint,
) error {
	log := membership.MembershipUserBenefitRecord{
		UserID:           req.UserID,
		EntitlementType:  lot.EntitlementType,
		SourceType:       sourceType,
		SourceID:         sourceID,
		EntitlementLotID: lot.ID,
		Action:           "grant",
		ChangeAmount:     lot.TotalAmount,
		BalanceAfter:     lot.TotalAmount,
		OperatorID:       req.OperatorID,
		IdempotencyKey:   "grant:" + req.IdempotencyKey + ":" + lot.EntitlementType,
		Remark:           req.Remark,
	}
	return tx.Create(&log).Error
}

// loadGrantedByPayment 命中幂等键时，把原来发放的内容读出来。
//
// 不能只返回收款单：调用方要知道当初开通了什么，
// 否则重复提交的响应和首次提交的响应结构不一致，前端得写两套解析。
func (service *GrantService) loadGrantedByPayment(tx *gorm.DB, paymentID uint, result *GrantResult) error {
	var instance membership.MembershipUserLevelPackage
	err := tx.Where("payment_id = ?", paymentID).First(&instance).Error
	if err == nil {
		result.Membership = &instance
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	var lots []membership.MembershipUserBenefit
	if err := tx.Where("source_payment_id = ?", paymentID).Find(&lots).Error; err != nil {
		return err
	}
	result.Lots = lots
	return nil
}

// CancelPayment 作废收款（R-19）。
//
// 作废不删记录、不改 used_amount，而是把批次置为 cancelled 并写反向流水
// （规格：「不能直接把 used_amount 改成负数」）。
//
// 已消费过的独立包不允许作废（产品已确认）：钱已经花出去了，
// 作废会让额度变负或者需要人工追回，后台不提供这个入口。
func (service *GrantService) CancelPayment(paymentID, operatorID uint, reason string) error {
	if paymentID == 0 {
		return errors.New("请指定收款单")
	}
	if operatorID == 0 {
		return errors.New("缺少操作人")
	}
	if reason == "" {
		// 作废要有原因：这是会收回用户已付费权益的动作，
		// 没有原因的话事后无法解释。
		return errors.New("请填写作废原因")
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var payment membership.OfflinePayment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", paymentID).First(&payment).Error; err != nil {
			return err
		}
		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, payment.UserID).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&payment, paymentID).Error; err != nil {
			return err
		}
		if payment.Status == membership.PaymentCancelled {
			return errors.New("该收款单已作废")
		}

		var lots []membership.MembershipUserBenefit
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("source_payment_id = ?", paymentID).Find(&lots).Error; err != nil {
			return err
		}
		nowForUsage := time.Now()
		var activeLots []membership.MembershipUserBenefit
		if err := tx.Where("user_id = ? AND status = ? AND starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)", payment.UserID, membership.LotStatusActive, nowForUsage, nowForUsage).Order(lotOrder).Find(&activeLots).Error; err != nil {
			return err
		}
		if err := projectSlotUsage(tx, payment.UserID, activeLots); err != nil {
			return err
		}
		projected := make(map[uint]int, len(activeLots))
		for _, item := range activeLots {
			projected[item.ID] = item.AllocatedAmount
		}
		for _, lot := range lots {
			if lot.UsedAmount > 0 {
				return errors.New("该收款对应的权益已被使用，不能作废，请转人工处理")
			}
			if lot.Status == membership.LotStatusCancelled {
				// A manual disable may already have revoked this benefit. Keep the
				// consumed-benefit guard above, but do not count/reverse it twice.
				continue
			}
			if membership.IsSlotEntitlement(lot.EntitlementType) && projected[lot.ID] > 0 {
				return errors.New("该收款对应的权益已被使用，不能作废，请转人工处理")
			}
			if membership.IsSlotEntitlement(lot.EntitlementType) && lot.Status == membership.LotStatusActive && !lot.StartsAt.After(time.Now()) && (lot.ExpiresAt == nil || lot.ExpiresAt.After(time.Now())) {
				var capacity, count int64
				now := time.Now()
				if err := tx.Model(&membership.MembershipUserBenefit{}).Where("user_id = ? AND entitlement_type = ? AND status = ? AND source_payment_id <> ? AND starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)", payment.UserID, lot.EntitlementType, membership.LotStatusActive, paymentID, now, now).Select("COALESCE(SUM(total_amount), 0)").Scan(&capacity).Error; err != nil {
					return err
				}
				q := tx.Model(&house.Resource{}).Scopes(house.ScopeAgentResources).Where("owner = ? AND status = ?", payment.UserID, house.ResourceStatusOnShelf)
				if lot.EntitlementType == membership.EntitlementPromotionSlot {
					q = q.Where("is_promoted = ?", true)
				}
				if err := q.Count(&count).Error; err != nil {
					return err
				}
				if count > capacity {
					return errors.New("作废后有效额度不足以覆盖当前房源，请转人工处理")
				}
			}
		}

		now := time.Now()
		if err := tx.Model(&membership.OfflinePayment{}).
			Where("id = ? AND status = ?", paymentID, membership.PaymentActive).
			Updates(map[string]interface{}{
				"status":             membership.PaymentCancelled,
				"cancelled_at":       now,
				"cancel_operator_id": operatorID,
				"cancel_reason":      reason,
			}).Error; err != nil {
			return err
		}

		for _, lot := range lots {
			if lot.Status == membership.LotStatusCancelled {
				continue
			}
			if err := tx.Model(&membership.MembershipUserBenefit{}).
				Where("id = ?", lot.ID).
				Update("status", membership.LotStatusCancelled).Error; err != nil {
				return err
			}
			// 反向流水，不改原流水。
			reverse := membership.MembershipUserBenefitRecord{
				UserID:           lot.UserID,
				EntitlementType:  lot.EntitlementType,
				SourceType:       "reverse",
				SourceID:         paymentID,
				EntitlementLotID: lot.ID,
				Action:           "reverse",
				ChangeAmount:     -lot.TotalAmount,
				BalanceAfter:     0,
				OperatorID:       operatorID,
				IdempotencyKey:   "grant:" + payment.IdempotencyKey + ":reverse:" + lot.EntitlementType,
				Remark:           reason,
			}
			if err := tx.Create(&reverse).Error; err != nil {
				return err
			}
		}

		// 会员实例跟着作废。
		return tx.Model(&membership.MembershipUserLevelPackage{}).
			Where("payment_id = ?", paymentID).
			Update("status", membership.MembershipCancelled).Error
	})
}
