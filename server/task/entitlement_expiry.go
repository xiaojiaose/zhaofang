package task

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// EntitlementExpiry 权益批次到期处理（规格「权益批次到期与关联房源下架」）。
//
// 这个任务是 task 包里唯一需要跨两个服务包协作的：批次状态归 membership，
// 房源下架归 house。放在 task 层编排而不是让一个 service 调另一个，
// 是为了避免 service/house 和 service/membership 互相 import——
// 房源下架要释放槽位（house → membership），批次到期要下架房源
// （membership → house），任一方直接调用对方都会成环。
//
// 处理顺序对每个批次都是：先尝试迁移到其他有效批次，迁不动才下架。
// 反过来（先下架再试迁移）会让用户的房源无谓地掉一次线。
//
// expireBatchSize 单轮处理的批次上限。分批是规格明确要求的：
// 一批一个事务、设置上限、失败回滚下轮重试。
const expireBatchSize = 100

func EntitlementExpiry(db *gorm.DB) error {
	entitlement := membershipService.EntitlementService{}
	resource := houseService.ResourceService{}

	// 第一步：把到期的会员实例翻成 expired。
	//
	// 必须排在批次处理之前：续费顺延要读"当前生效会员"的到期日，
	// 而一条没翻转的过期会员会被当成生效的，让新会员从过去的日期顺延。
	// 翻转失败不中断整轮——批次到期该照常处理，
	// 会员状态下一轮重试（判断带状态条件，重复执行是幂等的）。
	if flipped, err := entitlement.ExpireMemberships(expireBatchSize); err != nil {
		global.GVA_LOG.Error("会员到期状态翻转失败", zap.Error(err))
	} else if flipped > 0 {
		global.GVA_LOG.Info("会员到期状态已翻转", zap.Int("memberships", flipped))
	}

	// 第二步：把到期批次标记为 expired。只改批次状态，不碰房源。
	// 带状态条件的更新保证多实例部署时同一批次只被处理一次。
	expired, err := entitlement.ExpireLots(expireBatchSize)
	if err != nil {
		global.GVA_LOG.Error("权益批次到期标记失败", zap.Error(err))
		return err
	}
	if len(expired) == 0 {
		return nil
	}

	offShelfCount := 0
	migratedCount := 0
	promotionCount := 0

	for _, lot := range expired {
		// disable_consume 的批次（直租查看包、邀约资格）不关联房源，
		// 标记成 expired 就处理完了——它只影响后续能不能消费。
		if lot.ExpireAction == membershipModel.ExpireActionDisableConsume {
			continue
		}

		allocations, err := entitlement.AllocatedResources(lot.ID)
		if err != nil {
			// 单个批次失败不中断整轮：其他批次照常处理，
			// 这个批次下一轮重试（它已经是 expired，但 allocation 还在）。
			global.GVA_LOG.Error("查询权益批次占用房源失败",
				zap.Uint("lotID", lot.ID), zap.Error(err))
			continue
		}

		for _, allocation := range allocations {
			// 先试迁移到该用户的其他有效批次（按会员额度优先的顺序）。
			// 用户可能同时买了两个录房包，一个过期不该让房源下架。
			migrated, err := entitlement.MigrateAllocation(allocation.ID)
			if err != nil {
				global.GVA_LOG.Error("权益分配迁移失败",
					zap.Uint("allocationID", allocation.ID), zap.Error(err))
				continue
			}
			if migrated {
				migratedCount++
				continue
			}

			switch lot.ExpireAction {
			case membershipModel.ExpireActionOffShelf:
				changed, err := resource.OffShelfByEntitlementExpiry(
					allocation.ResourceID, "")
				if err != nil {
					global.GVA_LOG.Error("权益到期下架房源失败",
						zap.Uint("resourceID", allocation.ResourceID), zap.Error(err))
					continue
				}
				if changed {
					offShelfCount++
				}
			case membershipModel.ExpireActionReleasePromotion:
				changed, err := resource.CancelPromotionByEntitlementExpiry(
					allocation.ResourceID)
				if err != nil {
					global.GVA_LOG.Error("权益到期取消推广失败",
						zap.Uint("resourceID", allocation.ResourceID), zap.Error(err))
					continue
				}
				if changed {
					promotionCount++
				}
			}

			// 释放槽位。放在房源处理之后：先释放的话，
			// 房源处理失败时槽位已经还回去了，而房源还在架，
			// 用户会凭空多出一个可用额度。
			if err := entitlement.ReleaseSlot(nil, allocation.UserID,
				allocation.EntitlementType, allocation.ResourceID,
				membershipModel.ReleaseReasonEntitlementExpired); err != nil {
				global.GVA_LOG.Error("权益到期释放槽位失败",
					zap.Uint("allocationID", allocation.ID), zap.Error(err))
			}
		}
	}

	global.GVA_LOG.Info("权益批次到期处理完成",
		zap.Int("expiredLots", len(expired)),
		zap.Int("migrated", migratedCount),
		zap.Int("offShelf", offShelfCount),
		zap.Int("cancelPromotion", promotionCount))
	return nil
}
