package human

import (
	"strings"
	"time"
)

// 身份证号校验和脱敏（原型 10a）。
//
// 全部做成纯函数，不碰数据库，是为了能单测。这里判松了的后果很具体：
// 校验不严 → 乱填的号码被送去第三方核验 → 要么白花钱，要么被供应商限流。
// 原型明确要求「校验失败不调用第三方」，所以这道校验是硬门槛，不是提示。

// 校验位权重和码表，来自 GB 11643-1999（ISO 7064 MOD 11-2）。
// 这两个数组的顺序和取值不能改。
var (
	idCardWeights    = [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	idCardCheckChars = [11]byte{'1', '0', 'X', '9', '8', '7', '6', '5', '4', '3', '2'}
)

// IsValidIDCard 校验 18 位身份证号。
//
// 只收 18 位。15 位的老号码不收：那种号没有校验位，没法在不调第三方的前提下
// 判断真假，而且 1999 年就停止发放了，现在还在用的话让用户去换证。
//
// 校验三件事：长度和字符、出生日期是真实日期、校验位正确。
// 三者缺一不可——只看长度的话 "11010119900307123X" 改掉任何一位都还能通过。
func IsValidIDCard(id string) bool {
	id = NormalizeIDCard(id)
	if len(id) != 18 {
		return false
	}

	// 前 17 位必须是数字。
	for i := 0; i < 17; i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}

	// 出生日期必须是真实存在的日期。
	// 不能只判范围：20010230（2 月 30 日）在范围内但不存在，
	// time.Parse 会把它判掉，自己写月份天数表迟早漏闰年。
	if !isValidBirthDate(id[6:14]) {
		return false
	}

	// 校验位。
	sum := 0
	for i := 0; i < 17; i++ {
		sum += int(id[i]-'0') * idCardWeights[i]
	}
	return id[17] == idCardCheckChars[sum%11]
}

// NormalizeIDCard 归一化：去空格、末位小写 x 转大写。
//
// 用户从别处复制证件号经常带空格，末位的 x 大小写也随手输。
// 这两种都是同一个号，不该因为格式判成非法——但归一化只做这两件，
// 不做任何猜测性的修补。
func NormalizeIDCard(id string) string {
	id = strings.TrimSpace(id)
	id = strings.ReplaceAll(id, " ", "")
	if len(id) == 18 && (id[17] == 'x') {
		return id[:17] + "X"
	}
	return id
}

// isValidBirthDate 校验 YYYYMMDD 是真实日期，且不在未来。
//
// 未来日期要拦：出生日期在明天的证件号一定是编的，
// 但它能通过长度和校验位（校验位只校验数字，不校验语义）。
func isValidBirthDate(s string) bool {
	birth, err := time.Parse("20060102", s)
	if err != nil {
		return false
	}
	if birth.After(time.Now()) {
		return false
	}
	// 1900 年之前的出生日期不接受：第二代身份证不可能有，
	// 出现就是编的或者填错了。
	return birth.Year() >= 1900
}

// MaskIDNumber 脱敏证件号：保留前 6 位（行政区划）和后 2 位。
//
// 中间 10 位必须盖掉——那里是出生日期 + 顺序码，
// 保留出生日期等于保留了一个强识别字段，和不脱敏差别不大。
// 后 2 位保留是为了让用户和运营能核对"是不是这张证"。
//
// 非 18 位的输入全部盖掉，不做部分展示：长度不对说明数据本身有问题，
// 这时候露出任何一位都没有收益。
func MaskIDNumber(id string) string {
	id = NormalizeIDCard(id)
	if len(id) != 18 {
		return strings.Repeat("*", len(id))
	}
	return id[:6] + "********" + id[16:]
}

// MaskRealName 脱敏姓名：保留姓，其余盖掉。
//
// 按 rune 处理，不能按 byte——中文名按 byte 切会切出乱码。
// 复姓（欧阳、司马）这里只保留第一个字，没有去猜复姓：
// 猜错比少露一个字更糟，而且脱敏姓名只是给运营做粗核对，
// 核验姓名按明文留存，身份证号只保留脱敏值。
func MaskRealName(name string) string {
	name = strings.TrimSpace(name)
	runes := []rune(name)
	switch len(runes) {
	case 0:
		return ""
	case 1:
		return "*"
	default:
		return string(runes[0]) + strings.Repeat("*", len(runes)-1)
	}
}
