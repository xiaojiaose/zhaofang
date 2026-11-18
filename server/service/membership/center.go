package membership

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"gorm.io/gorm"
)

// 会员中心读接口（原型 13，规格「权益接口返回」）。
//
// 规格要求一次返回：当前会员实例及到期时间、每个权益的总量/已用/剩余、
// 每个权益的来源商品和到期时间、即将到期提醒、套餐权益对比、独立购买包。
//
// 全部放在一个接口里是故意的：原型 13 是一屏，拆成多个接口会让前端
// 为了渲染一屏发四五个请求，而且几个数字之间会出现时间差
//（比如会员已到期但额度还显示旧值）。

// CenterView 会员中心的完整视图。
type CenterView struct {
	// Membership 当前生效的会员。没有生效会员时为 nil，
	// 前端据此展示"注册会员"（免费等级）。
	Membership *MembershipView `json:"membership"`
	// Entitlements 各权益的汇总，key 是权益类型。
	Entitlements map[string]*EntitlementSummary `json:"entitlements"`
	// Lots 批次明细。用户要能看出哪些额度快到期了。
	Lots []LotView `json:"lots"`
	// Plans 套餐权益对比（原型 13 的套餐表格）。
	Plans []membership.MembershipPlan `json:"plans"`
	// Packages 可独立购买的包。
	Packages []membership.EntitlementPackage `json:"packages"`
	// ExpiringSoon 即将到期的批次，7 天内。
	ExpiringSoon []LotView `json:"expiringSoon"`
}

// MembershipView 会员实例的对外视图。
//
// 不直接返回 membership.UserMembership：那个结构体带 PlanSnapshot，
// 是一整段 JSON 字符串，前端拿到只会困惑——它要的是解析好的字段。
type MembershipView struct {
	PlanCode  string     `json:"planCode"`
	PlanName  string     `json:"planName"`
	StartsAt  time.Time  `json:"startsAt"`
	ExpiresAt *time.Time `json:"expiresAt"`
	Status    string     `json:"status"`
	// DaysRemaining 剩余天数。前端不自己算：客户端时间可能不准，
	// 算出负数或者差一天会让用户以为会员被提前收回了。
	DaysRemaining int `json:"daysRemaining"`
}

// LotView 批次的对外视图。
type LotView struct {
	ID              uint       `json:"id"`
	EntitlementType string     `json:"entitlementType"`
	SourceKind      string     `json:"sourceKind"`
	ProductName     string     `json:"productName"`
	Total           int        `json:"total"`
	Used            int        `json:"used"`
	Allocated       int        `json:"allocated"`
	Remaining       int        `json:"remaining"`
	ExpiresAt       *time.Time `json:"expiresAt"`
}

// expiringSoonWindow 「即将到期」的判定窗口。
//
// 7 天：短于这个用户来不及续费，长于这个提醒会一直挂着变成噪音。
const expiringSoonWindow = 7 * 24 * time.Hour

// GetCenterView 会员中心视图。
func (service *EntitlementService) GetCenterView(userID uint) (*CenterView, error) {
	if userID == 0 {
		return nil, errors.New("请先登录")
	}
	now := time.Now()

	view := &CenterView{
		Entitlements: map[string]*EntitlementSummary{},
		Lots:         []LotView{},
		ExpiringSoon: []LotView{},
	}

	// 当前会员。
	var instance membership.UserMembership
	err := global.GVA_DB.
		Where("user_id = ? AND status = ?", userID, membership.MembershipActive).
		Order("id desc").First(&instance).Error
	if err == nil {
		// 状态是 active 但时间已过：到期任务还没跑到。
		// 这里按时间判断，不按状态——让用户看到真实状态，
		// 而不是等定时任务跑完才变。
		if instance.IsActive(now) {
			planName := instance.PlanCode
			var plan membership.MembershipPlan
			if e := global.GVA_DB.Where("id = ?", instance.PlanID).First(&plan).Error; e == nil {
				planName = plan.Name
			}
			days := 0
			if instance.ExpiresAt != nil {
				days = int(instance.ExpiresAt.Sub(now).Hours() / 24)
				if days < 0 {
					days = 0
				}
			}
			view.Membership = &MembershipView{
				PlanCode:      instance.PlanCode,
				PlanName:      planName,
				StartsAt:      instance.StartsAt,
				ExpiresAt:     instance.ExpiresAt,
				Status:        instance.Status,
				DaysRemaining: days,
			}
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// 权益汇总。
	summary, err := service.Summary(userID)
	if err != nil {
		return nil, err
	}
	view.Entitlements = summary

	// 批次明细。
	var lots []membership.EntitlementLot
	err = global.GVA_DB.
		Where("user_id = ? AND status = ?", userID, membership.LotStatusActive).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Order(lotOrder).
		Find(&lots).Error
	if err != nil {
		return nil, err
	}
	soonCutoff := now.Add(expiringSoonWindow)
	for _, lot := range lots {
		item := LotView{
			ID:              lot.ID,
			EntitlementType: lot.EntitlementType,
			SourceKind:      lot.SourceKind,
			ProductName:     lot.SourceProductCode,
			Total:           lot.TotalAmount,
			Used:            lot.UsedAmount,
			Allocated:       lot.AllocatedAmount,
			Remaining:       lot.Remaining(),
			ExpiresAt:       lot.ExpiresAt,
		}
		view.Lots = append(view.Lots, item)
		if lot.ExpiresAt != nil && lot.ExpiresAt.Before(soonCutoff) && lot.Remaining() > 0 {
			view.ExpiringSoon = append(view.ExpiringSoon, item)
		}
	}

	// 套餐对比和可买的包。只返回在售的。
	product := ProductService{}
	plans, err := product.ListPlans(true)
	if err != nil {
		return nil, err
	}
	view.Plans = plans
	packages, err := product.ListPackages(true)
	if err != nil {
		return nil, err
	}
	view.Packages = packages

	return view, nil
}

// ExpireLots 把到期批次置为 expired，返回受影响的批次。
//
// 只改批次状态，不碰房源。房源的下架/取消推广由调用方按
// ExpireAction 处理——规格明确要求「这个任务不能只执行一条批量 SQL」，
// 每套房源都要产生下架记录、推广释放、虚拟号解绑和审计事件。
//
// 分两步（先标记批次、再逐个处理房源）而不是一个大事务：
// 一个事务里处理几百套房源会把锁持有时间拉到几十秒，
// 期间所有相关的上下架都会被阻塞。
//
// limit 限制单次处理量，由定时任务按批调用。
func (service *EntitlementService) ExpireLots(limit int) ([]membership.EntitlementLot, error) {
	if limit <= 0 {
		limit = 100
	}
	now := time.Now()

	var candidates []membership.EntitlementLot
	err := global.GVA_DB.
		Where("status = ?", membership.LotStatusActive).
		Where("expires_at IS NOT NULL AND expires_at <= ?", now).
		Order("expires_at asc, id asc").
		Limit(limit).
		Find(&candidates).Error
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	expired := make([]membership.EntitlementLot, 0, len(candidates))
	for _, lot := range candidates {
		// 带状态条件：多实例部署时只有一个实例的更新会生效，
		// 另一个拿到 RowsAffected == 0 就跳过，不会重复处理。
		res := global.GVA_DB.Model(&membership.EntitlementLot{}).
			Where("id = ? AND status = ?", lot.ID, membership.LotStatusActive).
			Update("status", membership.LotStatusExpired)
		if res.Error != nil {
			return expired, res.Error
		}
		if res.RowsAffected == 0 {
			continue
		}
		expired = append(expired, lot)
	}
	return expired, nil
}

// AllocatedResources 取某个批次当前占用的房源 ID。
//
// 批次到期后要处理这些房源（下架或取消推广）。
func (service *EntitlementService) AllocatedResources(lotID uint) ([]membership.EntitlementAllocation, error) {
	var allocations []membership.EntitlementAllocation
	err := global.GVA_DB.
		Where("entitlement_lot_id = ? AND allocation_status = ?",
			lotID, membership.AllocationAllocated).
		Find(&allocations).Error
	return allocations, err
}

// MigrateAllocation 把一条分配迁移到该用户的其他可用批次。
//
// 规格要求：批次到期时如果仍有房源占用其槽位，先尝试迁移到其他有效批次
// （按会员额度优先的顺序找），迁移不成功的房源才跟着下架。
//
// 返回 false 表示没有可用批次可迁，调用方据此决定下架。
func (service *EntitlementService) MigrateAllocation(allocationID uint) (bool, error) {
	migrated := false
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var allocation membership.EntitlementAllocation
		if err := tx.Where("id = ? AND allocation_status = ?",
			allocationID, membership.AllocationAllocated).
			First(&allocation).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				// 已经被释放了，不用迁。
				return nil
			}
			return err
		}

		target, err := service.lockUsableLot(tx, allocation.UserID, allocation.EntitlementType,
			func(lotID uint) (bool, error) {
				res := tx.Model(&membership.EntitlementLot{}).
					Where("id = ? AND total_amount - used_amount - allocated_amount >= ?",
						lotID, allocation.Amount).
					UpdateColumn("allocated_amount", gorm.Expr("allocated_amount + ?", allocation.Amount))
				if res.Error != nil {
					return false, res.Error
				}
				return res.RowsAffected > 0, nil
			})
		if errors.Is(err, ErrInsufficient) {
			// 没有可迁的批次。不是错误——调用方会据此下架房源。
			return nil
		}
		if err != nil {
			return err
		}

		// 原批次归还额度。
		if err := tx.Model(&membership.EntitlementLot{}).
			Where("id = ? AND allocated_amount >= ?", allocation.EntitlementLotID, allocation.Amount).
			UpdateColumn("allocated_amount", gorm.Expr("allocated_amount - ?", allocation.Amount)).
			Error; err != nil {
			return err
		}

		// 分配指向新批次。保留同一条分配记录而不是新建一条：
		// 新建的话"一个房源只有一条生效分配"这个约束会被破坏。
		if err := tx.Model(&membership.EntitlementAllocation{}).
			Where("id = ?", allocation.ID).
			Update("entitlement_lot_id", target.ID).Error; err != nil {
			return err
		}
		migrated = true
		return nil
	})
	return migrated, err
}

// ExpireMemberships 把已过期的会员实例从 active 翻成 expired。
//
// 为什么必须有这一步：批次有自己的到期任务（ExpireLots），
// 但 user_memberships.status 没有任何地方会去改它。
// 不翻的后果是 grantMembership 里那段续期判断会读到一条
// 「status=active 但 expires_at 已经是上个月」的记录，
// 于是把新会员从那个过去的日期往后顺延——
// 用户今天付钱买 30 天，拿到的会员可能昨天就已经到期了。
//
// 只改状态，不动批次：会员带的批次有自己的 expires_at，
// 由 ExpireLots 按同一套逻辑处理。在这里顺手把批次也置为 expired
// 会让「批次为什么过期」出现两个责任方，
// 而两边对到期时刻的判断只要差一点，排查就会非常困难。
//
// 返回翻转的条数。
func (service *EntitlementService) ExpireMemberships(limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	now := time.Now()

	var candidates []membership.UserMembership
	err := global.GVA_DB.
		Where("status = ?", membership.MembershipActive).
		Where("expires_at IS NOT NULL AND expires_at <= ?", now).
		Order("expires_at asc, id asc").
		Limit(limit).
		Find(&candidates).Error
	if err != nil {
		return 0, err
	}

	count := 0
	for _, instance := range candidates {
		// 带状态条件，和 ExpireLots 同样的理由：
		// 多实例部署时只有一个实例的更新生效。
		res := global.GVA_DB.Model(&membership.UserMembership{}).
			Where("id = ? AND status = ?", instance.ID, membership.MembershipActive).
			Update("status", membership.MembershipExpired)
		if res.Error != nil {
			return count, res.Error
		}
		if res.RowsAffected > 0 {
			count++
		}
	}
	return count, nil
}
