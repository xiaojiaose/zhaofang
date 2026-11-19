package initialize

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MigrateMembershipQuota 把 sys_users 上的旧额度迁成权益批次。
//
// 为什么必须有这一步：额度判断从「读 sys_users.publish_quota_total」
// 改成「读权益批次」之后，没有批次的用户额度就是 0。
// 不迁移的话，发版那一刻所有存量经纪人都会立刻失去录入和查看权限。
//
// 必须在额度判断切轨的同一次发版里执行，而且要排在服务开始接请求之前——
// 所以挂在 gorm.go 的启动流程里，和 MigrateResourceFields 同一个位置。
//
// 幂等：每一步都带条件，只处理还没迁过的数据。重启多次结果一致。
// 存量迁移完成后可以删除本文件，删除前确认线上已执行过一次。
func MigrateMembershipQuota() {
	db := global.GVA_DB
	if db == nil {
		return
	}

	migrateLegacyLots(db)
}

// legacyLotBatchSize 单批处理的用户数。
// 分批是为了避免一次把全部用户读进内存——这个表会随业务长大。
const legacyLotBatchSize = 500

// migrateLegacyLots 为每个有旧额度的用户建一个 legacy 批次。
func migrateLegacyLots(db *gorm.DB) {
	var lastID uint
	createdPublish, createdContact := 0, 0

	for {
		var users []system.SysUser
		err := db.Select("id, publish_quota_total, contact_view_quota_total").
			Where("id > ?", lastID).
			Where("publish_quota_total > 0 OR contact_view_quota_total > 0").
			Order("id asc").
			Limit(legacyLotBatchSize).
			Find(&users).Error
		if err != nil {
			global.GVA_LOG.Error("读取存量额度用户失败", zap.Error(err))
			return
		}
		if len(users) == 0 {
			break
		}

		for _, user := range users {
			lastID = user.ID

			// 录入额度：publish_quota_total 是「同时在架上限」，
			// 从来不递减，所以直接映射成批次总量。
			if user.PublishQuotaTotal > 0 {
				ok, err := ensureLegacyLot(db, user.ID,
					membership.EntitlementPublishSlot, user.PublishQuotaTotal)
				if err != nil {
					global.GVA_LOG.Error("迁移录入额度失败",
						zap.Uint("userID", user.ID), zap.Error(err))
				} else if ok {
					createdPublish++
				}
			}

			// 查看次数：contact_view_quota_total 是「剩余次数」，
			// 每次查看都会减 1，所以它不是历史总量。
			//
			// 迁成 TotalAmount = 剩余、UsedAmount = 0：
			// 真正要保住的是剩余量，历史总量已经无从得知了
			//（旧表只存了剩余，没存总量）。
			// 代价是迁移后的批次明细里"已用"显示为 0，
			// 和 house_contact_quota_logs 里的历史流水对不上——
			// 这是旧数据结构的信息缺失，不是算错。
			if user.ContactViewQuotaTotal > 0 {
				ok, err := ensureLegacyLot(db, user.ID,
					membership.EntitlementLandlordContact, user.ContactViewQuotaTotal)
				if err != nil {
					global.GVA_LOG.Error("迁移查看次数失败",
						zap.Uint("userID", user.ID), zap.Error(err))
				} else if ok {
					createdContact++
				}
			}
		}

		if len(users) < legacyLotBatchSize {
			break
		}
	}

	if createdPublish > 0 || createdContact > 0 {
		global.GVA_LOG.Info("存量额度已迁成权益批次",
			zap.Int("publishLots", createdPublish),
			zap.Int("contactLots", createdContact))
	}
}

// ensureLegacyLot 建一个 legacy 批次，已存在则跳过。
// 返回是否真的创建了。
func ensureLegacyLot(db *gorm.DB, userID uint, entitlementType string, amount int) (bool, error) {
	created := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&user, userID).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&membership.MembershipUserBenefit{}).Where("user_id = ? AND entitlement_type = ? AND source_kind = ?", userID, entitlementType, membership.SourceKindLegacy).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		lot := membership.MembershipUserBenefit{
			UserID:          userID,
			EntitlementType: entitlementType,
			SourceKind:      membership.SourceKindLegacy,
			TotalAmount:     amount,
			StartsAt:        time.Now(),
			// ExpiresAt 留空：旧额度没有有效期概念，迁过来也不该凭空多一个。
			// 消费顺序上它排在最后（会员、独立包都会过期，先用掉它们）。
			Status:            membership.LotStatusActive,
			SourceProductCode: "legacy_migration",
		}
		if err := tx.Create(&lot).Error; err != nil {
			return err
		}
		created = true
		return nil
	})
	return created, err
}
