package initialize

import (
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"go.uber.org/zap"
	"gorm.io/gorm"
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
	backfillPublishAllocations(db)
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
	var count int64
	err := db.Model(&membership.EntitlementLot{}).
		Where("user_id = ? AND entitlement_type = ? AND source_kind = ?",
			userID, entitlementType, membership.SourceKindLegacy).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	if count > 0 {
		// 已经迁过了。不更新金额——用户可能已经消费过这个批次，
		// 覆盖 total_amount 会把消费记录抹掉。
		return false, nil
	}

	lot := membership.EntitlementLot{
		UserID:          userID,
		EntitlementType: entitlementType,
		SourceKind:      membership.SourceKindLegacy,
		TotalAmount:     amount,
		StartsAt:        time.Now(),
		// ExpiresAt 留空：旧额度没有有效期概念，迁过来也不该凭空多一个。
		// 消费顺序上它排在最后（会员、独立包都会过期，先用掉它们）。
		Status: membership.LotStatusActive,
		// 永不过期的批次走不到到期任务，动作填 disable_consume 兜底。
		ExpireAction:      membership.ExpireActionDisableConsume,
		SourceProductCode: "legacy_migration",
	}
	if err := db.Create(&lot).Error; err != nil {
		return false, err
	}
	return true, nil
}

// backfillPublishAllocations 为当前在架的经纪人房源补一条槽位占用记录。
//
// 为什么必须补：批次的 allocated_amount 表示"当前占用中"。
// 只建批次不补占用记录的话，一个有 20 额度、已经上架 20 套房的用户
// 会显示 20 个空槽位——他能再上架 20 套，额度直接翻倍。
//
// 只处理经纪人房源：房东直租房源不占经纪人任何额度（原型 04e 第 9 条）。
func backfillPublishAllocations(db *gorm.DB) {
	var lastID uint
	created := 0

	for {
		var resources []house.Resource
		err := db.Select("id, owner").
			Scopes(house.ScopeAgentResources).
			Where("id > ?", lastID).
			Where("status = ?", house.ResourceStatusOnShelf).
			Where("owner > 0").
			Order("id asc").
			Limit(legacyLotBatchSize).
			Find(&resources).Error
		if err != nil {
			global.GVA_LOG.Error("读取在架房源失败", zap.Error(err))
			return
		}
		if len(resources) == 0 {
			break
		}

		for _, resource := range resources {
			lastID = resource.ID
			ok, err := backfillOneAllocation(db, resource)
			if err != nil {
				global.GVA_LOG.Error("回填房源槽位占用失败",
					zap.Uint("resourceID", resource.ID), zap.Error(err))
				continue
			}
			if ok {
				created++
			}
		}

		if len(resources) < legacyLotBatchSize {
			break
		}
	}

	if created > 0 {
		global.GVA_LOG.Info("已回填在架房源的槽位占用", zap.Int("allocations", created))
	}
}

// backfillOneAllocation 给一套在架房源补占用记录。
func backfillOneAllocation(db *gorm.DB, resource house.Resource) (bool, error) {
	// 幂等键固定可推导：重跑时唯一索引会挡住重复插入。
	// 不用随机值——随机值每次重启都生成一条新记录。
	key := fmt.Sprintf("legacy_backfill:publish:%d", resource.ID)

	return backfillAllocationTx(db, resource, key)
}

func backfillAllocationTx(db *gorm.DB, resource house.Resource, key string) (bool, error) {
	var created bool
	err := db.Transaction(func(tx *gorm.DB) error {
		var exists int64
		if err := tx.Model(&membership.EntitlementAllocation{}).
			Where("idempotency_key = ?", key).
			Count(&exists).Error; err != nil {
			return err
		}
		if exists > 0 {
			return nil
		}

		// 这套房源可能已经有占用记录了（正常上架流程写的），
		// 按房源查一次，避免重复占用同一套房。
		var active int64
		if err := tx.Model(&membership.EntitlementAllocation{}).
			Where("resource_id = ? AND entitlement_type = ? AND allocation_status = ?",
				resource.ID, membership.EntitlementPublishSlot,
				membership.AllocationAllocated).
			Count(&active).Error; err != nil {
			return err
		}
		if active > 0 {
			return nil
		}

		// 找这个用户的 publish_slot 批次。按消费顺序取第一个有余量的——
		// 和正常上架占槽的顺序一致，这样回填结果和"当初就按新逻辑上架"
		// 产生的结果尽可能接近。
		var lot membership.EntitlementLot
		err := tx.Where("user_id = ? AND entitlement_type = ? AND status = ?",
			resource.Owner, membership.EntitlementPublishSlot,
			membership.LotStatusActive).
			Where("total_amount - used_amount - allocated_amount > 0").
			Order(`CASE source_kind WHEN 'membership' THEN 0 WHEN 'legacy' THEN 2 ELSE 1 END ASC,
				CASE WHEN expires_at IS NULL THEN 1 ELSE 0 END ASC,
				expires_at ASC, created_at ASC, id ASC`).
			First(&lot).Error
		if err != nil {
			// 没有可用批次。可能是这个用户的在架房源数已经超过了他的额度
			// （旧逻辑不预占，用户能一次提交多套待审房源，全通过后超限）。
			//
			// 这种情况不补记录、不报错：额度判断是按在架数量算的，
			// 超限的用户下次上架照样会被拦住。强行补记录反而会把
			// allocated_amount 顶到 total 之上，让批次明细看起来像数据损坏。
			return nil
		}

		now := time.Now()
		allocation := membership.EntitlementAllocation{
			EntitlementLotID: lot.ID,
			UserID:           resource.Owner,
			EntitlementType:  membership.EntitlementPublishSlot,
			ResourceID:       resource.ID,
			Amount:           1,
			AllocationStatus: membership.AllocationAllocated,
			AllocatedAt:      &now,
			IdempotencyKey:   key,
		}
		if err := tx.Create(&allocation).Error; err != nil {
			return err
		}
		if err := tx.Model(&membership.EntitlementLot{}).
			Where("id = ? AND total_amount - used_amount - allocated_amount > 0", lot.ID).
			UpdateColumn("allocated_amount", gorm.Expr("allocated_amount + 1")).
			Error; err != nil {
			return err
		}
		created = true
		return nil
	})
	return created, err
}
