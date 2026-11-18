package membership

import (
	"testing"
	"time"
)

// 剩余额度算错的后果是超卖或者额度凭空消失，而且不报错。
// 公式对槽位型和消耗型是同一个，所以两种都要验。
func TestEntitlementLotRemaining(t *testing.T) {
	cases := []struct {
		name string
		lot  EntitlementLot
		want int
	}{
		{
			name: "全新批次",
			lot:  EntitlementLot{TotalAmount: 10},
			want: 10,
		},
		{
			// 消耗型（直租查看）：用掉就没了。
			name: "消耗型已用3次",
			lot:  EntitlementLot{TotalAmount: 10, UsedAmount: 3},
			want: 7,
		},
		{
			// 槽位型（录入/推广）：占用中，释放后会还回来。
			name: "槽位型占用4个",
			lot:  EntitlementLot{TotalAmount: 10, AllocatedAmount: 4},
			want: 6,
		},
		{
			// 两个减项同时有值。理论上不会出现（一种权益只用一个），
			// 但公式必须都减掉——漏掉一项会让额度凭空多出来。
			name: "两种都有",
			lot:  EntitlementLot{TotalAmount: 10, UsedAmount: 3, AllocatedAmount: 4},
			want: 3,
		},
		{
			name: "刚好用完",
			lot:  EntitlementLot{TotalAmount: 5, UsedAmount: 5},
			want: 0,
		},
		{
			// 负数必须夹到 0。返回负数会让上层求和时悄悄出错：
			// 一个 -2 的批次会把另一个批次的 5 抹掉 2。
			name: "数据异常为负",
			lot:  EntitlementLot{TotalAmount: 5, UsedAmount: 8},
			want: 0,
		},
		{
			// ReservedAmount 本期不参与计算（产品确认不做预占）。
			// 如果哪天把它加进公式，这个用例会失败，提醒改的人确认口径。
			name: "预占字段不参与计算",
			lot:  EntitlementLot{TotalAmount: 10, ReservedAmount: 5},
			want: 10,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.lot.Remaining(); got != c.want {
				t.Errorf("Remaining() = %d, 期望 %d", got, c.want)
			}
		})
	}
}

// 批次可用性判错会让已到期的额度继续被消费，或者让有效额度用不了。
func TestEntitlementLotIsUsable(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	cases := []struct {
		name string
		lot  EntitlementLot
		want bool
	}{
		{
			name: "生效中有额度",
			lot:  EntitlementLot{Status: LotStatusActive, TotalAmount: 5, StartsAt: past, ExpiresAt: &future},
			want: true,
		},
		{
			name: "永不过期",
			lot:  EntitlementLot{Status: LotStatusActive, TotalAmount: 5, StartsAt: past},
			want: true,
		},
		{
			name: "已到期",
			lot:  EntitlementLot{Status: LotStatusActive, TotalAmount: 5, StartsAt: past, ExpiresAt: &past},
			want: false,
		},
		{
			// 到期时间正好等于当前时刻：算到期。
			// 左闭右开，和项目里其他时间窗口口径一致。
			name: "到期时间等于当前",
			lot:  EntitlementLot{Status: LotStatusActive, TotalAmount: 5, StartsAt: past, ExpiresAt: &now},
			want: false,
		},
		{
			name: "尚未生效",
			lot:  EntitlementLot{Status: LotStatusActive, TotalAmount: 5, StartsAt: future},
			want: false,
		},
		{
			name: "额度已用尽",
			lot:  EntitlementLot{Status: LotStatusActive, TotalAmount: 5, UsedAmount: 5, StartsAt: past},
			want: false,
		},
		{
			name: "已过期状态",
			lot:  EntitlementLot{Status: LotStatusExpired, TotalAmount: 5, StartsAt: past},
			want: false,
		},
		{
			name: "已作废",
			lot:  EntitlementLot{Status: LotStatusCancelled, TotalAmount: 5, StartsAt: past},
			want: false,
		},
		{
			// 退款处理中不能消费：还允许消费的话退款金额算不清。
			name: "退款处理中",
			lot:  EntitlementLot{Status: LotStatusRefunding, TotalAmount: 5, StartsAt: past},
			want: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.lot.IsUsable(now); got != c.want {
				t.Errorf("IsUsable() = %v, 期望 %v", got, c.want)
			}
		})
	}
}

// 产品已确认「会员额度优先，用完再用独立包」。
// 这个顺序反了的后果是用户买的独立包先被消费、会员额度月底清零作废，
// 等于平台白拿了用户的钱。
func TestConsumePriority(t *testing.T) {
	if consumePriority(SourceKindMembership) >= consumePriority(SourceKindPackage) {
		t.Error("会员批次的优先级必须高于（数字小于）独立包")
	}
	// 未知来源按独立包处理，不能排到会员前面。
	if consumePriority("unknown") != consumePriority(SourceKindPackage) {
		t.Error("未知来源应该按独立包的优先级处理")
	}
}

// 槽位型和消耗型的区别决定释放逻辑：槽位型释放时归还额度，
// 消耗型释放时什么都不做。判错会让查看次数在房源下架时凭空变多。
func TestIsSlotEntitlement(t *testing.T) {
	slot := []string{EntitlementPublishSlot, EntitlementPromotionSlot}
	for _, et := range slot {
		if !IsSlotEntitlement(et) {
			t.Errorf("IsSlotEntitlement(%q) = false, 期望 true", et)
		}
	}
	notSlot := []string{EntitlementLandlordContact, EntitlementInviteQualification, "", "publish"}
	for _, et := range notSlot {
		if IsSlotEntitlement(et) {
			t.Errorf("IsSlotEntitlement(%q) = true, 期望 false", et)
		}
	}
}

func TestIsValidEntitlementType(t *testing.T) {
	valid := []string{
		EntitlementPublishSlot, EntitlementPromotionSlot,
		EntitlementLandlordContact, EntitlementInviteQualification,
	}
	for _, et := range valid {
		if !IsValidEntitlementType(et) {
			t.Errorf("IsValidEntitlementType(%q) = false, 期望 true", et)
		}
	}
	for _, et := range []string{"", "PUBLISH_SLOT", "publish", "contact", "slot"} {
		if IsValidEntitlementType(et) {
			t.Errorf("IsValidEntitlementType(%q) = true, 期望 false", et)
		}
	}
}

// 到期动作不能用同一种：publish_slot 到期要下架房源，
// landlord_contact 到期只是不能再看。用错会把本来不该下架的房源下掉。
func TestDefaultExpireAction(t *testing.T) {
	cases := map[string]string{
		EntitlementPublishSlot:         ExpireActionOffShelf,
		EntitlementPromotionSlot:       ExpireActionReleasePromotion,
		EntitlementLandlordContact:     ExpireActionDisableConsume,
		EntitlementInviteQualification: ExpireActionDisableConsume,
	}
	for et, want := range cases {
		if got := DefaultExpireAction(et); got != want {
			t.Errorf("DefaultExpireAction(%q) = %q, 期望 %q", et, got, want)
		}
	}
	// 直租查看包到期不下架房源——它不拥有房源槽位。
	if DefaultExpireAction(EntitlementLandlordContact) == ExpireActionOffShelf {
		t.Error("直租查看包到期不应该下架房源")
	}
}

// 只有 active 可消费。refunding 也不行：退款处理中还消费，金额算不清。
func TestIsLotConsumable(t *testing.T) {
	if !IsLotConsumable(LotStatusActive) {
		t.Error("active 批次应该可消费")
	}
	for _, s := range []string{LotStatusExpired, LotStatusCancelled, LotStatusRefunding, ""} {
		if IsLotConsumable(s) {
			t.Errorf("IsLotConsumable(%q) = true, 期望 false", s)
		}
	}
}

// 会员有效性必须同时判状态和时间：
// 只判状态会把"到期任务还没跑到"的会员算成有效，
// 只判时间会把已作废的会员算成有效。
func TestUserMembershipIsActive(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	cases := []struct {
		name string
		m    UserMembership
		want bool
	}{
		{"生效中", UserMembership{Status: MembershipActive, ExpiresAt: &future}, true},
		{"永久会员", UserMembership{Status: MembershipActive}, true},
		{"时间已过但状态未更新", UserMembership{Status: MembershipActive, ExpiresAt: &past}, false},
		{"已作废但时间未到", UserMembership{Status: MembershipCancelled, ExpiresAt: &future}, false},
		{"已过期", UserMembership{Status: MembershipExpired, ExpiresAt: &past}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.m.IsActive(now); got != c.want {
				t.Errorf("IsActive() = %v, 期望 %v", got, c.want)
			}
		})
	}
}

// R-26：数据中心只汇总有效收款记录。
// 把作废的收款算进营收统计，运营对账时会对不上。
func TestOfflinePaymentIsEffective(t *testing.T) {
	if !(OfflinePayment{Status: PaymentActive}).IsEffective() {
		t.Error("active 收款应该计入统计")
	}
	if (OfflinePayment{Status: PaymentCancelled}).IsEffective() {
		t.Error("已作废的收款不能计入统计")
	}
}

// 永久套餐（注册会员）的 DurationDays 是 0，不能算成"0 天后到期"。
func TestMembershipPlanIsPermanent(t *testing.T) {
	if !(MembershipPlan{DurationDays: 0}).IsPermanent() {
		t.Error("DurationDays=0 应该是永久套餐")
	}
	if (MembershipPlan{DurationDays: 30}).IsPermanent() {
		t.Error("30 天套餐不是永久套餐")
	}
}
