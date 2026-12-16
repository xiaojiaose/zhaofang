package house

import (
	"errors"
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/feature"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	featureService "github.com/flipped-aurora/gin-vue-admin/server/service/feature"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// WritePromotionLedgerTx records a promotion slot occupancy or release.
// Promotion slots are aggregate capacity and are intentionally not assigned
// to a specific benefit batch, so EntitlementLotID remains zero.
func WritePromotionLedgerTx(tx *gorm.DB, userID, resourceID uint, action string, changeAmount int, remark string) error {
	return tx.Create(&membership.MembershipUserBenefitRecord{
		UserID:          userID,
		EntitlementType: membership.EntitlementPromotionSlot,
		Action:          action,
		ChangeAmount:    changeAmount,
		SourceType:      "promotion",
		ResourceID:      resourceID,
		IdempotencyKey:  fmt.Sprintf("promotion:%s:%d:%s", action, resourceID, uuid.NewString()),
		Remark:          remark,
	}).Error
}

// SetPromotion occupies or releases one promotion slot. If replaceID is set,
// releasing the old listing and occupying the new one happen atomically.
func (service *ResourceService) SetPromotion(userID, resourceID uint, enabled bool, replaceID uint) error {
	if userID == 0 || resourceID == 0 {
		return errors.New("参数不完整")
	}
	if enabled {
		if err := (&featureService.SwitchService{}).EnsureEnabled(feature.KeyPromotionEnabled); err != nil {
			return err
		}
	}
	if replaceID == resourceID {
		return errors.New("替换房源不能与目标房源相同")
	}
	changed := []uint{}
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}
		var resource house.Resource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&resource, resourceID).Error; err != nil {
			return err
		}
		if !resource.BelongsToAgent(userID) {
			return errors.New("无权操作该房源")
		}
		if !enabled {
			if !resource.IsPromoted {
				return nil
			}
			if err := tx.Model(&resource).Update("is_promoted", false).Error; err != nil {
				return err
			}
			if err := WritePromotionLedgerTx(tx, userID, resource.ID, "release", 1, "取消推广"); err != nil {
				return err
			}
			changed = append(changed, resource.ID)
			return nil
		}
		if resource.Status != house.ResourceStatusOnShelf || resource.ApprovalStatus != house.ResourceApprovalPassed {
			return errors.New("只有审核通过且已上架的房源可以推广")
		}
		if resource.IsPromoted {
			return nil
		}
		if replaceID != 0 {
			var previous house.Resource
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&previous, replaceID).Error; err != nil {
				return err
			}
			if !previous.BelongsToAgent(userID) || !previous.IsPromoted {
				return errors.New("待替换房源未推广或无权操作")
			}
			if err := tx.Model(&previous).Update("is_promoted", false).Error; err != nil {
				return err
			}
			if err := WritePromotionLedgerTx(tx, userID, previous.ID, "release", 1, "替换房源释放推广位"); err != nil {
				return err
			}
			changed = append(changed, previous.ID)
		}
		now := time.Now()
		var capacity, count int64
		if err := tx.Model(&membership.MembershipUserBenefit{}).Where("user_id = ? AND entitlement_type = ? AND status = ? AND starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)", userID, membership.EntitlementPromotionSlot, membership.LotStatusActive, now, now).Select("COALESCE(SUM(total_amount), 0)").Scan(&capacity).Error; err != nil {
			return err
		}
		if err := tx.Model(&house.Resource{}).Scopes(house.ScopeAgentResources).Where("owner = ? AND status = ? AND is_promoted = ?", userID, house.ResourceStatusOnShelf, true).Count(&count).Error; err != nil {
			return err
		}
		if count >= capacity {
			return errors.New("推广额度不足")
		}

		if err := tx.Model(&resource).Updates(map[string]interface{}{"is_promoted": true, "promoted_at": time.Now()}).Error; err != nil {
			return err
		}
		if err := WritePromotionLedgerTx(tx, userID, resource.ID, "consume", -1, "推广占用推广位"); err != nil {
			return err
		}
		changed = append(changed, resource.ID)
		return nil
	})
	if err != nil {
		return err
	}
	if len(changed) > 0 && global.Gva_ResourceSearch != nil {
		_ = service.SyncIndexByIDs(changed)
	}
	return nil
}
