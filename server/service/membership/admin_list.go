package membership

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
)

const (
	AdminGrantStatusActive    = "active"
	AdminGrantStatusPending   = "pending"
	AdminGrantStatusExpired   = "expired"
	AdminGrantStatusCancelled = "cancelled"
)

type AdminGrantListQuery struct {
	Phone    string
	Status   string
	Page     int
	PageSize int
}

type AdminGrantBenefit struct {
	EntitlementType string `json:"entitlementType"`
	Total           int    `json:"total"`
	Used            int    `json:"used"`
	Allocated       int    `json:"allocated"`
	Remaining       int    `json:"remaining"`
}

type AdminGrantListItem struct {
	PaymentID     uint                `json:"paymentId"`
	UserID        uint                `json:"userId"`
	UserName      string              `json:"userName"`
	Phone         string              `json:"phone"`
	ProductType   string              `json:"productType"`
	ProductCode   string              `json:"productCode"`
	ProductName   string              `json:"productName"`
	Benefits      []AdminGrantBenefit `json:"benefits"`
	StartsAt      time.Time           `json:"startsAt"`
	ExpiresAt     *time.Time          `json:"expiresAt"`
	RemainingDays int                 `json:"remainingDays"`
	Amount        int                 `json:"amount"`
	Status        string              `json:"status"`
	StatusLabel   string              `json:"statusLabel"`
}

type AdminGrantListService struct{}

// List returns one row for each membership/package grant, with the benefit
// snapshot attached to the payment that issued it.
func (service *AdminGrantListService) List(q AdminGrantListQuery) ([]AdminGrantListItem, int64, int, int, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}
	now := time.Now()
	db := global.GVA_DB.Model(&membershipModel.OfflinePayment{})
	if phone := strings.TrimSpace(q.Phone); phone != "" {
		db = db.Where("user_phone LIKE ?", "%"+phone+"%")
	}
	var err error
	db, err = filterAdminGrantStatus(db, q.Status, now)
	if err != nil {
		return nil, 0, page, pageSize, err
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, page, pageSize, err
	}
	var payments []membershipModel.OfflinePayment
	if err := db.Order("payment_date desc, id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&payments).Error; err != nil {
		return nil, 0, page, pageSize, err
	}
	if len(payments) == 0 {
		return []AdminGrantListItem{}, total, page, pageSize, nil
	}

	paymentIDs := make([]uint, 0, len(payments))
	userIDs := make([]uint, 0, len(payments))
	seenUsers := make(map[uint]bool, len(payments))
	for _, payment := range payments {
		paymentIDs = append(paymentIDs, payment.ID)
		if !seenUsers[payment.UserID] {
			seenUsers[payment.UserID] = true
			userIDs = append(userIDs, payment.UserID)
		}
	}

	memberships := make(map[uint]membershipModel.MembershipUserLevelPackage, len(payments))
	var instances []membershipModel.MembershipUserLevelPackage
	if err := global.GVA_DB.Where("payment_id IN ?", paymentIDs).Find(&instances).Error; err != nil {
		return nil, 0, page, pageSize, err
	}
	for _, instance := range instances {
		memberships[instance.PaymentID] = instance
	}

	lotsByPayment := make(map[uint][]membershipModel.MembershipUserBenefit, len(payments))
	var paymentLots []membershipModel.MembershipUserBenefit
	if err := global.GVA_DB.Where("source_payment_id IN ?", paymentIDs).Find(&paymentLots).Error; err != nil {
		return nil, 0, page, pageSize, err
	}
	for _, lot := range paymentLots {
		lotsByPayment[lot.SourcePaymentID] = append(lotsByPayment[lot.SourcePaymentID], lot)
	}

	users := make(map[uint]system.SysUser, len(userIDs))
	var userRows []system.SysUser
	if len(userIDs) > 0 {
		if err := global.GVA_DB.Where("id IN ?", userIDs).Find(&userRows).Error; err != nil {
			return nil, 0, page, pageSize, err
		}
	}
	for _, user := range userRows {
		users[user.ID] = user
	}

	allocatedByLot, err := adminGrantAllocations(global.GVA_DB, userIDs, now)
	if err != nil {
		return nil, 0, page, pageSize, err
	}

	result := make([]AdminGrantListItem, 0, len(payments))
	for _, payment := range payments {
		user := users[payment.UserID]
		item := AdminGrantListItem{
			PaymentID: payment.ID, UserID: payment.UserID, UserName: userDisplayName(user),
			Phone: payment.UserPhone, ProductType: payment.ProductType, ProductCode: payment.ProductCode,
			Amount: payment.Amount,
		}
		paymentLots := lotsByPayment[payment.ID]
		if payment.ProductType == membershipModel.ProductTypeMembership {
			instance, ok := memberships[payment.ID]
			if ok {
				item.StartsAt, item.ExpiresAt = instance.StartsAt, instance.ExpiresAt
				var snapshot membershipModel.MembershipLevelPackage
				if json.Unmarshal([]byte(instance.PlanSnapshot), &snapshot) == nil {
					item.ProductName = snapshot.Name
					item.Benefits = []AdminGrantBenefit{
						{EntitlementType: membershipModel.EntitlementLandlordContact, Total: snapshot.RentContactQuota},
						{EntitlementType: membershipModel.EntitlementPublishSlot, Total: snapshot.PublishQuota},
						{EntitlementType: membershipModel.EntitlementPromotionSlot, Total: snapshot.PromotionQuota},
					}
				} else {
					item.ProductName = instance.PlanCode
				}
				item.Status = membershipGrantStatus(payment.Status, instance.Status, instance.StartsAt, instance.ExpiresAt, now)
			} else {
				item.Status = paymentOnlyStatus(payment.Status)
			}
			applyAdminGrantLots(&item, paymentLots, allocatedByLot)
		} else {
			if len(paymentLots) > 0 {
				lot := paymentLots[0]
				item.StartsAt, item.ExpiresAt = lot.StartsAt, lot.ExpiresAt
				var snapshot membershipModel.MembershipBenefitPackage
				if json.Unmarshal([]byte(lot.ProductSnapshot), &snapshot) == nil {
					item.ProductName = snapshot.Name
				}
				if item.ProductName == "" {
					item.ProductName = lot.SourceProductCode
				}
				item.Status = membershipGrantStatus(payment.Status, lot.Status, lot.StartsAt, lot.ExpiresAt, now)
				item.Benefits = []AdminGrantBenefit{{EntitlementType: lot.EntitlementType, Total: lot.TotalAmount}}
				applyAdminGrantLots(&item, paymentLots, allocatedByLot)
			} else {
				item.Status = paymentOnlyStatus(payment.Status)
				item.ProductName = payment.ProductCode
			}
		}
		if item.Status == "" {
			item.Status = paymentOnlyStatus(payment.Status)
		}
		item.StatusLabel = adminGrantStatusLabel(item.Status)
		if item.ExpiresAt != nil && item.Status != AdminGrantStatusExpired {
			remaining := int(math.Ceil(item.ExpiresAt.Sub(now).Hours() / 24))
			if remaining > 0 {
				item.RemainingDays = remaining
			}
		}
		result = append(result, item)
	}
	return result, total, page, pageSize, nil
}

func filterAdminGrantStatus(db *gorm.DB, status string, now time.Time) (*gorm.DB, error) {
	const memberExists = `EXISTS (SELECT 1 FROM membership_user_level_packages m WHERE m.payment_id = offline_payments.id AND m.status IN ? AND m.starts_at <= ? AND (m.expires_at IS NULL OR m.expires_at > ?))`
	const packageExists = `EXISTS (SELECT 1 FROM membership_user_benefits b WHERE b.source_payment_id = offline_payments.id AND b.status = ? AND b.starts_at <= ? AND (b.expires_at IS NULL OR b.expires_at > ?))`
	switch status {
	case "":
		return db, nil
	case AdminGrantStatusActive:
		return db.Where("offline_payments.status = ? AND ((offline_payments.product_type = ? AND "+memberExists+") OR (offline_payments.product_type = ? AND "+packageExists+"))",
			membershipModel.PaymentActive,
			membershipModel.ProductTypeMembership, []string{membershipModel.MembershipActive, membershipModel.MembershipPending}, now, now,
			membershipModel.ProductTypePackage, membershipModel.LotStatusActive, now, now), nil
	case AdminGrantStatusPending:
		return db.Where("offline_payments.status = ? AND ((offline_payments.product_type = ? AND EXISTS (SELECT 1 FROM membership_user_level_packages m WHERE m.payment_id = offline_payments.id AND m.status IN ? AND m.starts_at > ?)) OR (offline_payments.product_type = ? AND EXISTS (SELECT 1 FROM membership_user_benefits b WHERE b.source_payment_id = offline_payments.id AND b.status = ? AND b.starts_at > ?)))",
			membershipModel.PaymentActive, membershipModel.ProductTypeMembership, []string{membershipModel.MembershipPending, membershipModel.MembershipActive}, now,
			membershipModel.ProductTypePackage, membershipModel.LotStatusActive, now), nil
	case AdminGrantStatusExpired:
		return db.Where("offline_payments.status = ? AND ((offline_payments.product_type = ? AND EXISTS (SELECT 1 FROM membership_user_level_packages m WHERE m.payment_id = offline_payments.id AND (m.status = ? OR (m.status IN ? AND m.expires_at IS NOT NULL AND m.expires_at <= ?)))) OR (offline_payments.product_type = ? AND EXISTS (SELECT 1 FROM membership_user_benefits b WHERE b.source_payment_id = offline_payments.id AND (b.status = ? OR (b.status = ? AND b.expires_at IS NOT NULL AND b.expires_at <= ?)))))",
			membershipModel.PaymentActive,
			membershipModel.ProductTypeMembership, membershipModel.MembershipExpired, []string{membershipModel.MembershipActive, membershipModel.MembershipPending}, now,
			membershipModel.ProductTypePackage, membershipModel.LotStatusExpired, membershipModel.LotStatusActive, now), nil
	case AdminGrantStatusCancelled:
		return db.Where("offline_payments.status = ? OR (offline_payments.product_type = ? AND EXISTS (SELECT 1 FROM membership_user_level_packages m WHERE m.payment_id = offline_payments.id AND m.status = ?)) OR (offline_payments.product_type = ? AND EXISTS (SELECT 1 FROM membership_user_benefits b WHERE b.source_payment_id = offline_payments.id AND b.status = ?))",
			membershipModel.PaymentCancelled,
			membershipModel.ProductTypeMembership, membershipModel.MembershipCancelled,
			membershipModel.ProductTypePackage, membershipModel.LotStatusCancelled), nil
	default:
		return nil, errors.New("会员状态筛选值不合法")
	}
}

func applyAdminGrantLots(item *AdminGrantListItem, lots []membershipModel.MembershipUserBenefit, allocations map[uint]int) {
	for i := range item.Benefits {
		for _, lot := range lots {
			if lot.EntitlementType != item.Benefits[i].EntitlementType {
				continue
			}
			item.Benefits[i].Total = lot.TotalAmount
			item.Benefits[i].Used = lot.UsedAmount
			item.Benefits[i].Allocated = allocations[lot.ID]
			item.Benefits[i].Remaining = max(0, lot.TotalAmount-lot.UsedAmount-allocations[lot.ID])
		}
	}
}

func membershipGrantStatus(paymentStatus, sourceStatus string, startsAt time.Time, expiresAt *time.Time, now time.Time) string {
	if paymentStatus == membershipModel.PaymentCancelled || sourceStatus == membershipModel.MembershipCancelled || sourceStatus == membershipModel.LotStatusCancelled {
		return AdminGrantStatusCancelled
	}
	if sourceStatus == membershipModel.MembershipExpired || sourceStatus == membershipModel.LotStatusExpired || (expiresAt != nil && !expiresAt.After(now)) {
		return AdminGrantStatusExpired
	}
	if startsAt.After(now) || sourceStatus == membershipModel.MembershipPending {
		return AdminGrantStatusPending
	}
	if paymentStatus == membershipModel.PaymentActive && (sourceStatus == membershipModel.MembershipActive || sourceStatus == membershipModel.LotStatusActive) {
		return AdminGrantStatusActive
	}
	return sourceStatus
}

func paymentOnlyStatus(paymentStatus string) string {
	if paymentStatus == membershipModel.PaymentCancelled {
		return AdminGrantStatusCancelled
	}
	return paymentStatus
}

func adminGrantStatusLabel(status string) string {
	switch status {
	case AdminGrantStatusActive:
		return "有效"
	case AdminGrantStatusPending:
		return "待生效"
	case AdminGrantStatusExpired:
		return "到期"
	case AdminGrantStatusCancelled:
		return "已停用"
	default:
		return status
	}
}

func userDisplayName(user system.SysUser) string {
	if user.NickName != "" && user.NickName != "系统用户" {
		return user.NickName
	}
	if user.WxNickName != "" {
		return user.WxNickName
	}
	return user.Username
}

func adminGrantAllocations(db *gorm.DB, userIDs []uint, now time.Time) (map[uint]int, error) {
	allocations := map[uint]int{}
	if len(userIDs) == 0 {
		return allocations, nil
	}
	var activeLots []membershipModel.MembershipUserBenefit
	if err := db.Where("user_id IN ? AND status = ? AND starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)", userIDs, membershipModel.LotStatusActive, now, now).
		Order("user_id asc").Order(lotOrder).Find(&activeLots).Error; err != nil {
		return nil, err
	}
	usage := map[uint]map[string]int{}
	loadUsage := func(promoted bool, entitlementType string) error {
		q := db.Model(&houseModel.Resource{}).Scopes(houseModel.ScopeAgentResources).Select("owner, COUNT(*) AS total").Where("owner IN ? AND status = ?", userIDs, houseModel.ResourceStatusOnShelf)
		if promoted {
			q = q.Where("is_promoted = ?", true)
		}
		var rows []struct {
			Owner uint
			Total int64
		}
		if err := q.Group("owner").Scan(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			if usage[row.Owner] == nil {
				usage[row.Owner] = map[string]int{}
			}
			usage[row.Owner][entitlementType] = int(row.Total)
		}
		return nil
	}
	if err := loadUsage(false, membershipModel.EntitlementPublishSlot); err != nil {
		return nil, err
	}
	if err := loadUsage(true, membershipModel.EntitlementPromotionSlot); err != nil {
		return nil, err
	}
	lotsByUser := map[uint][]membershipModel.MembershipUserBenefit{}
	for _, lot := range activeLots {
		lotsByUser[lot.UserID] = append(lotsByUser[lot.UserID], lot)
	}
	for userID, lots := range lotsByUser {
		remainingUsage := usage[userID]
		if remainingUsage == nil {
			remainingUsage = map[string]int{}
		}
		for i := range lots {
			lot := &lots[i]
			if !membershipModel.IsSlotEntitlement(lot.EntitlementType) {
				continue
			}
			allocated := remainingUsage[lot.EntitlementType]
			if allocated > lot.TotalAmount {
				allocated = lot.TotalAmount
			}
			lot.AllocatedAmount = max(allocated, 0)
			remainingUsage[lot.EntitlementType] -= lot.AllocatedAmount
			allocations[lot.ID] = lot.AllocatedAmount
		}
		for entitlementType, excess := range remainingUsage {
			if excess <= 0 {
				continue
			}
			for i := len(lots) - 1; i >= 0; i-- {
				if lots[i].EntitlementType == entitlementType {
					allocations[lots[i].ID] += excess
					break
				}
			}
		}
	}
	return allocations, nil
}
