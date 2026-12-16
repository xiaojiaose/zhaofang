package house

import (
	"strings"
	"testing"
	"time"
)

// 脱敏必须宁可多遮不要少遮：漏出去的号码收不回来。
func TestMaskPhone(t *testing.T) {
	cases := []struct {
		name  string
		phone string
		want  string
	}{
		{"标准手机号", "13812348000", "138****8000"},
		{"空串", "", ""},
		{"固话带区号", "01012345678", "010****5678"}, // 11 位，按手机号规则
		{"短号", "1234", "****"},                  // 太短，全遮
		{"极短", "1", "*"},
		{"8位固话", "62345678", "62****78"},
		{"超长脏数据", "138123480001234", "13***********34"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := MaskPhone(c.phone)
			if got != c.want {
				t.Errorf("MaskPhone(%q) = %q, 期望 %q", c.phone, got, c.want)
			}
			// 不变量：脱敏结果里不能出现原号码的中间段。
			// 11 位号码的第 4-7 位是最该遮住的部分。
			if len(c.phone) == 11 {
				middle := c.phone[3:7]
				if strings.Contains(got, middle) {
					t.Errorf("MaskPhone(%q) = %q，中间段 %q 没遮住", c.phone, got, middle)
				}
			}
		})
	}
}

// 绑定可用性判错的后果是下架房源还能拨通房东电话，产品明确要求失效。
func TestIsBindingUsable(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.Local)
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)

	cases := []struct {
		name    string
		binding *VirtualNumberBinding
		want    bool
	}{
		{
			name:    "正常生效中",
			binding: &VirtualNumberBinding{Status: VirtualBindingActive, VirtualNumber: "17000000000"},
			want:    true,
		},
		{
			name:    "nil",
			binding: nil,
			want:    false,
		},
		{
			// 房源下架后走到这里，必须拒绝。
			name:    "已解绑",
			binding: &VirtualNumberBinding{Status: VirtualBindingReleased, VirtualNumber: "17000000000"},
			want:    false,
		},
		{
			// 供应商没分配出号码，绑定是半成品。
			name:    "没有虚拟号",
			binding: &VirtualNumberBinding{Status: VirtualBindingActive, VirtualNumber: ""},
			want:    false,
		},
		{
			name:    "未到期",
			binding: &VirtualNumberBinding{Status: VirtualBindingActive, VirtualNumber: "17000000000", ExpiresAt: &future},
			want:    true,
		},
		{
			name:    "已过期",
			binding: &VirtualNumberBinding{Status: VirtualBindingActive, VirtualNumber: "17000000000", ExpiresAt: &past},
			want:    false,
		},
		{
			// 边界：恰好等于到期时刻算已过期，和联系方式窗口同样取左闭右开。
			name:    "恰好到期",
			binding: &VirtualNumberBinding{Status: VirtualBindingActive, VirtualNumber: "17000000000", ExpiresAt: &now},
			want:    false,
		},
		{
			// 空状态是脏数据，不是 active，拒绝。
			name:    "状态为空",
			binding: &VirtualNumberBinding{VirtualNumber: "17000000000"},
			want:    false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IsBindingUsable(c.binding, now); got != c.want {
				t.Errorf("IsBindingUsable() = %v, 期望 %v", got, c.want)
			}
		})
	}
}

// token 不能重放，过期不能用。
func TestIsCallTokenValid(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.Local)

	cases := []struct {
		name   string
		record *CallRecord
		want   bool
	}{
		{
			name:   "刚发放未过期",
			record: &CallRecord{Status: CallStatusPending, ExpiresAt: now.Add(time.Minute)},
			want:   true,
		},
		{
			name:   "nil",
			record: nil,
			want:   false,
		},
		{
			name:   "已过期",
			record: &CallRecord{Status: CallStatusPending, ExpiresAt: now.Add(-time.Second)},
			want:   false,
		},
		{
			name:   "恰好过期",
			record: &CallRecord{Status: CallStatusPending, ExpiresAt: now},
			want:   false,
		},
		{
			// 下面四个都是防重放：用过的 token 不能再拨。
			name:   "已拨出",
			record: &CallRecord{Status: CallStatusCalling, ExpiresAt: now.Add(time.Minute)},
			want:   false,
		},
		{
			name:   "已完成",
			record: &CallRecord{Status: CallStatusFinished, ExpiresAt: now.Add(time.Minute)},
			want:   false,
		},
		{
			name:   "已失败",
			record: &CallRecord{Status: CallStatusFailed, ExpiresAt: now.Add(time.Minute)},
			want:   false,
		},
		{
			// 房源下架时被置为 expired，即使时间还没到也不能用。
			name:   "被提前置为失效",
			record: &CallRecord{Status: CallStatusExpired, ExpiresAt: now.Add(time.Minute)},
			want:   false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IsCallTokenValid(c.record, now); got != c.want {
				t.Errorf("IsCallTokenValid() = %v, 期望 %v", got, c.want)
			}
		})
	}
}

// token 有效期是 5 分钟，改动会直接影响用户点拨打的成功率。
func TestCalcCallTokenExpiry(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.Local)
	want := time.Date(2026, 11, 16, 10, 5, 0, 0, time.Local)
	if got := CalcCallTokenExpiry(now); !got.Equal(want) {
		t.Errorf("CalcCallTokenExpiry() = %v, 期望 %v", got, want)
	}
	if CallTokenTTL != 5*time.Minute {
		t.Errorf("CallTokenTTL = %v, 期望 5m", CallTokenTTL)
	}
}
