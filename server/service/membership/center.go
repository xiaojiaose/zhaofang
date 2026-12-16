package membership

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/google/uuid"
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
	Plans []membership.MembershipLevelPackage `json:"plans"`
	// Packages 可独立购买的包。
	Packages []membership.MembershipBenefitPackage `json:"packages"`
	// ExpiringSoon 即将到期的批次，7 天内。
	ExpiringSoon []LotView `json:"expiringSoon"`
}

// MembershipView 会员实例的对外视图。
//
// 不直接返回 membership.MembershipUserLevelPackage：那个结构体带 PlanSnapshot，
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
	var instance membership.MembershipUserLevelPackage
	err := global.GVA_DB.
		Where("user_id = ? AND status IN ? AND starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)", userID, []string{membership.MembershipActive, membership.MembershipPending}, now, now).
		Order("id desc").First(&instance).Error
	if err == nil {
		// 状态是 active 但时间已过：到期任务还没跑到。
		// 这里按时间判断，不按状态——让用户看到真实状态，
		// 而不是等定时任务跑完才变。
		if instance.IsActive(now) {
			planName := instance.PlanCode
			var plan membership.MembershipLevelPackage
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
	var lots []membership.MembershipUserBenefit
	err = global.GVA_DB.
		Where("user_id = ? AND status = ?", userID, membership.LotStatusActive).
		Where("starts_at <= ?", now).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Order(lotOrder).
		Find(&lots).Error
	if err != nil {
		return nil, err
	}
	if err := projectSlotUsage(global.GVA_DB, userID, lots); err != nil {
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

// ClaimExpiredLots also reclaims expired lots with unfinished reconciliation.
// A lease lets another worker resume if the process stops mid-batch.
func (service *EntitlementService) ClaimExpiredLots(limit int) ([]membership.MembershipUserBenefit, error) {
	return service.ClaimExpiredLotsWithDB(global.GVA_DB, limit)
}

func (service *EntitlementService) ClaimExpiredLotsWithDB(db *gorm.DB, limit int) ([]membership.MembershipUserBenefit, error) {
	if db == nil {
		return nil, errors.New("数据库未初始化")
	}
	if limit <= 0 {
		limit = 100
	}
	now := time.Now()
	var candidates []membership.MembershipUserBenefit
	err := db.Where("expires_at IS NOT NULL AND expires_at <= ?", now).
		Where("expiry_claim_until IS NULL OR expiry_claim_until <= ?", now).
		Where("status = ? OR (status = ? AND expiry_reconciled = ?)",
			membership.LotStatusActive, membership.LotStatusExpired, false).
		Order("expires_at ASC, id ASC").Limit(limit).Find(&candidates).Error
	if err != nil {
		return nil, err
	}
	claimed := make([]membership.MembershipUserBenefit, 0, len(candidates))
	for _, lot := range candidates {
		token, until := uuid.NewString(), now.Add(30*time.Minute)
		result := db.Model(&membership.MembershipUserBenefit{}).
			Where("id = ? AND status IN ? AND (expiry_claim_until IS NULL OR expiry_claim_until <= ?)", lot.ID, []string{membership.LotStatusActive, membership.LotStatusExpired}, now).
			Updates(map[string]interface{}{"status": membership.LotStatusExpired, "expiry_claim_token": token, "expiry_claim_until": until})
		if result.Error != nil {
			return claimed, result.Error
		}
		if result.RowsAffected == 1 {
			lot.Status, lot.ExpiryClaimToken, lot.ExpiryClaimUntil = membership.LotStatusExpired, token, &until
			claimed = append(claimed, lot)
		}
	}
	return claimed, nil
}

func (service *EntitlementService) ReleaseExpiryClaim(lotID uint, token string) error {
	return service.ReleaseExpiryClaimWithDB(global.GVA_DB, lotID, token)
}

func (service *EntitlementService) ReleaseExpiryClaimWithDB(db *gorm.DB, lotID uint, token string) error {
	if db == nil {
		return errors.New("数据库未初始化")
	}
	return db.Model(&membership.MembershipUserBenefit{}).
		Where("id = ? AND expiry_claim_token = ?", lotID, token).
		Updates(map[string]interface{}{"expiry_claim_token": "", "expiry_claim_until": nil}).Error
}

// ExpireMemberships 把已过期的会员实例从 active 翻成 expired。
//
// 为什么必须有这一步：批次有自己的到期任务（ExpireLots），
// 但 membership_user_level_packages.status 没有任何地方会去改它。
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
	return service.ExpireMembershipsWithDB(global.GVA_DB, limit)
}

func (service *EntitlementService) ExpireMembershipsWithDB(db *gorm.DB, limit int) (int, error) {
	if db == nil {
		return 0, errors.New("数据库未初始化")
	}
	if limit <= 0 {
		limit = 100
	}
	now := time.Now()

	var candidates []membership.MembershipUserLevelPackage
	err := db.
		Where("status IN ?", []string{membership.MembershipActive, membership.MembershipPending}).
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
		res := db.Model(&membership.MembershipUserLevelPackage{}).
			Where("id = ? AND status IN ?", instance.ID, []string{membership.MembershipActive, membership.MembershipPending}).
			Update("status", membership.MembershipExpired)
		if res.Error != nil {
			return count, res.Error
		}
		if res.RowsAffected > 0 {
			count++
		}
	}
	// Pending renewals become active at their start time. Reads also check the
	// timestamps, so a delayed job does not interrupt a paid membership.
	res := db.Model(&membership.MembershipUserLevelPackage{}).
		Where("status = ? AND starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)", membership.MembershipPending, now, now).
		Update("status", membership.MembershipActive)
	if res.Error != nil {
		return count, res.Error
	}
	return count, nil
}
