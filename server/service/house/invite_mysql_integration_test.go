package house

import (
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInviteReissueAndAuthorizationMySQL(t *testing.T) {
	dsn := os.Getenv("ZHAOFANG_INVITE_AUDIT_DSN")
	if dsn == "" {
		t.Skip("未配置隔离 MySQL 测试库")
	}
	db, err := gorm.Open(mysql.New(mysql.Config{DSN: dsn, DefaultStringSize: 191}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal("隔离数据库连接失败")
	}
	var database string
	if err := db.Raw("SELECT DATABASE()").Scan(&database).Error; err != nil || database != "codex_invite_audit" {
		t.Fatal("只允许在指定隔离库运行")
	}
	if err := db.AutoMigrate(&system.SysUser{}, &system.XiaoQu{}, &human.IdentityVerification{}, &house.Resource{}, &house.LandlordInvite{}, &human.LandlordProfile{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })
	user := system.SysUser{UUID: uuid.New(), Username: "invite-mysql", CanInviteLandlord: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&human.IdentityVerification{UserID: user.ID, IdentityType: human.IdentityTypeAgent, Result: human.IdentityVerified}).Error; err != nil {
		t.Fatal(err)
	}
	xq := system.XiaoQu{Name: "测试小区"}
	if err := db.Create(&xq).Error; err != nil {
		t.Fatal(err)
	}
	inviter := &LandlordInviteService{}
	invite, _, err := inviter.CreateDraftInvite(user.ID, InviteDraftRequest{XiaoquID: xq.ID, DoorNo: "1-2-3", HouseType: "2居", Price: 1200, PromiseAccepted: true})
	if err != nil {
		t.Fatal(err)
	}
	var uploadErrors [2]error
	var uploadWG sync.WaitGroup
	for i, url := range []string{"/one.jpg", "/two.jpg"} {
		uploadWG.Add(1)
		go func(i int, url string) {
			defer uploadWG.Done()
			uploadErrors[i] = inviter.RecordUploadedImage(invite.ID, url)
		}(i, url)
	}
	uploadWG.Wait()
	if uploadErrors[0] != nil || uploadErrors[1] != nil {
		t.Fatalf("并发记录图片失败: %v", uploadErrors)
	}
	var updated house.LandlordInvite
	if err := db.First(&updated, invite.ID).Error; err != nil {
		t.Fatal(err)
	}
	var uploaded []string
	if err := json.Unmarshal([]byte(updated.UploadedImages), &uploaded); err != nil || len(uploaded) != 2 {
		t.Fatalf("并发上传记录丢失: %q %v", updated.UploadedImages, err)
	}
	start := make(chan struct{})
	var authorizeErr, reinviteErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, authorizeErr = (&LandlordAuthorizationService{}).commit(invite, &human.WxUser{GVA_MODEL: global.GVA_MODEL{ID: 7}}, AuthorizeRequest{PromiseAccepted: true, Mobile: "13800000000"}, time.Now())
	}()
	go func() { defer wg.Done(); <-start; _, _, reinviteErr = inviter.Reinvite(user.ID, invite.ID, true) }()
	close(start)
	wg.Wait()
	if (authorizeErr == nil) == (reinviteErr == nil) {
		t.Fatalf("授权和重新发起应只有一个成功: authorize=%v reinvite=%v", authorizeErr, reinviteErr)
	}
	var count int64
	if err := db.Model(&house.Resource{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if authorizeErr == nil && count != 1 || reinviteErr == nil && count != 0 {
		t.Fatalf("房源数量不符合结果: %d", count)
	}
	var pending, authorized int64
	if err := db.Model(&house.LandlordInvite{}).Where("invite_group_id = ? AND status = ?", invite.ID, house.InviteStatusPendingAuth).Count(&pending).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&house.LandlordInvite{}).Where("invite_group_id = ? AND status = ?", invite.ID, house.InviteStatusAuthorized).Count(&authorized).Error; err != nil {
		t.Fatal(err)
	}
	if pending+authorized != 1 {
		t.Fatalf("存在多个有效状态: pending=%d authorized=%d", pending, authorized)
	}
}
