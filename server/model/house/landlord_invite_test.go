package house

import (
	"testing"
	"time"
)

// 授权资格判断。判松了会让过期邀约还能授权，48 小时的限制就形同虚设。
func TestCanAuthorize(t *testing.T) {
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.Local)

	cases := []struct {
		name   string
		invite *LandlordInvite
		want   bool
	}{
		{
			name:   "待授权且未过期",
			invite: &LandlordInvite{Status: InviteStatusPendingAuth, ExpiresAt: now.Add(time.Hour)},
			want:   true,
		},
		{
			name:   "nil",
			invite: nil,
			want:   false,
		},
		{
			name:   "待授权但已过期",
			invite: &LandlordInvite{Status: InviteStatusPendingAuth, ExpiresAt: now.Add(-time.Second)},
			want:   false,
		},
		{
			// 边界：恰好等于到期时刻算已过期，和房源过期窗口取同样的
			// 左闭右开语义。
			name:   "恰好到期",
			invite: &LandlordInvite{Status: InviteStatusPendingAuth, ExpiresAt: now},
			want:   false,
		},
		{
			// 下面四个是防重复授权和防复用旧 token。
			name:   "已授权",
			invite: &LandlordInvite{Status: InviteStatusAuthorized, ExpiresAt: now.Add(time.Hour)},
			want:   false,
		},
		{
			name:   "已过期状态",
			invite: &LandlordInvite{Status: InviteStatusExpired, ExpiresAt: now.Add(time.Hour)},
			want:   false,
		},
		{
			name:   "角色冲突失败",
			invite: &LandlordInvite{Status: InviteStatusFailed, ExpiresAt: now.Add(time.Hour)},
			want:   false,
		},
		{
			name:   "经纪人已取消",
			invite: &LandlordInvite{Status: InviteStatusCancelled, ExpiresAt: now.Add(time.Hour)},
			want:   false,
		},
		{
			// 空状态是脏数据，不是 pending_owner_auth，拒绝。
			name:   "状态为空",
			invite: &LandlordInvite{ExpiresAt: now.Add(time.Hour)},
			want:   false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CanAuthorize(c.invite, now); got != c.want {
				t.Errorf("CanAuthorize() = %v, 期望 %v", got, c.want)
			}
		})
	}
}

// 48 小时窗口是产品在原型里写明的，改动会直接影响房东的授权时限。
func TestCalcInviteExpiry(t *testing.T) {
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.Local)
	want := time.Date(2026, 11, 19, 10, 0, 0, 0, time.Local)
	if got := CalcInviteExpiry(now); !got.Equal(want) {
		t.Errorf("CalcInviteExpiry() = %v, 期望 %v", got, want)
	}
	if InviteExpireWindow != 48*time.Hour {
		t.Errorf("InviteExpireWindow = %v, 期望 48h", InviteExpireWindow)
	}
}

// expired 和 failed 都是终态，但它们在统计里必须分开——
// 数据中心统计「邀约已过期」只算 expired（R-25）。
// 这个测试钉住的是「两者都算终态」，而不是「两者等价」。
func TestIsInviteFinal(t *testing.T) {
	final := []string{
		InviteStatusAuthorized,
		InviteStatusExpired,
		InviteStatusFailed,
		InviteStatusCancelled,
	}
	for _, status := range final {
		if !IsInviteFinal(status) {
			t.Errorf("IsInviteFinal(%q) = false, 期望 true", status)
		}
	}

	notFinal := []string{InviteStatusPendingAuth, "", "unknown"}
	for _, status := range notFinal {
		if IsInviteFinal(status) {
			t.Errorf("IsInviteFinal(%q) = true, 期望 false", status)
		}
	}

	// 口径保护：这两个常量的值不能相同，否则统计会把失败算成过期。
	if InviteStatusExpired == InviteStatusFailed {
		t.Error("expired 和 failed 不能是同一个值，R-25 的统计口径依赖它们可区分")
	}
}
