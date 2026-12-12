package house

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSetLandlordDirectWechatIsIdempotentAndVisibleInMeta(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:landlord-contact-action?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&houseModel.Resource{}, &houseModel.LandlordInvite{}, &houseModel.LandlordContactAction{}, &auditModel.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })

	resource := houseModel.Resource{SourceType: houseModel.ResourceSourceLandlordDirect, Status: houseModel.ResourceStatusOffShelf, ApprovalStatus: houseModel.ResourceApprovalNone}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	service := &ResourceService{}
	if err := service.SetLandlordDirectWechat(resource.ID, 7, true); err != nil {
		t.Fatal(err)
	}
	if err := service.SetLandlordDirectWechat(resource.ID, 7, true); err != nil {
		t.Fatal(err)
	}

	var actionCount int64
	if err := db.Model(&houseModel.LandlordContactAction{}).Count(&actionCount).Error; err != nil {
		t.Fatal(err)
	}
	if actionCount != 1 {
		t.Fatalf("action rows = %d, want 1", actionCount)
	}
	meta, err := service.LoadLandlordDirectReviewMeta([]uint{resource.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !meta[resource.ID].WechatAdded {
		t.Fatal("wechatAdded = false after marking added")
	}

	if err := service.SetLandlordDirectWechat(resource.ID, 8, false); err != nil {
		t.Fatal(err)
	}
	meta, err = service.LoadLandlordDirectReviewMeta([]uint{resource.ID})
	if err != nil {
		t.Fatal(err)
	}
	if meta[resource.ID].WechatAdded {
		t.Fatal("wechatAdded = true after marking not added")
	}

	var auditCount int64
	if err := db.Model(&auditModel.AuditEvent{}).Count(&auditCount).Error; err != nil {
		t.Fatal(err)
	}
	if auditCount != 2 {
		t.Fatalf("audit rows = %d, want 2", auditCount)
	}
}
