package membership

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 权益消费的服务层测试。
//
// 用内存 sqlite 而不是 mock：这些函数的正确性几乎全在 SQL 里
// （FEFO 排序、带条件的 UPDATE、唯一索引挡重复），mock 掉数据库
// 等于把要测的东西测掉了。
//
// sqlite 测不到的一件事要说清楚：它会静默忽略 FOR UPDATE，
// 所以行锁本身在这里没有被验证。能验证的是行锁之外的第二道保险——
// 带条件的 UPDATE + RowsAffected 判断。真正的并发超卖要靠
// MySQL 上的压测确认，不能因为这些测试过了就认为并发是安全的。
func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	// 每个测试一个独立的库名：共享 cache 的内存库在同名时会串数据，
	// 一个测试建的批次会被另一个测试读到，失败原因极难定位。
	dsn := "file:" + t.Name() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	err = db.AutoMigrate(
		&membership.MembershipUserBenefit{},

		&membership.MembershipUserBenefitRecord{},
		&membership.MembershipUserLevelPackage{},
	)
	if err != nil {
		t.Fatalf("建表失败: %v", err)
	}

	// 服务层读的是全局连接。测试结束后恢复，避免影响其他测试。
	previous := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previous })
	return db
}

func TestExpiredLotClaimCanRecoverAndComplete(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}
	expired := makeLot(t, db, 77, membership.EntitlementPublishSlot, membership.SourceKindMembership, 1, -time.Hour)
	makeLot(t, db, 77, membership.EntitlementPublishSlot, membership.SourceKindPackage, 1, 24*time.Hour)
	claimed, err := service.ClaimExpiredLots(10)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("claim: %v %v", claimed, err)
	}
	if again, err := service.ClaimExpiredLots(10); err != nil || len(again) != 0 {
		t.Fatalf("lease not exclusive: %v %v", again, err)
	}
	if err := service.ReleaseExpiryClaim(claimed[0].ID, claimed[0].ExpiryClaimToken); err != nil {
		t.Fatal(err)
	}
	recovered, err := service.ClaimExpiredLots(10)
	if err != nil || len(recovered) != 1 {
		t.Fatalf("unfinished lot was not recovered: %v %v", recovered, err)
	}
	if err := db.Model(&expired).Update("expiry_reconciled", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.ReleaseExpiryClaim(recovered[0].ID, recovered[0].ExpiryClaimToken); err != nil {
		t.Fatal(err)
	}
	if again, err := service.ClaimExpiredLots(10); err != nil || len(again) != 0 {
		t.Fatalf("completed lot reclaimed: %v %v", again, err)
	}
}

// makeLot 建一个可消费批次。expiresIn 为 0 表示永不过期。
func makeLot(t *testing.T, db *gorm.DB, userID uint, entitlementType, sourceKind string,
	total int, expiresIn time.Duration) membership.MembershipUserBenefit {
	t.Helper()

	lot := membership.MembershipUserBenefit{
		UserID:          userID,
		EntitlementType: entitlementType,
		SourceKind:      sourceKind,
		TotalAmount:     total,
		StartsAt:        time.Now().Add(-time.Hour),
		Status:          membership.LotStatusActive,
	}
	if expiresIn != 0 {
		expiresAt := time.Now().Add(expiresIn)
		lot.ExpiresAt = &expiresAt
	}
	if err := db.Create(&lot).Error; err != nil {
		t.Fatalf("建批次失败: %v", err)
	}
	return lot
}

// 消费顺序：会员额度先用完，再用独立包，最后才是存量旧额度。
//
// 这是产品明确选过的口径（会员额度会随会员到期清零，不先用就浪费）。
// 顺序错了用户不会报障——他只是会在某天发现自己买的包白买了，
// 而那时候已经无从追溯。
func TestConsumeOrderMembershipFirst(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}
	const userID = uint(1)

	// 刻意按"反序"创建：legacy 最先建、membership 最后建。
	// 如果排序没生效而是按 id 先后消费，这个用例就会失败。
	legacy := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindLegacy, 1, 0)
	pack := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 1, 30*24*time.Hour)
	member := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindMembership, 1, 30*24*time.Hour)

	want := []uint{member.ID, pack.ID, legacy.ID}
	for i, wantLotID := range want {
		usage, err := service.ConsumeOnce(ConsumeOnceRequest{
			UserID:          userID,
			EntitlementType: membership.EntitlementLandlordContact,
			IdempotencyKey:  fmt.Sprintf("order-%d", i),
		})
		if err != nil {
			t.Fatalf("第 %d 次消费失败: %v", i+1, err)
		}
		if usage.EntitlementLotID != wantLotID {
			t.Errorf("第 %d 次消费扣的是批次 %d，应该扣 %d",
				i+1, usage.EntitlementLotID, wantLotID)
		}
	}

	// 三个批次都用光了，第四次必须是额度不足。
	_, err := service.ConsumeOnce(ConsumeOnceRequest{
		UserID:          userID,
		EntitlementType: membership.EntitlementLandlordContact,
		IdempotencyKey:  "order-exhausted",
	})
	if !errors.Is(err, ErrInsufficient) {
		t.Errorf("批次全部用光后应返回 ErrInsufficient，实际: %v", err)
	}
}

// 同类型内部按最早到期优先，永不过期的排最后。
//
// MySQL 和 sqlite 都把 NULL 排在 ASC 的最前面，所以不特殊处理的话
// 永不过期的批次会被优先消费，会过期的额度白白烂掉。
func TestConsumeOrderEarliestExpiryFirst(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}
	const userID = uint(2)

	never := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 1, 0)
	late := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 1, 30*24*time.Hour)
	soon := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 1, time.Hour)

	want := []uint{soon.ID, late.ID, never.ID}
	for i, wantLotID := range want {
		usage, err := service.ConsumeOnce(ConsumeOnceRequest{
			UserID:          userID,
			EntitlementType: membership.EntitlementLandlordContact,
			IdempotencyKey:  fmt.Sprintf("expiry-%d", i),
		})
		if err != nil {
			t.Fatalf("第 %d 次消费失败: %v", i+1, err)
		}
		if usage.EntitlementLotID != wantLotID {
			t.Errorf("第 %d 次消费扣的是批次 %d，应该扣 %d（最早到期优先）",
				i+1, usage.EntitlementLotID, wantLotID)
		}
	}
}

// 幂等键重放不重复扣减。
//
// 这条如果坏了，用户网络一抖、前端重试一次就被扣两次，
// 而且他拿到的是正常响应，不会报障。
func TestConsumeOnceIdempotent(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}
	const userID = uint(3)

	lot := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 5, 0)

	first, err := service.ConsumeOnce(ConsumeOnceRequest{
		UserID:          userID,
		EntitlementType: membership.EntitlementLandlordContact,
		ResourceID:      99,
		IdempotencyKey:  "replay-key",
	})
	if err != nil {
		t.Fatalf("首次消费失败: %v", err)
	}

	second, err := service.ConsumeOnce(ConsumeOnceRequest{
		UserID:          userID,
		EntitlementType: membership.EntitlementLandlordContact,
		ResourceID:      99,
		IdempotencyKey:  "replay-key",
	})
	if err != nil {
		t.Fatalf("重放失败: %v", err)
	}
	if second.ID != first.ID {
		t.Errorf("重放应返回原流水 %d，实际新建了 %d", first.ID, second.ID)
	}

	var fresh membership.MembershipUserBenefit
	if err := db.Where("id = ?", lot.ID).First(&fresh).Error; err != nil {
		t.Fatal(err)
	}
	if fresh.UsedAmount != 1 {
		t.Errorf("重放后 used_amount 应为 1，实际 %d", fresh.UsedAmount)
	}

	var logs int64
	db.Model(&membership.MembershipUserBenefitRecord{}).Count(&logs)
	if logs != 1 {
		t.Errorf("重放后流水应只有 1 条，实际 %d 条", logs)
	}
}

// 业务去重键命中时也不扣减，且返回的是原流水。
//
// 和幂等键是两件事：幂等键防的是同一次请求重放，
// 去重键防的是业务规则上同一个窗口内的重复消费（R-24 的 24 小时）。
func TestConsumeOnceDedupe(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}
	const userID = uint(4)

	lot := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 5, 0)

	first, err := service.ConsumeOnce(ConsumeOnceRequest{
		UserID:          userID,
		EntitlementType: membership.EntitlementLandlordContact,
		DedupeKey:       "window-1",
		IdempotencyKey:  "dedupe-req-1",
	})
	if err != nil {
		t.Fatalf("首次消费失败: %v", err)
	}

	// 不同的幂等键（不同请求），但同一个业务窗口。
	second, err := service.ConsumeOnce(ConsumeOnceRequest{
		UserID:          userID,
		EntitlementType: membership.EntitlementLandlordContact,
		DedupeKey:       "window-1",
		IdempotencyKey:  "dedupe-req-2",
	})
	if err != nil {
		t.Fatalf("同窗口第二次消费失败: %v", err)
	}
	if second.ID != first.ID {
		t.Errorf("命中去重应返回原流水 %d，实际 %d", first.ID, second.ID)
	}

	var fresh membership.MembershipUserBenefit
	db.Where("id = ?", lot.ID).First(&fresh)
	if fresh.UsedAmount != 1 {
		t.Errorf("命中去重后 used_amount 应为 1，实际 %d", fresh.UsedAmount)
	}

	// 换一个窗口要能正常扣。
	third, err := service.ConsumeOnce(ConsumeOnceRequest{
		UserID:          userID,
		EntitlementType: membership.EntitlementLandlordContact,
		DedupeKey:       "window-2",
		IdempotencyKey:  "dedupe-req-3",
	})
	if err != nil {
		t.Fatalf("新窗口消费失败: %v", err)
	}
	if third.ID == first.ID {
		t.Error("新窗口应产生新流水，不该命中去重")
	}
	db.Where("id = ?", lot.ID).First(&fresh)
	if fresh.UsedAmount != 2 {
		t.Errorf("新窗口扣减后 used_amount 应为 2，实际 %d", fresh.UsedAmount)
	}
}

// 已耗尽的批次会被跳过，继续往下找有余量的。
//
// 真实场景是并发：FEFO 选中的批次在加锁后被别人抢光。
// 这里用一个 total=used 的批次模拟那个结果。
func TestConsumeSkipsExhaustedLot(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}
	const userID = uint(5)

	// 这个批次会员来源、排在最前，但已经用光了。
	exhausted := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindMembership, 1, time.Hour)
	db.Model(&membership.MembershipUserBenefit{}).Where("id = ?", exhausted.ID).
		Update("used_amount", 1)

	usable := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 1, 30*24*time.Hour)

	usage, err := service.ConsumeOnce(ConsumeOnceRequest{
		UserID:          userID,
		EntitlementType: membership.EntitlementLandlordContact,
		IdempotencyKey:  "skip-1",
	})
	if err != nil {
		t.Fatalf("消费失败: %v", err)
	}
	if usage.EntitlementLotID != usable.ID {
		t.Errorf("应跳过耗尽批次扣 %d，实际扣了 %d", usable.ID, usage.EntitlementLotID)
	}
}

// 到期批次和尚未生效的批次都不能消费。
func TestConsumeIgnoresExpiredAndFutureLots(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}
	const userID = uint(6)

	// 已过期（expires_at 在过去）。
	makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 5, -time.Hour)

	// 尚未生效（starts_at 在未来）。
	future := membership.MembershipUserBenefit{
		UserID:          userID,
		EntitlementType: membership.EntitlementLandlordContact,
		SourceKind:      membership.SourceKindPackage,
		TotalAmount:     5,
		StartsAt:        time.Now().Add(time.Hour),
		Status:          membership.LotStatusActive,
	}
	if err := db.Create(&future).Error; err != nil {
		t.Fatal(err)
	}

	// 状态不是 active。
	cancelled := makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 5, 0)
	db.Model(&membership.MembershipUserBenefit{}).Where("id = ?", cancelled.ID).
		Update("status", membership.LotStatusCancelled)

	_, err := service.ConsumeOnce(ConsumeOnceRequest{
		UserID:          userID,
		EntitlementType: membership.EntitlementLandlordContact,
		IdempotencyKey:  "invalid-lots",
	})
	if !errors.Is(err, ErrInsufficient) {
		t.Errorf("只有不可用批次时应返回 ErrInsufficient，实际: %v", err)
	}
}

func TestEntitlementTypeGuards(t *testing.T) {
	newTestDB(t)
	_, err := (&EntitlementService{}).ConsumeOnce(ConsumeOnceRequest{UserID: 1, EntitlementType: membership.EntitlementPublishSlot, IdempotencyKey: "guard"})
	if err == nil {
		t.Fatal("槽位型权益不能按次数扣减")
	}
}

// TotalCapacity 只累加可用批次的总量。
//
// 录入额度判断就靠这个数字，算多了用户能超额上架，
// 算少了他明明有额度却被拦住。
func TestTotalCapacity(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}
	const userID = uint(8)

	makeLot(t, db, userID, membership.EntitlementPublishSlot,
		membership.SourceKindMembership, 20, 30*24*time.Hour)
	makeLot(t, db, userID, membership.EntitlementPublishSlot,
		membership.SourceKindPackage, 10, 30*24*time.Hour)
	// 已过期，不计入。
	makeLot(t, db, userID, membership.EntitlementPublishSlot,
		membership.SourceKindPackage, 100, -time.Hour)
	// 别人的批次，不计入。
	makeLot(t, db, 999, membership.EntitlementPublishSlot,
		membership.SourceKindPackage, 100, 30*24*time.Hour)
	// 另一种权益，不计入。
	makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 100, 30*24*time.Hour)

	capacity, err := service.TotalCapacity(userID, membership.EntitlementPublishSlot)
	if err != nil {
		t.Fatalf("读总量失败: %v", err)
	}
	if capacity != 30 {
		t.Errorf("总量应为 30，实际 %d", capacity)
	}

	// 没有任何批次时要返回 0 而不是报错（SUM 返回 NULL）。
	empty, err := service.TotalCapacity(12345, membership.EntitlementPublishSlot)
	if err != nil {
		t.Fatalf("无批次用户读总量失败: %v", err)
	}
	if empty != 0 {
		t.Errorf("无批次用户总量应为 0，实际 %d", empty)
	}
}

// RemainingTx 要能看到同一事务里刚扣掉的那一次。
//
// 这是它存在的全部理由：扣次之后要把剩余量写进业务流水，
// 用事务外的连接去读会读到扣减前的值，流水里的剩余数就会多 1。
func TestRemainingTxSeesUncommittedDeduction(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}
	const userID = uint(9)

	makeLot(t, db, userID, membership.EntitlementLandlordContact,
		membership.SourceKindPackage, 3, 0)

	var insideTx int
	err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := service.ConsumeOnceTx(tx, ConsumeOnceRequest{
			UserID:          userID,
			EntitlementType: membership.EntitlementLandlordContact,
			IdempotencyKey:  "remaining-1",
		}); err != nil {
			return err
		}
		var err error
		insideTx, err = service.RemainingTx(tx, userID, membership.EntitlementLandlordContact)
		return err
	})
	if err != nil {
		t.Fatalf("事务失败: %v", err)
	}
	if insideTx != 2 {
		t.Errorf("事务内剩余应为 2（扣减后），实际 %d", insideTx)
	}

	after, err := service.RemainingTx(nil, userID, membership.EntitlementLandlordContact)
	if err != nil {
		t.Fatal(err)
	}
	if after != 2 {
		t.Errorf("提交后剩余应为 2，实际 %d", after)
	}
}

// 会员到期要翻成 expired，没到期的不能动。
//
// 不翻的后果是续费顺延会从一个已经过去的日期往后算，
// 用户今天付钱买 30 天，拿到的会员可能昨天就到期了。
func TestExpireMemberships(t *testing.T) {
	db := newTestDB(t)
	service := &EntitlementService{}

	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(30 * 24 * time.Hour)

	overdue := membership.MembershipUserLevelPackage{
		UserID: 1, PlanCode: "basic", StartsAt: past.Add(-24 * time.Hour),
		ExpiresAt: &past, Status: membership.MembershipActive,
	}
	living := membership.MembershipUserLevelPackage{
		UserID: 2, PlanCode: "basic", StartsAt: past,
		ExpiresAt: &future, Status: membership.MembershipActive,
	}
	// 永久会员（注册会员）：expires_at 为空，永远不该被翻。
	permanent := membership.MembershipUserLevelPackage{
		UserID: 3, PlanCode: "free", StartsAt: past,
		Status: membership.MembershipActive,
	}
	for _, m := range []*membership.MembershipUserLevelPackage{&overdue, &living, &permanent} {
		if err := db.Create(m).Error; err != nil {
			t.Fatal(err)
		}
	}

	flipped, err := service.ExpireMemberships(100)
	if err != nil {
		t.Fatalf("翻转失败: %v", err)
	}
	if flipped != 1 {
		t.Errorf("应翻转 1 条，实际 %d", flipped)
	}

	assertStatus := func(id uint, want string, label string) {
		var m membership.MembershipUserLevelPackage
		if err := db.Where("id = ?", id).First(&m).Error; err != nil {
			t.Fatal(err)
		}
		if m.Status != want {
			t.Errorf("%s 状态应为 %s，实际 %s", label, want, m.Status)
		}
	}
	assertStatus(overdue.ID, membership.MembershipExpired, "已过期会员")
	assertStatus(living.ID, membership.MembershipActive, "未到期会员")
	assertStatus(permanent.ID, membership.MembershipActive, "永久会员")

	// 重复执行是幂等的：第二轮没有可翻的。
	flipped, err = service.ExpireMemberships(100)
	if err != nil {
		t.Fatal(err)
	}
	if flipped != 0 {
		t.Errorf("第二轮应翻转 0 条，实际 %d", flipped)
	}
}
