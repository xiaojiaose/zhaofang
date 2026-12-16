package membership

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
)

// 消费顺序在两个地方各写了一遍：
//   - Go：membership.ConsumePriority，用于判断和迁移
//   - SQL：本包的 lotOrder 常量里那段 CASE，用于真正选批次
//
// 两边不一致的后果很隐蔽：SQL 按一种顺序选中批次并扣减，
// Go 代码按另一种顺序判断，排查时会看到「明明该扣会员额度，却扣了独立包」，
// 而且两段代码单看都是对的。
//
// 这个测试把 SQL 里的 CASE 解析出来，和 Go 的返回值逐个比对。
// 改任一边而忘了另一边，这里就会失败。
func TestLotOrderMatchesConsumePriority(t *testing.T) {
	sqlPriority := parseSourceKindCase(t, lotOrder)

	// SQL 里显式列出的每个 source_kind，优先级必须和 Go 一致。
	for kind, want := range sqlPriority {
		if got := membership.ConsumePriority(kind); got != want {
			t.Errorf("source_kind %q：SQL 里是 %d，ConsumePriority 返回 %d",
				kind, want, got)
		}
	}

	// 三种来源必须都在 SQL 的 CASE 里显式出现或落到 ELSE。
	// 漏掉一种的后果是它被归到 ELSE，顺序可能和 Go 不一致。
	for _, kind := range []string{
		membership.SourceKindMembership,
		membership.SourceKindPackage,
		membership.SourceKindLegacy,
	} {
		want := membership.ConsumePriority(kind)
		got, explicit := sqlPriority[kind]
		if !explicit {
			// 落到 ELSE 分支，取 ELSE 的值。
			got = sqlPriority["__else__"]
		}
		if got != want {
			t.Errorf("source_kind %q：SQL 实际用 %d（显式=%v），Go 用 %d",
				kind, got, explicit, want)
		}
	}
}

// 排序必须是完全确定的，否则并发请求会以不同顺序加锁然后死锁。
// 所以 lotOrder 末尾必须有 id 这个唯一的兜底键。
func TestLotOrderIsDeterministic(t *testing.T) {
	if !strings.Contains(lotOrder, "id ASC") {
		t.Error("lotOrder 必须以 id 兜底，否则排序不确定，并发加锁顺序不一致会死锁")
	}
	// 到期时间为 NULL 表示永不过期，必须排在最后。
	// MySQL 里 NULL 在 ASC 排序中排最前，不特殊处理的话
	// 永不过期的批次会被优先消费，而会过期的额度白白浪费掉。
	if !strings.Contains(lotOrder, "expires_at IS NULL") {
		t.Error("lotOrder 必须显式处理 expires_at 为 NULL 的情况")
	}
}

// parseSourceKindCase 从排序 SQL 里解析出 source_kind → 优先级。
// 返回值里额外带一个 __else__ 键表示 ELSE 分支的值。
func parseSourceKindCase(t *testing.T, sql string) map[string]int {
	t.Helper()

	// 只取 CASE source_kind ... END 这一段。
	start := strings.Index(sql, "CASE source_kind")
	if start < 0 {
		t.Fatalf("lotOrder 里找不到 `CASE source_kind`，排序 SQL 的写法变了，请同步更新本测试")
	}
	end := strings.Index(sql[start:], "END")
	if end < 0 {
		t.Fatal("lotOrder 里的 CASE 没有 END")
	}
	segment := sql[start : start+end]

	result := map[string]int{}
	whenRe := regexp.MustCompile(`WHEN\s+'([^']+)'\s+THEN\s+(\d+)`)
	for _, m := range whenRe.FindAllStringSubmatch(segment, -1) {
		n, err := strconv.Atoi(m[2])
		if err != nil {
			t.Fatalf("解析 WHEN %q 的优先级失败: %v", m[1], err)
		}
		result[m[1]] = n
	}
	if len(result) == 0 {
		t.Fatal("没有从 CASE 里解析出任何 WHEN 分支")
	}

	elseRe := regexp.MustCompile(`ELSE\s+(\d+)`)
	if m := elseRe.FindStringSubmatch(segment); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatalf("解析 ELSE 的优先级失败: %v", err)
		}
		result["__else__"] = n
	} else {
		t.Fatal("CASE 必须有 ELSE 分支，否则未知 source_kind 的排序值是 NULL")
	}
	return result
}
