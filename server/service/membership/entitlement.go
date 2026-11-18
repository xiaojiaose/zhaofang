package membership

import (
	"errors"
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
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

// AllocateSlotRequest 占用一个槽位（录入/推广）。
type AllocateSlotRequest struct {
	UserID          uint
	EntitlementType string
	ResourceID      uint
	// IdempotencyKey 幂等键。同一个 key 重复提交返回原结果，不重复占槽。
	IdempotencyKey string
}

// AllocateSlot 为房源占用一个槽位（原型 04e）。
//
// 槽位型权益的语义是"并发占用"：下架后归还，不是永久消费。
// 所以这里加的是 allocated_amount，释放时会减回去。
func (service *EntitlementService) AllocateSlot(req AllocateSlotRequest) (*membership.EntitlementAllocation, error) {
	if req.UserID == 0 {
		return nil, errors.New("请先登录")
	}
	if !membership.IsSlotEntitlement(req.EntitlementType) {
		return nil, fmt.Errorf("权益类型 %s 不是槽位型，不能占槽", req.EntitlementType)
	}
	if req.ResourceID == 0 {
		return nil, errors.New("请指定房源")
	}
	if req.IdempotencyKey == "" {
		return nil, errors.New("缺少幂等键")
	}

	var result *membership.EntitlementAllocation
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 幂等：同一个 key 已经占过，直接返回原记录。
		var existing membership.EntitlementAllocation
		err := tx.Where("idempotency_key = ?", req.IdempotencyKey).First(&existing).Error
		if err == nil {
			result = &existing
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 一个房源只能有一条生效的分配（规格明确要求）。
		// 这个约束没法用唯一索引表达——released 的历史记录会和新的
		// allocated 记录落在同一个 (resource_id, entitlement_type) 上。
		var active int64
		if err := tx.Model(&membership.EntitlementAllocation{}).
			Where("resource_id = ? AND entitlement_type = ? AND allocation_status = ?",
				req.ResourceID, req.EntitlementType, membership.AllocationAllocated).
			Count(&active).Error; err != nil {
			return err
		}
		if active > 0 {
			return fmt.Errorf("该房源已占用%s额度", req.EntitlementType)
		}

		lot, err := service.lockUsableLot(tx, req.UserID, req.EntitlementType, func(lotID uint) (bool, error) {
			// 条件更新：remaining > 0 写进 WHERE，
			// 抢输的请求会拿到 RowsAffected == 0 而不是把额度扣成负数。
			res := tx.Model(&membership.EntitlementLot{}).
				Where("id = ? AND total_amount - used_amount - allocated_amount > 0", lotID).
				UpdateColumn("allocated_amount", gorm.Expr("allocated_amount + 1"))
			if res.Error != nil {
				return false, res.Error
			}
			return res.RowsAffected > 0, nil
		})
		if err != nil {
			return err
		}

		now := time.Now()
		allocation := membership.EntitlementAllocation{
			EntitlementLotID: lot.ID,
			UserID:           req.UserID,
			EntitlementType:  req.EntitlementType,
			ResourceID:       req.ResourceID,
			Amount:           1,
			AllocationStatus: membership.AllocationAllocated,
			AllocatedAt:      &now,
			IdempotencyKey:   req.IdempotencyKey,
		}
		if err := tx.Create(&allocation).Error; err != nil {
			return err
		}
		result = &allocation
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ReleaseSlot 释放房源占用的槽位。
//
// tx 允许传 nil（自己开事务）。传入已有事务是常见用法：
// 下架、驳回、删除都要在同一个事务里释放槽位——
// 分开两个事务会出现"房源下架了但槽位没还"的中间态，
// 用户会以为额度被吞了。
func (service *EntitlementService) ReleaseSlot(tx *gorm.DB, userID uint, entitlementType string, resourceID uint, reason string) error {
	if resourceID == 0 {
		return errors.New("请指定房源")
	}
	run := func(db *gorm.DB) error {
		var allocations []membership.EntitlementAllocation
		// 按房源查而不是按幂等键：释放的触发点（下架、驳回）
		// 不知道当初占槽时用的幂等键。
		q := db.Where("resource_id = ? AND allocation_status = ?",
			resourceID, membership.AllocationAllocated)
		if entitlementType != "" {
			q = q.Where("entitlement_type = ?", entitlementType)
		}
		if userID != 0 {
			q = q.Where("user_id = ?", userID)
		}
		if err := q.Find(&allocations).Error; err != nil {
			return err
		}

		now := time.Now()
		for _, allocation := range allocations {
			// 带状态条件：并发的两次释放里只有一次会生效，
			// 否则批次的 allocated_amount 会被减两次。
			res := db.Model(&membership.EntitlementAllocation{}).
				Where("id = ? AND allocation_status = ?",
					allocation.ID, membership.AllocationAllocated).
				Updates(map[string]interface{}{
					"allocation_status": membership.AllocationReleased,
					"released_at":       now,
					"release_reason":    reason,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				// 别人已经释放过了，跳过。不报错——释放会被下架、
				// 驳回、定时任务多处触发，重复调用必须是幂等成功。
				continue
			}

			// 归还额度。带 allocated_amount >= amount 条件，
			// 避免任何情况下把它减成负数。
			if err := db.Model(&membership.EntitlementLot{}).
				Where("id = ? AND allocated_amount >= ?", allocation.EntitlementLotID, allocation.Amount).
				UpdateColumn("allocated_amount", gorm.Expr("allocated_amount - ?", allocation.Amount)).
				Error; err != nil {
				return err
			}
		}
		return nil
	}

	if tx != nil {
		return run(tx)
	}
	return global.GVA_DB.Transaction(run)
}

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
// 和 AllocateSlot 的本质区别：这里加的是 used_amount，永远不减回去。
// 房源下架不返还已使用的查看次数（规格「直租查看包叠加」）。
func (service *EntitlementService) ConsumeOnce(req ConsumeOnceRequest) (*membership.EntitlementUsageLog, error) {
	if req.UserID == 0 {
		return nil, errors.New("请先登录")
	}
	if membership.IsSlotEntitlement(req.EntitlementType) {
		return nil, fmt.Errorf("权益类型 %s 是槽位型，应该用 AllocateSlot", req.EntitlementType)
	}
	if !membership.IsValidEntitlementType(req.EntitlementType) {
		return nil, errors.New("权益类型不合法")
	}
	if req.IdempotencyKey == "" {
		return nil, errors.New("缺少幂等键")
	}

	var result *membership.EntitlementUsageLog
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
func (service *EntitlementService) ConsumeOnceTx(tx *gorm.DB, req ConsumeOnceRequest) (*membership.EntitlementUsageLog, error) {
	// 幂等：请求重放，返回原流水。
	var existing membership.EntitlementUsageLog
	err := tx.Where("idempotency_key = ?", req.IdempotencyKey).First(&existing).Error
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
		var dup membership.EntitlementUsageLog
		err := tx.Where("dedupe_key = ?", req.DedupeKey).
			Order("id desc").First(&dup).Error
		if err == nil {
			return &dup, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	lot, err := service.lockUsableLot(tx, req.UserID, req.EntitlementType, func(lotID uint) (bool, error) {
		res := tx.Model(&membership.EntitlementLot{}).
			Where("id = ? AND total_amount - used_amount - allocated_amount > 0", lotID).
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
	var fresh membership.EntitlementLot
	if err := tx.Where("id = ?", lot.ID).First(&fresh).Error; err != nil {
		return nil, err
	}

	usage := membership.EntitlementUsageLog{
		EntitlementLotID: lot.ID,
		UserID:           req.UserID,
		EntitlementType:  req.EntitlementType,
		Amount:           1,
		ResourceID:       req.ResourceID,
		DedupeKey:        req.DedupeKey,
		IdempotencyKey:   req.IdempotencyKey,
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
	err := db.Model(&membership.EntitlementLot{}).
		Where("user_id = ? AND entitlement_type = ? AND status = ?",
			userID, entitlementType, membership.LotStatusActive).
		Where("starts_at <= ?", now).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Select("COALESCE(SUM(total_amount - used_amount - allocated_amount), 0)").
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
) (*membership.EntitlementLot, error) {
	now := time.Now()
	tried := map[uint]bool{}

	for i := 0; i < maxLotCandidates; i++ {
		var lot membership.EntitlementLot
		q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND entitlement_type = ? AND status = ?",
				userID, entitlementType, membership.LotStatusActive).
			Where("total_amount - used_amount - allocated_amount > 0").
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

	var lots []membership.EntitlementLot
	// 只统计未到期的 active 批次：已到期的批次额度不能用，
	// 算进总量会让用户以为还有额度，点下去才报不足。
	err := global.GVA_DB.
		Where("user_id = ? AND status = ?", userID, membership.LotStatusActive).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Find(&lots).Error
	if err != nil {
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

// TotalCapacity 某种权益当前的总上限（所有可用批次的 total_amount 之和）。
//
// 给"按在架数量判断"的额度校验用（录入/上架）。
//
// 为什么录入额度不直接用 Remaining() 判断，而要单独有这个函数：
// publish_slot 限制的是"同时在架房源数"，而房源状态变更的入口很多
// （保存、批量上下架、审核驳回、15 天到期、删除、权益到期任务）。
// 任何一条路径漏了释放占用，allocated_amount 就会虚高，
// 用户明明只有 5 套在架却被告知额度已满，而且自己没法恢复。
//
// 所以判断仍然按"在架房源数 vs 总上限"算——这个数字每次都从
// resources 表实时数出来，不依赖占用记录的完整性。
// 占用记录只用于"这套房占的是哪个批次"的归属，
// 漏了最多影响权益到期时该下架哪套房，不会错误拦住或放行上架。
//
// 只算未到期的 active 批次：到期批次的额度不能再用，
// 算进上限会让用户以为还能上架，提交时才被拦住。
func (service *EntitlementService) TotalCapacity(userID uint, entitlementType string) (int, error) {
	if userID == 0 {
		return 0, nil
	}
	now := time.Now()

	// COALESCE 兜底：没有任何批次时 SUM 返回 NULL，直接扫进 int 会报错。
	var total *int
	err := global.GVA_DB.Model(&membership.EntitlementLot{}).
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
	err := global.GVA_DB.Model(&membership.EntitlementLot{}).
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

// ResourceAllocation 房源当前占用的槽位来源。
//
// 规格要求接口返回「当前房源占用的录入配额来源」和「推广位来源」——
// 用户要能看出这套房占的是会员额度还是哪个包的额度，
// 否则会员到期时房源被下架，用户不知道为什么。
func (service *EntitlementService) ResourceAllocation(resourceID uint, entitlementType string) (*membership.EntitlementAllocation, error) {
	if resourceID == 0 {
		return nil, nil
	}
	var allocation membership.EntitlementAllocation
	err := global.GVA_DB.
		Where("resource_id = ? AND entitlement_type = ? AND allocation_status = ?",
			resourceID, entitlementType, membership.AllocationAllocated).
		First(&allocation).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &allocation, nil
}
