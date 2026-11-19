package task

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const expireBatchSize = 100

// EntitlementExpiry reconciles resources against total active capacity.
func EntitlementExpiry(db *gorm.DB) error {
	entitlement := membershipService.EntitlementService{}
	if _, err := entitlement.ExpireMemberships(expireBatchSize); err != nil {
		global.GVA_LOG.Error("会员到期状态更新失败", zap.Error(err))
	}
	lots, err := entitlement.ClaimExpiredLots(expireBatchSize)
	if err != nil {
		return err
	}
	var firstErr error
	for _, lot := range lots {
		changed, err := reconcileExpiredLot(db, lot)
		if releaseErr := entitlement.ReleaseExpiryClaim(lot.ID, lot.ExpiryClaimToken); releaseErr != nil && err == nil {
			err = releaseErr
		}
		if err != nil {
			global.GVA_LOG.Error("权益到期核算失败，将重试", zap.Uint("lotID", lot.ID), zap.Error(err))
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if len(changed) > 0 && global.Gva_ResourceSearch != nil {
			if err := (&houseService.ResourceService{}).SyncIndexByIDs(changed); err != nil {
				global.GVA_LOG.Error("权益到期索引同步失败", zap.Error(err))
			}
		}
	}
	return firstErr
}

func reconcileExpiredLot(db *gorm.DB, lot membershipModel.MembershipUserBenefit) ([]uint, error) {
	var changed []uint
	err := db.Transaction(func(tx *gorm.DB) error {
		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, lot.UserID).Error; err != nil {
			return err
		}
		var current membershipModel.MembershipUserBenefit
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND expiry_claim_token = ? AND expiry_reconciled = ?", lot.ID, lot.ExpiryClaimToken, false).First(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if membershipModel.IsSlotEntitlement(lot.EntitlementType) {
			now := time.Now()
			capacity := func(typ string) (int64, error) {
				var n int64
				err := tx.Model(&membershipModel.MembershipUserBenefit{}).Where("user_id = ? AND entitlement_type = ? AND status = ? AND starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)", lot.UserID, typ, membershipModel.LotStatusActive, now, now).Select("COALESCE(SUM(total_amount), 0)").Scan(&n).Error
				return n, err
			}
			// Always process publication before promotion, including simultaneous expiries.
			publishCap, err := capacity(membershipModel.EntitlementPublishSlot)
			if err != nil {
				return err
			}
			promoCap, err := capacity(membershipModel.EntitlementPromotionSlot)
			if err != nil {
				return err
			}
			var resources []houseModel.Resource
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Scopes(houseModel.ScopeAgentResources).Where("owner = ? AND status = ?", lot.UserID, houseModel.ResourceStatusOnShelf).Order("CASE WHEN published_at IS NULL THEN 1 ELSE 0 END, published_at DESC, id DESC").Find(&resources).Error; err != nil {
				return err
			}
			excess := int64(len(resources)) - publishCap
			for i := int64(0); i < excess; i++ {
				resource := resources[i]
				if err := tx.Model(&houseModel.Resource{}).Where("id = ?", resource.ID).Updates(map[string]interface{}{"status": houseModel.ResourceStatusOffShelf, "off_shelf_reason": houseModel.OffShelfReasonEntitlementExpired, "off_shelf_source": "system", "updated_last_at": now, "is_promoted": false}).Error; err != nil {
					return err
				}
				if err := (&houseService.VirtualNumberService{}).ReleaseByResource(tx, resource.ID, "权益到期下架"); err != nil {
					return err
				}
				if err := (&auditService.RecorderService{}).Record(tx, auditService.Event{EventType: auditModel.EventResourceOffShelf, ObjectType: auditModel.ObjectResource, ObjectID: resource.ID, OperatorType: auditModel.OperatorSystem, Source: auditModel.SourceTimer, BeforeState: houseModel.ResourceStatusOnShelf, AfterState: houseModel.ResourceStatusOffShelf, Reason: houseModel.OffShelfReasonEntitlementExpired, ReasonText: "有效录房额度不足，按最近上架时间下架"}); err != nil {
					return err
				}
				changed = append(changed, resource.ID)
			}
			var promoted []houseModel.Resource
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Scopes(houseModel.ScopeAgentResources).Where("owner = ? AND status = ? AND is_promoted = ?", lot.UserID, houseModel.ResourceStatusOnShelf, true).Order("CASE WHEN promoted_at IS NULL THEN 1 ELSE 0 END, promoted_at DESC, id DESC").Find(&promoted).Error; err != nil {
				return err
			}
			excess = int64(len(promoted)) - promoCap
			for i := int64(0); i < excess; i++ {
				resource := promoted[i]
				if err := tx.Model(&houseModel.Resource{}).Where("id = ?", resource.ID).Updates(map[string]interface{}{"is_promoted": false, "updated_last_at": now}).Error; err != nil {
					return err
				}
				if err := (&auditService.RecorderService{}).Record(tx, auditService.Event{EventType: auditModel.EventEntitlementExpired, ObjectType: auditModel.ObjectResource, ObjectID: resource.ID, OperatorType: auditModel.OperatorSystem, Source: auditModel.SourceTimer, BeforeState: "promoted", AfterState: "not_promoted", Reason: "promotion_entitlement_expired", ReasonText: "有效推广额度不足，按最近推广时间取消"}); err != nil {
					return err
				}
				changed = append(changed, resource.ID)
			}
		}
		for _, resourceID := range changed {
			if err := (&houseService.IndexSyncService{}).EnqueueTx(tx, resourceID); err != nil {
				return err
			}
		}
		return tx.Model(&membershipModel.MembershipUserBenefit{}).Where("id = ? AND expiry_claim_token = ?", lot.ID, lot.ExpiryClaimToken).Update("expiry_reconciled", true).Error
	})
	if err != nil {
		return nil, err
	}
	return changed, nil
}
