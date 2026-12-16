package house

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestQuotaConcurrencyMySQLIntegration(t *testing.T) {
	dsn := os.Getenv("ZHAOFANG_MODEL_AUDIT_DSN")
	if dsn == "" {
		t.Skip("未配置隔离 MySQL 测试库")
	}
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: dsn, DefaultStringSize: 191}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal("隔离数据库连接失败")
	}
	var database string
	if err := db.Raw("SELECT DATABASE()").Scan(&database).Error; err != nil || database != "codex_model_audit" {
		t.Fatal("只允许在指定隔离库执行")
	}
	previousDB, previousLog, previousIndex := global.GVA_DB, global.GVA_LOG, global.Gva_ResourceSearch
	global.GVA_DB, global.GVA_LOG, global.Gva_ResourceSearch = db, zap.NewNop(), nil
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG, global.Gva_ResourceSearch = previousDB, previousLog, previousIndex
	})
	user := system.SysUser{UUID: uuid.New(), Username: "quota-" + uuid.NewString()}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&human.IdentityVerification{UserID: user.ID, IdentityType: human.IdentityTypeAgent, Result: human.IdentityVerified}).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, typ := range []string{membership.EntitlementPublishSlot, membership.EntitlementPromotionSlot} {
		if err := db.Create(&membership.MembershipUserBenefit{UserID: user.ID, EntitlementType: typ, TotalAmount: 2, StartsAt: now.Add(-time.Hour), Status: membership.LotStatusActive}).Error; err != nil {
			t.Fatal(err)
		}
	}
	resources := make([]houseModel.Resource, 8)
	for i := range resources {
		resources[i] = houseModel.Resource{Owner: user.ID, SourceType: houseModel.ResourceSourceAgent, Status: houseModel.ResourceStatusOffShelf, ApprovalStatus: houseModel.ResourceApprovalPassed, UpdatedLastAt: now}
		if err := db.Create(&resources[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	var succeeded atomic.Int64
	for _, r := range resources {
		wg.Add(1)
		go func(id uint) {
			defer wg.Done()
			if (&ResourceService{}).SetState([]uint{id}, houseModel.ResourceStatusOnShelf) == nil {
				succeeded.Add(1)
			}
		}(r.ID)
	}
	wg.Wait()
	var count int64
	if err := db.Model(&houseModel.Resource{}).Where("owner = ? AND status = ?", user.ID, houseModel.ResourceStatusOnShelf).Count(&count).Error; err != nil || count != 2 || succeeded.Load() != 2 {
		t.Fatalf("并发上架: 成功=%d 在架=%d err=%v", succeeded.Load(), count, err)
	}
	var onShelf []houseModel.Resource
	if err := db.Where("owner = ? AND status = ?", user.ID, houseModel.ResourceStatusOnShelf).Find(&onShelf).Error; err != nil {
		t.Fatal(err)
	}
	if err := (&ResourceService{}).SetState([]uint{onShelf[0].ID}, houseModel.ResourceStatusOffShelf); err != nil {
		t.Fatal(err)
	}
	var next houseModel.Resource
	if err := db.Where("owner = ? AND status = ? AND id <> ?", user.ID, houseModel.ResourceStatusOffShelf, onShelf[0].ID).First(&next).Error; err != nil {
		t.Fatal(err)
	}
	if err := (&ResourceService{}).SetState([]uint{next.ID}, houseModel.ResourceStatusOnShelf); err != nil {
		t.Fatalf("下架后的容量未恢复: %v", err)
	}
	if err := db.Model(&houseModel.Resource{}).Where("owner = ?", user.ID).Update("status", houseModel.ResourceStatusOnShelf).Error; err != nil {
		t.Fatal(err)
	}
	succeeded.Store(0)
	for _, r := range resources {
		wg.Add(1)
		go func(id uint) {
			defer wg.Done()
			if (&ResourceService{}).SetPromotion(user.ID, id, true, 0) == nil {
				succeeded.Add(1)
			}
		}(r.ID)
	}
	wg.Wait()
	if err := db.Model(&houseModel.Resource{}).Where("owner = ? AND status = ? AND is_promoted = ?", user.ID, houseModel.ResourceStatusOnShelf, true).Count(&count).Error; err != nil || count != 2 || succeeded.Load() != 2 {
		t.Fatalf("并发推广: 成功=%d 推广=%d err=%v", succeeded.Load(), count, err)
	}
	if db.Migrator().HasTable("entitlement_allocations") {
		t.Fatal(fmt.Errorf("新库意外创建槽位分配表"))
	}
}
