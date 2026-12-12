package initialize

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/model/account"
	"github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/model/feature"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/popup"
	appSearch "github.com/flipped-aurora/gin-vue-admin/server/model/search"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Exercise MySQL's GORM migrator without touching a real database. This catches
// duplicate column definitions and repeated fields in indexes on fresh tables.
func currentModelsForMySQLAudit() []interface{} {
	return []interface{}{
		&system.SysApi{}, &system.SysIgnoreApi{}, &system.SysUser{}, &system.SysBaseMenu{}, &system.JwtBlacklist{}, &system.SysAuthority{}, &system.SysDictionary{}, &system.SysOperationRecord{}, &system.SysAutoCodeHistory{}, &system.SysDictionaryDetail{}, &system.SysBaseMenuParameter{}, &system.SysBaseMenuBtn{}, &system.SysAuthorityBtn{}, &system.SysAutoCodePackage{}, &system.SysExportTemplate{}, &system.Condition{}, &system.JoinTemplate{}, &system.SysParams{}, &system.SysVersion{}, &system.XiaoQu{}, &system.Area{}, &system.District{},
		&example.ExaFile{}, &example.ExaCustomer{}, &example.ExaFileChunk{}, &example.ExaFileUploadAndDownload{}, &example.ExaAttachmentCategory{},
		&account.IdentityLock{}, &audit.AuditEvent{}, &feature.FeatureSwitch{},
		&house.Resource{}, &house.ContactEvent{}, &house.VirtualNumberBinding{}, &house.CallRecord{}, &house.LandlordInvite{},
		&human.WxUser{}, &human.Human{}, &human.LandlordProfile{}, &human.IdentityVerification{},
		&membership.MembershipLevelPackage{}, &membership.MembershipBenefitPackage{}, &membership.MembershipUserLevelPackage{}, &membership.MembershipUserBenefit{}, &membership.MembershipUserBenefitRecord{}, &membership.OfflinePayment{}, &membership.Company{}, &membership.CompanyMember{}, &membership.CompanyJoinRequest{},
		&popup.PopupAd{}, &popup.PopupAdDelivery{}, &appSearch.ResourceIndexSync{}, &appSearch.StatisData{}, &house.Favorite{}, &house.RewardApplication{}, &house.ContactQuotaLog{}, &house.LandlordContactView{}, &house.LandlordContactAction{}, &house.ShareToken{}, &house.BatchUploadRecord{}, &house.DictHouse{}, &house.DictBuilding{}, &house.DictUnit{}, &appSearch.VisitRecord{}, &appSearch.VisitDaily{},
	}
}

func TestCurrentModelsMySQLCreateDDL(t *testing.T) {
	models := currentModelsForMySQLAudit()
	columnPattern := regexp.MustCompile("(?:\\(|,)`([^`]+)`\\s+(?:bigint|int|smallint|tinyint|varchar|longtext|mediumtext|text|datetime|timestamp|decimal|double|float|boolean|json|binary|varbinary)")
	indexPattern := regexp.MustCompile("(?:UNIQUE )?INDEX `([^`]+)` \\(([^)]*)\\)")
	quotedColumn := regexp.MustCompile("`([^`]+)`")
	for _, model := range models {
		t.Run(fmt.Sprintf("%T", model), func(t *testing.T) {
			var output bytes.Buffer
			db, err := gorm.Open(mysql.New(mysql.Config{DSN: "test:test@tcp(127.0.0.1:3306)/test", SkipInitializeWithVersion: true, DefaultStringSize: 191}), &gorm.Config{DryRun: true, DisableAutomaticPing: true, DisableForeignKeyConstraintWhenMigrating: true, Logger: logger.New(log.New(&output, "", 0), logger.Config{LogLevel: logger.Info})})
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Migrator().CreateTable(model); err != nil {
				t.Fatal(err)
			}
			sql := output.String()
			if !strings.Contains(sql, "CREATE TABLE") {
				t.Fatalf("no create statement: %s", sql)
			}
			seen := map[string]bool{}
			for _, match := range columnPattern.FindAllStringSubmatch(sql, -1) {
				if seen[match[1]] {
					t.Errorf("duplicate column %q in %s", match[1], sql)
				}
				seen[match[1]] = true
			}
			for _, idx := range indexPattern.FindAllStringSubmatch(sql, -1) {
				fields := map[string]bool{}
				for _, field := range quotedColumn.FindAllStringSubmatch(idx[2], -1) {
					if fields[field[1]] {
						t.Errorf("duplicate index field %q in %q: %s", field[1], idx[1], sql)
					}
					fields[field[1]] = true
				}
			}
		})
	}
}

// Only runs when explicitly pointed at the disposable audit database.
func TestCurrentModelsMySQLMigrationIntegration(t *testing.T) {
	dsn := os.Getenv("ZHAOFANG_MODEL_AUDIT_DSN")
	if dsn == "" {
		t.Skip("未配置隔离 MySQL 测试库")
	}
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: dsn, DefaultStringSize: 191}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal("隔离数据库连接失败")
	}
	var database string
	if err := db.Raw("SELECT DATABASE()").Scan(&database).Error; err != nil || (database != "codex_model_audit" && database != "codex_model_audit_fresh") {
		t.Fatal("只允许在指定的模型审查隔离库运行")
	}
	for i := 0; i < 2; i++ {
		if err := db.AutoMigrate(currentModelsForMySQLAudit()...); err != nil {
			t.Fatalf("第 %d 次迁移失败: %v", i+1, err)
		}
	}
}
