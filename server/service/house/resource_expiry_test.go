package house

import "testing"

// 窗口天数的解析必须对脏配置足够钝：运营在后台填错了不能把全站房源下架。
func TestParseExpiryWindowDays(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{"15", 15},
		{"5", 5},
		{" 30 ", 30}, // 两边空格要容忍
		{"", DefaultExpiryWindowDays},
		{"abc", DefaultExpiryWindowDays},
		// 下面三个是关键：0 和负数如果按字面值用，
		// CalcExpiresAt 会算出"已经过期"，定时任务下一轮就把全部在架房源下架。
		{"0", DefaultExpiryWindowDays},
		{"-1", DefaultExpiryWindowDays},
		{"15.5", DefaultExpiryWindowDays}, // Atoi 解析不了小数
	}

	for _, c := range cases {
		if got := parseExpiryWindowDays(c.raw); got != c.want {
			t.Errorf("parseExpiryWindowDays(%q) = %d, 期望 %d", c.raw, got, c.want)
		}
	}
}
