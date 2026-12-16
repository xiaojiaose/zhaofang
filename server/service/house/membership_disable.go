package house

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	systemModel "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DisableMembershipPayment immediately revokes the benefit grant linked to a
// payment while preserving the payment record and its revenue statistics.
// Excess agent listings/promotions are reconciled in the same transaction.
func (service *ResourceService) DisableMembershipPayment(paymentID, operatorID uint, reason string) error {
	if paymentID == 0 || operatorID == 0 {
		return errors.New("停用参数不完整")
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return errors.New("请填写停用原因")
	}

	var changedResourceIDs []uint
	var resourcesToRelease []uint
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var payment membershipModel.OfflinePayment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&payment, paymentID).Error; err != nil {
			return err
		}
		if payment.Status == membershipModel.PaymentCancelled {
			return errors.New("该收款已作废，不能停用")
		}
		var user systemModel.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, payment.UserID).Error; err != nil {
			return err
		}

		var instance membershipModel.MembershipUserLevelPackage
		instanceErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("payment_id = ?", paymentID).First(&instance).Error
		if instanceErr != nil && !errors.Is(instanceErr, gorm.ErrRecordNotFound) {
			return instanceErr
		}
		var lots []membershipModel.MembershipUserBenefit
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("source_payment_id = ?", paymentID).Find(&lots).Error; err != nil {
			return err
		}
		if instanceErr != nil && len(lots) == 0 {
			return errors.New("该收款没有可停用的会员或权益")
		}

		if instanceErr == nil && instance.Status != membershipModel.MembershipCancelled {
			if err := tx.Model(&membershipModel.MembershipUserLevelPackage{}).Where("id = ?", instance.ID).Update("status", membershipModel.MembershipCancelled).Error; err != nil {
				return err
			}
			if err := (&auditService.RecorderService{}).Record(tx, auditService.Event{
				EventType: auditModel.EventEntitlementDisabled, ObjectType: auditModel.ObjectEntitlement, ObjectID: instance.ID,
				OperatorID: operatorID, OperatorType: auditModel.OperatorAdmin, Source: auditModel.SourceAdmin,
				BeforeState: instance.Status, AfterState: membershipModel.MembershipCancelled,
				Reason: "membership_disabled", ReasonText: reason,
				Detail: map[string]interface{}{"paymentId": paymentID, "productCode": instance.PlanCode},
			}); err != nil {
				return err
			}
		}
		now := time.Now()
		for _, lot := range lots {
			if lot.Status == membershipModel.LotStatusCancelled {
				continue
			}
			if err := tx.Model(&membershipModel.MembershipUserBenefit{}).
				Where("id = ? AND status = ?", lot.ID, lot.Status).
				Update("status", membershipModel.LotStatusCancelled).Error; err != nil {
				return err
			}
			remaining := 0
			if lot.Status == membershipModel.LotStatusActive && (lot.ExpiresAt == nil || lot.ExpiresAt.After(now)) {
				remaining = lot.TotalAmount - lot.UsedAmount
				if membershipModel.IsSlotEntitlement(lot.EntitlementType) {
					remaining = lot.TotalAmount
				}
			}
			if remaining < 0 {
				remaining = 0
			}
			if remaining > 0 {
				reverse := membershipModel.MembershipUserBenefitRecord{
					UserID: lot.UserID, EntitlementType: lot.EntitlementType, EntitlementLotID: lot.ID,
					Action: "reverse", ChangeAmount: -remaining, BalanceAfter: 0,
					SourceType: "disable", SourceID: paymentID, OperatorID: operatorID,
					IdempotencyKey: fmt.Sprintf("grant:%d:disable:%s", paymentID, lot.EntitlementType),
					Remark:         reason,
				}
				if err := tx.Create(&reverse).Error; err != nil {
					return err
				}
			}
			if err := (&auditService.RecorderService{}).Record(tx, auditService.Event{
				EventType: auditModel.EventEntitlementDisabled, ObjectType: auditModel.ObjectEntitlement, ObjectID: lot.ID,
				OperatorID: operatorID, OperatorType: auditModel.OperatorAdmin, Source: auditModel.SourceAdmin,
				BeforeState: lot.Status, AfterState: membershipModel.LotStatusCancelled,
				Reason: "membership_disabled", ReasonText: reason,
				Detail: map[string]interface{}{"paymentId": paymentID, "entitlementType": lot.EntitlementType, "revokedAmount": remaining},
			}); err != nil {
				return err
			}
		}

		publishCapacity, err := activeEntitlementCapacity(tx, payment.UserID, membershipModel.EntitlementPublishSlot, now)
		if err != nil {
			return err
		}
		publishResources, err := latestOnShelfAgentResources(tx, payment.UserID)
		if err != nil {
			return err
		}
		publishExcess := len(publishResources) - publishCapacity
		for i := 0; i < publishExcess; i++ {
			resource := publishResources[i]
			if err := tx.Model(&houseModel.Resource{}).Where("id = ? AND status = ?", resource.ID, houseModel.ResourceStatusOnShelf).
				Updates(map[string]interface{}{
					"status":           houseModel.ResourceStatusOffShelf,
					"off_shelf_reason": houseModel.OffShelfReasonMembershipDisabled,
					"off_shelf_source": "admin",
					"updated_last_at":  now,
					"is_promoted":      false,
				}).Error; err != nil {
				return err
			}
			if resource.IsPromoted {
				if err := WritePromotionLedgerTx(tx, payment.UserID, resource.ID, "release", 1, "会员权益停用后下架释放推广位"); err != nil {
					return err
				}
			}
			if err := (&auditService.RecorderService{}).Record(tx, auditService.Event{
				EventType: auditModel.EventResourceOffShelf, ObjectType: auditModel.ObjectResource, ObjectID: resource.ID,
				OperatorID: operatorID, OperatorType: auditModel.OperatorAdmin, Source: auditModel.SourceAdmin,
				BeforeState: houseModel.ResourceStatusOnShelf, AfterState: houseModel.ResourceStatusOffShelf,
				Reason: houseModel.OffShelfReasonMembershipDisabled, ReasonText: "会员权益停用后有效录房额度不足",
				Detail: map[string]interface{}{"paymentId": paymentID, "reason": reason},
			}); err != nil {
				return err
			}
			changedResourceIDs = append(changedResourceIDs, resource.ID)
			resourcesToRelease = append(resourcesToRelease, resource.ID)
		}

		promotionCapacity, err := activeEntitlementCapacity(tx, payment.UserID, membershipModel.EntitlementPromotionSlot, now)
		if err != nil {
			return err
		}
		var promoted []houseModel.Resource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Scopes(houseModel.ScopeAgentResources).
			Where("owner = ? AND status = ? AND is_promoted = ?", payment.UserID, houseModel.ResourceStatusOnShelf, true).
			Order("CASE WHEN promoted_at IS NULL THEN 1 ELSE 0 END, promoted_at DESC, id DESC").Find(&promoted).Error; err != nil {
			return err
		}
		promotionExcess := len(promoted) - promotionCapacity
		for i := 0; i < promotionExcess; i++ {
			resource := promoted[i]
			if err := tx.Model(&houseModel.Resource{}).Where("id = ? AND is_promoted = ?", resource.ID, true).
				Updates(map[string]interface{}{"is_promoted": false, "updated_last_at": now}).Error; err != nil {
				return err
			}
			if err := WritePromotionLedgerTx(tx, payment.UserID, resource.ID, "release", 1, "会员权益停用后推广额度不足"); err != nil {
				return err
			}
			if err := (&auditService.RecorderService{}).Record(tx, auditService.Event{
				EventType: auditModel.EventEntitlementDisabled, ObjectType: auditModel.ObjectResource, ObjectID: resource.ID,
				OperatorID: operatorID, OperatorType: auditModel.OperatorAdmin, Source: auditModel.SourceAdmin,
				BeforeState: "promoted", AfterState: "not_promoted",
				Reason: "promotion_capacity_reduced", ReasonText: "会员权益停用后有效推广额度不足",
				Detail: map[string]interface{}{"paymentId": paymentID, "reason": reason},
			}); err != nil {
				return err
			}
			changedResourceIDs = append(changedResourceIDs, resource.ID)
		}
		for _, resourceID := range changedResourceIDs {
			if err := (&IndexSyncService{}).EnqueueTx(tx, resourceID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, resourceID := range resourcesToRelease {
		if err := (&VirtualNumberService{}).ReleaseByResource(nil, resourceID, "会员权益停用导致房源下架"); err != nil {
			global.GVA_LOG.Error("会员权益停用后解绑虚拟号失败", zap.Uint("resourceID", resourceID), zap.Error(err))
		}
	}
	if len(changedResourceIDs) > 0 && global.Gva_ResourceSearch != nil {
		if err := service.SyncIndexByIDs(changedResourceIDs); err != nil {
			global.GVA_LOG.Error("会员权益停用后索引同步失败", zap.Error(err))
		}
	}
	return nil
}

func activeEntitlementCapacity(tx *gorm.DB, userID uint, entitlementType string, now time.Time) (int, error) {
	var capacity int64
	if err := tx.Model(&membershipModel.MembershipUserBenefit{}).
		Where("user_id = ? AND entitlement_type = ? AND status = ? AND starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)", userID, entitlementType, membershipModel.LotStatusActive, now, now).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&capacity).Error; err != nil {
		return 0, err
	}
	return int(capacity), nil
}

func latestOnShelfAgentResources(tx *gorm.DB, userID uint) ([]houseModel.Resource, error) {
	var resources []houseModel.Resource
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Scopes(houseModel.ScopeAgentResources).
		Where("owner = ? AND status = ?", userID, houseModel.ResourceStatusOnShelf).
		Order("CASE WHEN published_at IS NULL THEN 1 ELSE 0 END, published_at DESC, id DESC").Find(&resources).Error
	return resources, err
}
