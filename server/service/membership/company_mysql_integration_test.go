package membership

import (
	"os"
	"sync"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	humanModel "github.com/flipped-aurora/gin-vue-admin/server/model/human"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/google/uuid"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCompanyApplicationConcurrencyMySQL(t *testing.T) {
	dsn := os.Getenv("ZHAOFANG_COMPANY_AUDIT_DSN")
	if dsn == "" {
		t.Skip("未配置隔离 MySQL 测试库")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal("隔离数据库连接失败")
	}
	var database string
	if err := db.Raw("SELECT DATABASE()").Scan(&database).Error; err != nil || database != "codex_company_audit" {
		t.Fatal("只允许在指定隔离库运行")
	}
	if err := db.AutoMigrate(&system.SysUser{}, &humanModel.IdentityVerification{}, &model.Company{}, &model.CompanyMember{}, &model.CompanyJoinRequest{}); err != nil {
		t.Fatal(err)
	}
	previous := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previous })
	users := []system.SysUser{{UUID: uuid.New(), Username: uuid.NewString()}, {UUID: uuid.New(), Username: uuid.NewString()}, {UUID: uuid.New(), Username: uuid.NewString()}}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	companies := []model.Company{{Name: uuid.NewString(), Status: model.CompanyActive}, {Name: uuid.NewString(), Status: model.CompanyActive}}
	for i := range companies {
		if err := db.Create(&companies[i]).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.CompanyMember{CompanyID: companies[i].ID, UserID: users[i].ID, Role: model.CompanyRoleAdmin}).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := &CompanyService{}
	var errs [2]error
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, errs[0] = svc.ApplyToCompany(companies[0].ID, users[2].ID, "申请人", "13800000000", "")
	}()
	go func() {
		defer wg.Done()
		<-start
		_, errs[1] = svc.CreateCompanyInvitation(companies[0].ID, users[2].ID, users[0].ID)
	}()
	close(start)
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("申请和邀请应仅有一个成功: %v", errs)
	}
	var first model.CompanyJoinRequest
	if err := db.Where("company_id = ? AND user_id = ?", companies[0].ID, users[2].ID).First(&first).Error; err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&model.CompanyJoinRequest{}).Where("company_id = ? AND user_id = ?", companies[0].ID, users[2].ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("重复申请: count=%d err=%v", count, err)
	}
	second, err := svc.ApplyToCompany(companies[1].ID, users[2].ID, "申请人", "13800000000", "")
	if err != nil {
		t.Fatal(err)
	}
	start = make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		errs[0] = svc.ReviewCompanyInvitation(first.ID, users[0].ID, true, "")
	}()
	go func() {
		defer wg.Done()
		<-start
		errs[1] = svc.ReviewCompanyInvitation(second.ID, users[1].ID, true, "")
	}()
	close(start)
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("并发审核应仅有一个成功: %v", errs)
	}
	if err := db.Model(&model.CompanyMember{}).Where("user_id = ?", users[2].ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("成员数量错误: count=%d err=%v", count, err)
	}
	if err := db.Model(&model.CompanyJoinRequest{}).Where("id IN ? AND status = ?", []uint{first.ID, second.ID}, model.JoinApproved).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("审核状态错误: count=%d err=%v", count, err)
	}
}
