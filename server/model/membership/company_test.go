package membership

import (
	"bytes"
	"log"
	"regexp"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCompanyMySQLCreateTableHasOneDeletedAtColumn(t *testing.T) {
	var output bytes.Buffer
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: "test:test@tcp(127.0.0.1:3306)/test", SkipInitializeWithVersion: true}), &gorm.Config{
		DryRun: true, DisableAutomaticPing: true,
		Logger: logger.New(log.New(&output, "", 0), logger.Config{LogLevel: logger.Info}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrator().CreateTable(&Company{}); err != nil {
		t.Fatal(err)
	}
	sql := output.String()
	if !strings.Contains(sql, "CREATE TABLE `companies`") {
		t.Fatalf("missing MySQL create statement: %s", sql)
	}
	column := regexp.MustCompile("`deleted_at`\\s+datetime")
	if n := len(column.FindAllString(sql, -1)); n != 1 {
		t.Fatalf("expected one deleted_at column, got %d: %s", n, sql)
	}
}

func TestCompanySoftDeleteIsExcludedFromNormalQueries(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:company-soft-delete?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Company{}); err != nil {
		t.Fatal(err)
	}
	company := Company{Name: "测试公司", Status: CompanyActive}
	if err := db.Create(&company).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&company).Error; err != nil {
		t.Fatal(err)
	}
	var visible, all int64
	if err := db.Model(&Company{}).Where("name = ?", company.Name).Count(&visible).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Unscoped().Model(&Company{}).Where("name = ?", company.Name).Count(&all).Error; err != nil {
		t.Fatal(err)
	}
	if visible != 0 || all != 1 {
		t.Fatalf("soft-delete behavior: visible=%d all=%d", visible, all)
	}
}

// R-27：公司停用后不能被选择，但不影响已有成员。
// 判反了的后果是停用公司仍然出现在选择列表里，用户申请加入一家
// 已经不合作的公司，或者反过来——正常公司消失，所有人都加不进去。
func TestCompanyIsSelectable(t *testing.T) {
	if !(Company{Status: CompanyActive}).IsSelectable() {
		t.Error("启用的公司应该可被选择")
	}
	if (Company{Status: CompanyDisabled}).IsSelectable() {
		t.Error("停用的公司不能被选择")
	}
	// 状态为空的公司不能被选择：空状态是数据异常，
	// 放过去会让一条脏数据出现在用户的选择列表里。
	if (Company{}).IsSelectable() {
		t.Error("状态为空的公司不能被选择")
	}
}

// 管理员判断错了的后果分两个方向：
// 判松了让普通成员能审批和移除别人，判紧了让管理员自己什么都做不了。
func TestCompanyMemberIsAdmin(t *testing.T) {
	if !(CompanyMember{Role: CompanyRoleAdmin}).IsAdmin() {
		t.Error("admin 角色应该是管理员")
	}
	if (CompanyMember{Role: CompanyRoleMember}).IsAdmin() {
		t.Error("普通成员不是管理员")
	}
	for _, role := range []string{"", "ADMIN", "owner", "admin "} {
		if (CompanyMember{Role: role}).IsAdmin() {
			t.Errorf("角色 %q 不应该被判为管理员", role)
		}
	}
}

// 已处理过的申请不能再审批：重复审批会建两条成员记录，
// 而 company_members.user_id 上有唯一索引，第二条会插入失败——
// 但那时申请状态已经被改过了，数据就不一致了。
func TestIsJoinRequestFinal(t *testing.T) {
	if !IsJoinRequestFinal(JoinApproved) {
		t.Error("已通过的申请是最终状态")
	}
	if !IsJoinRequestFinal(JoinRejected) {
		t.Error("已拒绝的申请是最终状态")
	}
	// 待审核不是最终状态，否则没有任何申请能被审批。
	if IsJoinRequestFinal(JoinPending) {
		t.Error("待审核不是最终状态")
	}
	if IsJoinRequestFinal("") {
		t.Error("空状态不是最终状态")
	}
}
