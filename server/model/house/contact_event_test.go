package house

import (
	"testing"
	"time"
)

// R-24 的去重窗口判断。判错的后果是双向的：
// 该扣的不扣（白送次数），或者窗口内重复扣次（用户花两份钱看同一套房源）。
func TestShouldChargeContactView(t *testing.T) {
	// 固定一个时刻，避免测试依赖机器当前时间。
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.Local)

	cases := []struct {
		name string
		last *ContactEvent
		want bool
	}{
		{
			// 从没查过，必须扣次。
			name: "没有历史事件",
			last: nil,
			want: true,
		},
		{
			// 1 小时前查过，窗口还有 23 小时，不扣。
			name: "窗口内重复查看",
			last: &ContactEvent{DedupeUntilAt: now.Add(23 * time.Hour)},
			want: false,
		},
		{
			// 还差 1 秒到期，仍在窗口内。
			name: "距到期还有1秒",
			last: &ContactEvent{DedupeUntilAt: now.Add(time.Second)},
			want: false,
		},
		{
			// 边界：恰好等于截止时间算窗口已过。窗口取左闭右开，
			// 跟「24 小时内」的说法一致。
			name: "恰好等于截止时间",
			last: &ContactEvent{DedupeUntilAt: now},
			want: true,
		},
		{
			// 过期 1 秒，要重新扣次。
			name: "刚过期1秒",
			last: &ContactEvent{DedupeUntilAt: now.Add(-time.Second)},
			want: true,
		},
		{
			name: "过期很久",
			last: &ContactEvent{DedupeUntilAt: now.Add(-30 * 24 * time.Hour)},
			want: true,
		},
		{
			// 脏数据：截止时间零值。零值远早于 now，按已过期处理，
			// 结果是扣一次次数并写入正确的窗口，比白送更安全。
			name: "截止时间是零值",
			last: &ContactEvent{},
			want: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ShouldChargeContactView(c.last, now); got != c.want {
				t.Errorf("ShouldChargeContactView() = %v, 期望 %v", got, c.want)
			}
		})
	}
}

// 窗口长度必须是 24 小时：产品已确认的口径，改动会直接影响扣费。
func TestCalcDedupeUntil(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.Local)
	got := CalcDedupeUntil(now)

	want := time.Date(2026, 11, 17, 10, 0, 0, 0, time.Local)
	if !got.Equal(want) {
		t.Errorf("CalcDedupeUntil(%v) = %v, 期望 %v", now, got, want)
	}

	if ContactDedupeWindow != 24*time.Hour {
		t.Errorf("ContactDedupeWindow = %v, 期望 24h", ContactDedupeWindow)
	}
}

// 刚写入的事件立刻再查一次，必须命中去重。
// 这条是「双击不重复扣次」的最小复现：两次请求之间几乎没有时间差。
func TestFreshEventBlocksImmediateRecharge(t *testing.T) {
	now := time.Now()
	event := &ContactEvent{DedupeUntilAt: CalcDedupeUntil(now)}

	if ShouldChargeContactView(event, now) {
		t.Error("刚写入的事件应当命中去重，不该再扣次")
	}
	// 同一毫秒内的并发请求同样不该扣次。
	if ShouldChargeContactView(event, now.Add(time.Millisecond)) {
		t.Error("毫秒级并发请求应当命中去重")
	}
}
