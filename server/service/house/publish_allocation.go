package house

import (
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"go.uber.org/zap"
)

// 录入槽位占用记录的维护。
//
// 这些记录不参与额度判断——判断走"在架房源数 vs 总上限"
//（见 ensurePublishQuota 和 EntitlementService.TotalCapacity 的注释）。
// 它们唯一的用途是归属：权益批次到期时，任务要知道哪些房源占着这个批次，
// 才能把它们下架。没有记录的话批次过期了房源还在架，
// 用户的在架数量会长期超过他的额度上限。
//
// 所以这里全部是 best-effort：失败只记日志，不让上下架失败。
// 占用记录错了最多影响到期归属，而上下架失败是用户立刻能感知的故障——
// 两者的严重程度不对等，不该让后者为前者让路。

// SyncPublishAllocation 按房源当前状态对齐占用记录。
//
// 在架 → 确保有一条占用；不在架 → 释放占用。
// 幂等：重复调用结果一致，所以可以在任何状态变更后无脑调一次。
func (service *ResourceService) SyncPublishAllocation(resourceID uint, releaseReason string) {
	if resourceID == 0 {
		return
	}
	var resource house.Resource
	if err := global.GVA_DB.Where("id = ?", resourceID).First(&resource).Error; err != nil {
		global.GVA_LOG.Error("对齐录入槽位占用时读房源失败",
			zap.Uint("resourceID", resourceID), zap.Error(err))
		return
	}

	// 房东直租房源不占经纪人任何额度（原型 04e 第 9 条）。
	// owner 为 0 的房源同理——没有归属人就没有额度可占。
	if house.IsLandlordSource(resource.SourceType) || resource.Owner == 0 {
		return
	}

	if resource.Status == house.ResourceStatusOnShelf {
		service.allocatePublishSlot(resource)
		return
	}
	service.releasePublishSlot(resource.ID, resource.Owner, releaseReason)
}

// SyncPublishAllocations 批量版本。
func (service *ResourceService) SyncPublishAllocations(ids []uint, releaseReason string) {
	for _, id := range ids {
		service.SyncPublishAllocation(id, releaseReason)
	}
}

func (service *ResourceService) allocatePublishSlot(resource house.Resource) {
	entitlement := membershipService.EntitlementService{}

	// 已经有生效占用就什么都不做。
	//
	// 必须先查这一步，不能直接靠幂等键：重新上架时上一轮的占用记录
	// 已经是 released 状态，用同一个幂等键会命中那条历史记录然后直接返回，
	// 于是房源重新上架了却没有占用记录。
	existing, err := entitlement.ResourceAllocation(resource.ID, membership.EntitlementPublishSlot)
	if err != nil {
		global.GVA_LOG.Error("查询录入槽位占用失败",
			zap.Uint("resourceID", resource.ID), zap.Error(err))
		return
	}
	if existing != nil {
		return
	}

	// 幂等键带上这套房源历史占用的条数：
	// 同一次调用重试时条数不变，键也不变，所以重试是幂等的；
	// 下一轮重新上架时条数变了，能正常建新记录。
	// 不用时间戳或随机值——那样重试会插出两条占用，额度被多占一份。
	var history int64
	err = global.GVA_DB.Model(&membership.EntitlementAllocation{}).
		Where("resource_id = ? AND entitlement_type = ?",
			resource.ID, membership.EntitlementPublishSlot).
		Count(&history).Error
	if err != nil {
		global.GVA_LOG.Error("统计录入槽位历史占用失败",
			zap.Uint("resourceID", resource.ID), zap.Error(err))
		return
	}

	_, err = entitlement.AllocateSlot(membershipService.AllocateSlotRequest{
		UserID:          resource.Owner,
		EntitlementType: membership.EntitlementPublishSlot,
		ResourceID:      resource.ID,
		IdempotencyKey:  fmt.Sprintf("publish:%d:%d", resource.ID, history),
	})
	if err != nil {
		// 额度不足也走到这里。不拦住上架是刻意的：
		// 额度判断已经在 ensurePublishQuota 做过了，这里再拦一次会出现
		// "判断说够、占槽说不够"的矛盾——那种情况下用户完全无从理解。
		//
		// 真正会落到这里的是存量超限用户（旧逻辑不预占，他的在架数
		// 本来就超过上限）。他们的房源没有占用记录，批次到期时不会被下架，
		// 但也不会多占额度。
		global.GVA_LOG.Warn("录入槽位占用失败，不影响上架",
			zap.Uint("resourceID", resource.ID),
			zap.Uint("userID", resource.Owner),
			zap.Error(err))
	}
}

func (service *ResourceService) releasePublishSlot(resourceID, userID uint, reason string) {
	if reason == "" {
		reason = membership.ReleaseReasonOffShelf
	}
	entitlement := membershipService.EntitlementService{}
	if err := entitlement.ReleaseSlot(nil, userID,
		membership.EntitlementPublishSlot, resourceID, reason); err != nil {
		global.GVA_LOG.Error("释放录入槽位失败",
			zap.Uint("resourceID", resourceID), zap.Error(err))
	}
}

// ReleasePublishAllocation 显式释放占用，用于房源已经查不到的场景（删除）。
//
// 删除之后 SyncPublishAllocation 读不到房源行，没法判断该不该释放，
// 所以删除路径要在删之前或删之后直接调这个。
func (service *ResourceService) ReleasePublishAllocation(resourceID, userID uint, reason string) {
	if resourceID == 0 {
		return
	}
	service.releasePublishSlot(resourceID, userID, reason)
}
