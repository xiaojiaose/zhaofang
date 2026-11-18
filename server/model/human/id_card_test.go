package human

import "strings"
import "testing"

// 原型 10a 明确要求「校验失败不调用第三方」，所以这道校验是硬门槛。
// 判松了就会把乱填的号码送去核验：白花钱，还可能被供应商限流。
//
// 下面所有号码的校验位都是按 GB 11643（ISO 7064 MOD 11-2）算出来的，
// 不是手写的，也不是真人证件号。
func TestIsValidIDCard(t *testing.T) {
	valid := []string{
		"11010119900307109X", // 末位校验位为 X
		"110101199003075170", // 末位校验位为数字
		"440301198512318022",
		"310101200002294569", // 2000-02-29，闰年
	}
	for _, id := range valid {
		if !IsValidIDCard(id) {
			t.Errorf("IsValidIDCard(%q) = false, 期望 true", id)
		}
	}

	// 下面这组里，日期非法的几个用例**校验位是正确的**。
	// 这是故意的：如果连校验位也错，那么删掉 isValidBirthDate
	// 测试依然会过——校验位那道判断替它把用例拦了，日期校验等于没测。
	invalid := []struct {
		id     string
		reason string
	}{
		{"", "空串"},
		{"11010119900307109", "只有 17 位"},
		{"11010119900307109X1", "19 位"},
		{"110101199003071091", "校验位错，正确是 X"},
		{"11010119900307109Y", "校验位不是合法字符"},
		{"1101011990030710AX", "前 17 位含字母"},
		{"110101200102301239", "2 月 30 日不存在，校验位正确"},
		{"110101199013075174", "13 月，校验位正确"},
		{"110101189012315173", "1890 年，早于 1900，校验位正确"},
		{"150000000000000004", "全零日期，校验位正确"},
	}
	for _, c := range invalid {
		if IsValidIDCard(c.id) {
			t.Errorf("IsValidIDCard(%q) = true, 期望 false（%s）", c.id, c.reason)
		}
	}
}

// 未来出生日期能通过长度和校验位（校验位只校验数字，不管语义），
// 所以必须单独拦。出生日期在明天的证件号一定是编的。
func TestIsValidIDCardRejectsFutureBirthDate(t *testing.T) {
	// 2990-03-07，校验位按算法补齐（必须是正确的，
	// 否则它会先被校验位拦掉，未来日期这道判断等于没测）。
	future := "110101299003071098"
	if IsValidIDCard(future) {
		t.Errorf("IsValidIDCard(%q) = true, 期望 false（出生日期在未来）", future)
	}
}

// 归一化只做去空格和末位 x 转大写两件事。
// 用户从别处复制证件号经常带空格，不该因此判成非法。
func TestNormalizeIDCard(t *testing.T) {
	cases := map[string]string{
		"11010119900307109x":   "11010119900307109X",
		" 11010119900307109X ": "11010119900307109X",
		"110101 19900307 109X": "11010119900307109X",
		"110101199003075170":   "110101199003075170",
	}
	for in, want := range cases {
		if got := NormalizeIDCard(in); got != want {
			t.Errorf("NormalizeIDCard(%q) = %q, 期望 %q", in, got, want)
		}
	}

	// 归一化之后必须能通过校验，否则带空格的合法号码会被拒。
	if !IsValidIDCard(" 11010119900307109x ") {
		t.Error("带空格和小写 x 的合法证件号应该通过校验")
	}
}

// 中间 10 位必须盖掉：那里是出生日期 + 顺序码，
// 留着出生日期等于留了一个强识别字段，和不脱敏差别不大。
func TestMaskIDNumber(t *testing.T) {
	got := MaskIDNumber("11010119900307109X")
	if got != "110101********9X" {
		t.Errorf("MaskIDNumber = %q, 期望 110101********9X", got)
	}
	// 出生日期不能出现在脱敏结果里。
	if strings.Contains(got, "19900307") {
		t.Errorf("脱敏结果 %q 泄露了出生日期", got)
	}

	// 长度不对时全盖，不做部分展示。
	if got := MaskIDNumber("123"); got != "***" {
		t.Errorf("MaskIDNumber(短输入) = %q, 期望 ***", got)
	}
	if got := MaskIDNumber(""); got != "" {
		t.Errorf("MaskIDNumber(空) = %q, 期望空串", got)
	}
}

// 姓名必须按 rune 脱敏。按 byte 切中文名会切出乱码，
// 乱码展示到后台列表上会被当成数据损坏来排查。
func TestMaskRealName(t *testing.T) {
	cases := map[string]string{
		"张三":   "张*",
		"欧阳修":  "欧**",
		"王":    "*",
		"":     "",
		" 李四 ": "李*",
		"Lily": "L***",
	}
	for in, want := range cases {
		if got := MaskRealName(in); got != want {
			t.Errorf("MaskRealName(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

// 身份类型不能只靠 user_id：经纪人 ID 来自 sys_users，房东来自 wx_users，
// 两张表各自自增，user_id=5 可能是任一方。取值错了记录就永远查不出来。
func TestIsValidIdentityType(t *testing.T) {
	if !IsValidIdentityType(IdentityTypeAgent) || !IsValidIdentityType(IdentityTypeLandlord) {
		t.Error("agent 和 landlord 都应该是合法身份类型")
	}
	for _, bad := range []string{"", "wx", "AGENT", "landlord ", "admin"} {
		if IsValidIdentityType(bad) {
			t.Errorf("IsValidIdentityType(%q) = true, 期望 false", bad)
		}
	}
}
