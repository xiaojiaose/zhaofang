package initialize

import (
	"os"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newBenefitRenameTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestRenameBenefitTablesPreservesDataAndIsRepeatable(t *testing.T) {
	db := newBenefitRenameTestDB(t)
	for _, name := range []string{"entitlement_packages", "entitlement_lots", "entitlement_ledgers"} {
		if err := db.Exec("CREATE TABLE " + name + " (id INTEGER PRIMARY KEY, value TEXT)").Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO "+name+" (id, value) VALUES (?, ?)", 42, name).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := renameBenefitTables(db); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range [][2]string{{"entitlement_packages", "membership_benefit_packages"}, {"entitlement_lots", "membership_user_benefits"}, {"entitlement_ledgers", "membership_user_benefit_records"}} {
		if db.Migrator().HasTable(pair[0]) || !db.Migrator().HasTable(pair[1]) {
			t.Fatalf("rename failed: %v", pair)
		}
		var value string
		if err := db.Table(pair[1]).Select("value").Where("id = ?", 42).Scan(&value).Error; err != nil || value != pair[0] {
			t.Fatalf("data changed in %s: %q %v", pair[1], value, err)
		}
	}
}

func TestRenameBenefitTablesFromIntermediateNames(t *testing.T) {
	db := newBenefitRenameTestDB(t)
	for _, pair := range [][2]string{{"benefit_packages", "membership_benefit_packages"}, {"user_benefit_batches", "membership_user_benefits"}, {"benefit_records", "membership_user_benefit_records"}} {
		if err := db.Exec("CREATE TABLE " + pair[0] + " (id INTEGER PRIMARY KEY, value TEXT)").Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO "+pair[0]+" (id, value) VALUES (?, ?)", 42, pair[0]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := renameBenefitTables(db); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"benefit_packages", "membership_benefit_packages"}, {"user_benefit_batches", "membership_user_benefits"}, {"benefit_records", "membership_user_benefit_records"}} {
		var value string
		if db.Migrator().HasTable(pair[0]) || db.Table(pair[1]).Select("value").Where("id = ?", 42).Scan(&value).Error != nil || value != pair[0] {
			t.Fatalf("rename or data preservation failed: %v, value %q", pair, value)
		}
	}
}

func TestRenameCurrentMembershipTables(t *testing.T) {
	db := newBenefitRenameTestDB(t)
	pairs := [][2]string{{"user_memberships", "membership_user_plans"}, {"user_memberships_info", "membership_user_benefits"}, {"membership_benefit_records", "membership_user_benefit_records"}}
	for _, pair := range pairs {
		if err := db.Exec("CREATE TABLE " + pair[0] + " (id INTEGER PRIMARY KEY, value TEXT)").Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO "+pair[0]+" (id, value) VALUES (?, ?)", 42, pair[0]).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := renameBenefitTables(db); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range pairs {
		var value string
		if db.Migrator().HasTable(pair[0]) || db.Table(pair[1]).Select("value").Where("id = ?", 42).Scan(&value).Error != nil || value != pair[0] {
			t.Fatalf("表改名或数据保留失败：%v，值 %q", pair, value)
		}
	}
}

func TestRenameMembershipPlanConflictStopsAllRenames(t *testing.T) {
	db := newBenefitRenameTestDB(t)
	for _, name := range []string{"user_memberships_info", "user_memberships", "membership_user_plans"} {
		if err := db.Exec("CREATE TABLE " + name + " (id INTEGER PRIMARY KEY)").Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := renameBenefitTables(db); err == nil {
		t.Fatal("新旧会员表同时存在时应报错")
	}
	if !db.Migrator().HasTable("user_memberships_info") || db.Migrator().HasTable("membership_user_benefits") {
		t.Fatal("冲突检查应在任何改名之前执行")
	}
}

func TestRenameBenefitTablesRejectsHistoricalNameConflict(t *testing.T) {
	db := newBenefitRenameTestDB(t)
	for _, name := range []string{"entitlement_packages", "entitlement_lots", "user_benefit_batches"} {
		if err := db.Exec("CREATE TABLE " + name + " (id INTEGER PRIMARY KEY)").Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := renameBenefitTables(db); err == nil {
		t.Fatal("expected conflict error")
	}
	if !db.Migrator().HasTable("entitlement_packages") || db.Migrator().HasTable("membership_benefit_packages") {
		t.Fatal("preflight conflict changed another table")
	}
}

func TestRenameBenefitTablesRejectsConflictBeforeAnyRename(t *testing.T) {
	db := newBenefitRenameTestDB(t)
	for _, name := range []string{"entitlement_packages", "entitlement_lots", "entitlement_ledgers", "membership_user_benefit_records"} {
		if err := db.Exec("CREATE TABLE " + name + " (id INTEGER PRIMARY KEY)").Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := renameBenefitTables(db); err == nil {
		t.Fatal("expected conflict error")
	}
	if !db.Migrator().HasTable("entitlement_packages") || db.Migrator().HasTable("membership_benefit_packages") {
		t.Fatal("preflight conflict changed another table")
	}
}

func TestRenameBenefitTablesResumesPartialRename(t *testing.T) {
	db := newBenefitRenameTestDB(t)
	for _, name := range []string{"membership_benefit_packages", "membership_user_benefit_batches", "entitlement_ledgers"} {
		if err := db.Exec("CREATE TABLE " + name + " (id INTEGER PRIMARY KEY)").Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := renameBenefitTables(db); err != nil {
		t.Fatal(err)
	}
	if !db.Migrator().HasTable("membership_user_benefits") || !db.Migrator().HasTable("membership_user_benefit_records") {
		t.Fatal("partial rename did not resume")
	}
}

func TestRenameBenefitTablesMySQLIntegration(t *testing.T) {
	dsn := os.Getenv("ZHAOFANG_BENEFIT_RENAME_DSN")
	if dsn == "" {
		t.Skip("未配置隔离 MySQL 测试库")
	}
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: dsn, DefaultStringSize: 191}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal("隔离数据库连接失败")
	}
	var database string
	if err := db.Raw("SELECT DATABASE()").Scan(&database).Error; err != nil || database != "codex_benefit_rename_audit" {
		t.Fatal("只允许在指定隔离库执行")
	}
	sources := []string{"entitlement_packages", "entitlement_lots", "entitlement_ledgers", "user_memberships"}
	if os.Getenv("ZHAOFANG_BENEFIT_RENAME_INTERMEDIATE") == "1" {
		sources = []string{"benefit_packages", "user_benefit_batches", "benefit_records", "user_memberships"}
	} else if os.Getenv("ZHAOFANG_BENEFIT_RENAME_INTERMEDIATE") == "2" {
		sources = []string{"benefit_packages", "user_memberships_info", "membership_benefit_records", "user_memberships"}
	}
	for _, table := range sources {
		if err := db.Exec("CREATE TABLE " + table + " (id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY, audit_value VARCHAR(64)) ENGINE=InnoDB").Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO "+table+" (id,audit_value) VALUES (?,?)", 42, table).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := renameBenefitTables(db); err != nil {
		t.Fatal(err)
	}
	if err := renameBenefitTables(db); err != nil {
		t.Fatal(err)
	}
	for i, target := range []string{"membership_benefit_packages", "membership_user_benefits", "membership_user_benefit_records", "membership_user_plans"} {
		var value string
		if err := db.Table(target).Select("audit_value").Where("id = ?", 42).Scan(&value).Error; err != nil || value != sources[i] {
			t.Fatalf("改名后数据错误 %s: %q %v", target, value, err)
		}
	}
	if err := db.AutoMigrate(&membership.MembershipBenefitPackage{}, &membership.MembershipUserBenefit{}, &membership.MembershipUserBenefitRecord{}, &membership.MembershipUserPlan{}); err != nil {
		t.Fatalf("重命名后自动迁移失败: %v", err)
	}
	for _, source := range sources {
		if db.Migrator().HasTable(source) {
			t.Fatal("旧表被重新创建", source)
		}
	}
}
