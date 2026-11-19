package membership

import (
	"errors"
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 权益消费服务（规格 3.4.1「批次消费顺序」「批次分配和消费表」）。
//
// 这个文件里所有扣减都遵守两条规则，违反任何一条都会超卖：
//  1. 候选批次必须在事务内加行锁后再扣减。
//     先在事务外汇总所有批次、再扣减，并发请求会同时看到同一份余额。
//  2. 扣减用带条件的 UPDATE，靠 RowsAffected 判断是否成功。
//     行锁保证了串行，但条件更新是第二道保险——它不依赖隔离级别的细节。

type EntitlementService struct{}

// ErrInsufficient 额度不足。可判定的错误，让上层能映射成
// PUBLISH_QUOTA_INSUFFICIENT / CONTACT_QUOTA_INSUFFICIENT 这类错误码，
// 而不是让前端去匹配中文文本。
var ErrInsufficient = errors.New("权益额度不足")

// maxLotCandidates 一次消费最多尝试几个批次。
//
// 为什么要有上限：按 FEFO 取到的第一个批次可能在加锁后被别人抢光，
// 这时要试下一个。但不能无限试——如果用户有几百个批次且全部耗尽，
// 无限循环会把事务拖死。超过这个数就当额度不足，让用户重试。
const maxLotCandidates = 20

// lotOrder FEFO 消费顺序（规格「批次消费顺序」已确认的四级排序）。
//
// 顺序不能改：
//  1. 会员额度优先（source_kind='membership' 排前）
//  2. 同类型内最早到期优先，避免快过期的额度白白浪费
//  3. 到期时间相同时按创建时间
//  4. 再相同时按 ID，保证排序完全确定——不确定的排序会让
//     并发请求以不同顺序加锁，产生死锁
//
// expires_at 为 NULL 表示永不过期，必须排在最后：
// MySQL 里 NULL 在 ASC 排序中排最前，所以要先按 "is null" 排。
// 这段 CASE 必须和 membership.ConsumePriority 返回的数字完全一致。
// 两边不一致的后果是 SQL 按一个顺序选批次、Go 按另一个顺序判断，
// 排查时会看到「明明该扣会员额度，却扣了独立包」。
// TestLotOrderMatchesConsumePriority 守着这个对应关系。
const lotOrder = `CASE source_kind WHEN 'membership' THEN 0 WHEN 'legacy' THEN 2 ELSE 1 END ASC,
	CASE WHEN expires_at IS NULL THEN 1 ELSE 0 END ASC,
	expires_at ASC, created_at ASC, id ASC`

// ConsumeOnceRequest 消耗一次额度（直租查看次数）。
type ConsumeOnceRequest struct {
	UserID          uint
	EntitlementType string
	ResourceID      uint
	// DedupeKey 业务去重键（R-24 的 24 小时窗口）。
	// 命中已有流水时不重复扣减。
	DedupeKey      string
	IdempotencyKey string
}

// ConsumeOnce 永久消耗一次额度。
//
// 直租查看是消耗型权益，used_amount 永不因房源下架返还。
// 房源下架不返还已使用的查看次数（规格「直租查看包叠加」）。
func (service *EntitlementService) ConsumeOnce(req ConsumeOnceRequest) (*membership.MembershipUserBenefitRecord, error) {
	if req.UserID == 0 {
		return nil, errors.New("请先登录")
	}
	if membership.IsSlotEntitlement(req.EntitlementType) {
		return nil, fmt.Errorf("权益类型 %s 不是消耗型权益", req.EntitlementType)
	}
	if !membership.IsValidEntitlementType(req.EntitlementType) {
		return nil, errors.New("权益类型不合法")
	}
	if req.IdempotencyKey == "" {
		return nil, errors.New("缺少幂等键")
	}

	var result *membership.MembershipUserBenefitRecord
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = service.ConsumeOnceTx(tx, req)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ConsumeOnceTx 在调用方已有的事务里消耗一次额度。
//
// 为什么要暴露这个版本：直租查看扣次本来就在一个事务里做了好几件事
// （锁用户行、查 24 小时去重事件、写查看记录、写授权事件）。
// 如果扣批次自己再开一个事务，就会出现"批次扣了但授权事件没写成"
// 或者反过来的中间态——用户花了次数却看不到电话，或者看到了没扣次。
//
// 参数校验由 ConsumeOnce 负责。直接调这个版本的调用方自己保证
// UserID 和 IdempotencyKey 非空。
func (service *EntitlementService) ConsumeOnceTx(tx *gorm.DB, req ConsumeOnceRequest) (*membership.MembershipUserBenefitRecord, error) {
	// 幂等：请求重放，返回原流水。
	var existing membership.MembershipUserBenefitRecord
	err := tx.Where("idempotency_key = ?", "consume:"+req.IdempotencyKey).First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// 业务去重：24 小时窗口内已经扣过，不再扣。
	//
	// 这和上面的幂等键是两件事：同一个用户第二天再看同一房源，
	// 业务上该扣次（DedupeKey 不同），但同一次请求重放不该扣。
	if req.DedupeKey != "" {
		var dup membership.MembershipUserBenefitRecord
		err := tx.Where("action = ? AND dedupe_key = ?", "consume", req.DedupeKey).
			Order("id desc").First(&dup).Error
		if err == nil {
			return &dup, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	lot, err := service.lockUsableLot(tx, req.UserID, req.EntitlementType, func(lotID uint) (bool, error) {
		res := tx.Model(&membership.MembershipUserBenefit{}).
			Where("id = ? AND total_amount - used_amount > 0", lotID).
			UpdateColumn("used_amount", gorm.Expr("used_amount + 1"))
		if res.Error != nil {
			return false, res.Error
		}
		return res.RowsAffected > 0, nil
	})
	if err != nil {
		return nil, err
	}

	// 重新读一次算余额：不能用加锁时读到的 lot 去算，
	// 那份数据是扣减前的，写进流水会让 balance_after 多 1。
	var fresh membership.MembershipUserBenefit
	if err := tx.Where("id = ?", lot.ID).First(&fresh).Error; err != nil {
		return nil, err
	}

	usage := membership.MembershipUserBenefitRecord{
		EntitlementLotID: lot.ID,
		UserID:           req.UserID,
		EntitlementType:  req.EntitlementType,
		Action:           "consume",
		ChangeAmount:     -1,
		ResourceID:       req.ResourceID,
		DedupeKey:        req.DedupeKey,
		IdempotencyKey:   "consume:" + req.IdempotencyKey,
		BalanceAfter:     fresh.Remaining(),
	}
	if err := tx.Create(&usage).Error; err != nil {
		return nil, err
	}
	return &usage, nil
}

// RemainingTx 在给定事务里算某种权益的剩余量。
//
// 和 Summary 的区别：Summary 走 global.GVA_DB，看不到当前事务里
// 刚扣掉的那一次。扣次之后要把剩余量写进业务流水，必须用这个版本，
// 否则流水里的剩余数会比真实值多 1。
//
// tx 传 nil 时退回全局连接，方便只读场景直接调用。
func (service *EntitlementService) RemainingTx(tx *gorm.DB, userID uint, entitlementType string) (int, error) {
	if userID == 0 {
		return 0, nil
	}
	db := tx
	if db == nil {
		db = global.GVA_DB
	}
	now := time.Now()

	var remaining *int
	err := db.Model(&membership.MembershipUserBenefit{}).
		Where("user_id = ? AND entitlement_type = ? AND status = ?",
			userID, entitlementType, membership.LotStatusActive).
		Where("starts_at <= ?", now).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Select("COALESCE(SUM(total_amount - used_amount), 0)").
		Scan(&remaining).Error
	if err != nil {
		return 0, err
	}
	if remaining == nil {
		return 0, nil
	}
	if *remaining < 0 {
		return 0, nil
	}
	return *remaining, nil
}

// lockUsableLot 按 FEFO 顺序找一个可用批次，加锁后执行扣减。
//
// deduct 返回 (true, nil) 表示扣减成功；返回 (false, nil) 表示这个批次
// 在加锁后已经被别人用光，继续试下一个。
//
// 为什么不是"先查出所有批次再在 Go 里选一个"：那样选中的批次可能在
// 执行 UPDATE 之前被其他请求扣光。这里每次只锁一行、立即扣减，
// 失败就换下一行，整个过程都在事务内。
func (service *EntitlementService) lockUsableLot(
	tx *gorm.DB,
	userID uint,
	entitlementType string,
	deduct func(lotID uint) (bool, error),
) (*membership.MembershipUserBenefit, error) {
	now := time.Now()
	tried := map[uint]bool{}

	for i := 0; i < maxLotCandidates; i++ {
		var lot membership.MembershipUserBenefit
		q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND entitlement_type = ? AND status = ?",
				userID, entitlementType, membership.LotStatusActive).
			Where("total_amount - used_amount > 0").
			Where("starts_at <= ?", now).
			Where("expires_at IS NULL OR expires_at > ?", now)
		if len(tried) > 0 {
			ids := make([]uint, 0, len(tried))
			for id := range tried {
				ids = append(ids, id)
			}
			q = q.Where("id NOT IN ?", ids)
		}

		err := q.Order(lotOrder).First(&lot).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInsufficient
		}
		if err != nil {
			return nil, err
		}

		ok, err := deduct(lot.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			return &lot, nil
		}
		// 这个批次刚被别人用光，记下来避免再选到它，试下一个。
		tried[lot.ID] = true
	}
	return nil, ErrInsufficient
}

// EntitlementSummary 某一种权益的汇总。
type EntitlementSummary struct {
	EntitlementType string `json:"entitlementType"`
	Total           int    `json:"total"`
	Used            int    `json:"used"`
	Allocated       int    `json:"allocated"`
	Remaining       int    `json:"remaining"`
	// 会员额度和独立包额度分开返回（规格明确要求）。
	//
	// 原因是消费顺序是"会员优先"，用户买的独立包可能在会员额度
	// 没用完时闲置到过期。合成一个数字的话，用户看到"还剩 30"
	// 不知道其中 10 是会员的（这个月底清零）、20 是自己买的包。
	MembershipRemaining int `json:"membershipRemaining"`
	PackageRemaining    int `json:"packageRemaining"`
	// NextExpireAt 最近一个批次的到期时间，用于"即将到期提醒"。
	NextExpireAt *time.Time `json:"nextExpireAt"`
}

// Summary 用户所有权益的汇总。
//
// 从批次实时算，不读缓存表。规格允许用 user_entitlement_snapshots 做读模型，
// 但那张表本期没建——先保证算得对，有性能问题再加缓存。
// 反过来（先加缓存再保证对）会让缓存和真值的差异无从排查。
func (service *EntitlementService) Summary(userID uint) (map[string]*EntitlementSummary, error) {
	if userID == 0 {
		return nil, errors.New("请先登录")
	}
	now := time.Now()

	var lots []membership.MembershipUserBenefit
	// 只统计未到期的 active 批次：已到期的批次额度不能用，
	// 算进总量会让用户以为还有额度，点下去才报不足。
	err := global.GVA_DB.
		Where("user_id = ? AND status = ?", userID, membership.LotStatusActive).
		Where("starts_at <= ?", now).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Order(lotOrder).Find(&lots).Error
	if err != nil {
		return nil, err
	}
	if err := projectSlotUsage(global.GVA_DB, userID, lots); err != nil {
		return nil, err
	}

	result := map[string]*EntitlementSummary{}
	for _, lot := range lots {
		entry, ok := result[lot.EntitlementType]
		if !ok {
			entry = &EntitlementSummary{EntitlementType: lot.EntitlementType}
			result[lot.EntitlementType] = entry
		}
		remaining := lot.Remaining()
		entry.Total += lot.TotalAmount
		entry.Used += lot.UsedAmount
		entry.Allocated += lot.AllocatedAmount
		entry.Remaining += remaining
		if lot.SourceKind == membership.SourceKindMembership {
			entry.MembershipRemaining += remaining
		} else {
			entry.PackageRemaining += remaining
		}
		if lot.ExpiresAt != nil {
			if entry.NextExpireAt == nil || lot.ExpiresAt.Before(*entry.NextExpireAt) {
				entry.NextExpireAt = lot.ExpiresAt
			}
		}
	}
	return result, nil
}

// Slot batch values are a presentation of aggregate usage, not a resource-to-lot assignment.
func projectSlotUsage(db *gorm.DB, userID uint, lots []membership.MembershipUserBenefit) error {
	usage := map[string]int{}
	for _, typ := range []string{membership.EntitlementPublishSlot, membership.EntitlementPromotionSlot} {
		present := false
		for _, lot := range lots {
			if lot.EntitlementType == typ {
				present = true
				break
			}
		}
		if !present {
			continue
		}
		q := db.Model(&house.Resource{}).Scopes(house.ScopeAgentResources).Where("owner = ? AND status = ?", userID, house.ResourceStatusOnShelf)
		if typ == membership.EntitlementPromotionSlot {
			q = q.Where("is_promoted = ?", true)
		}
		var count int64
		if err := q.Count(&count).Error; err != nil {
			return err
		}
		usage[typ] = int(count)
	}
	for i := range lots {
		lot := &lots[i]
		if !membership.IsSlotEntitlement(lot.EntitlementType) {
			continue
		}
		allocated := usage[lot.EntitlementType]
		if allocated > lot.TotalAmount {
			allocated = lot.TotalAmount
		}
		if allocated < 0 {
			allocated = 0
		}
		lot.AllocatedAmount = allocated
		usage[lot.EntitlementType] -= allocated
	}
	// A task may not have reconciled an expired lot yet. Report the real
	// over-capacity count instead of hiding it from the aggregate summary.
	for typ, excess := range usage {
		if excess <= 0 {
			continue
		}
		for i := len(lots) - 1; i >= 0; i-- {
			if lots[i].EntitlementType == typ {
				lots[i].AllocatedAmount += excess
				break
			}
		}
	}
	return nil
}

// TotalCapacity 返回当前有效批次的总容量。录房、推广占用按房源实际状态计算。
func (service *EntitlementService) TotalCapacity(userID uint, entitlementType string) (int, error) {
	if userID == 0 {
		return 0, nil
	}
	now := time.Now()

	// COALESCE 兜底：没有任何批次时 SUM 返回 NULL，直接扫进 int 会报错。
	var total *int
	err := global.GVA_DB.Model(&membership.MembershipUserBenefit{}).
		Where("user_id = ? AND entitlement_type = ? AND status = ?",
			userID, entitlementType, membership.LotStatusActive).
		Where("starts_at <= ?", now).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Select("COALESCE(SUM(total_amount), 0)").
		Scan(&total).Error
	if err != nil {
		return 0, err
	}
	if total == nil {
		return 0, nil
	}
	return *total, nil
}

// HasQualification 是否拥有某项资格型权益（邀约资格）。
//
// 资格型只校验有没有可用批次，不扣减任何数量（规格「权益包类型」表）。
func (service *EntitlementService) HasQualification(userID uint, entitlementType string) (bool, error) {
	if userID == 0 {
		return false, nil
	}
	now := time.Now()
	var count int64
	err := global.GVA_DB.Model(&membership.MembershipUserBenefit{}).
		Where("user_id = ? AND entitlement_type = ? AND status = ?",
			userID, entitlementType, membership.LotStatusActive).
		Where("starts_at <= ?", now).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}
