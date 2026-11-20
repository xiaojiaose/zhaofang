package house

import (
	"encoding/json"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common"
	h "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	appSearch "github.com/flipped-aurora/gin-vue-admin/server/search"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"testing"
	"time"
)

func TestLandlordEditKeepsStatusAndAudits(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:landlord-edit-fix?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&h.Resource{}, &h.LandlordInvite{}, &auditModel.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldIndex, oldLog := global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG
	fake := &fakeIndexSearcher{}
	global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = db, appSearch.NewResource(fake, "test"), zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = oldDB, oldIndex, oldLog })
	resource := h.Resource{SourceType: h.ResourceSourceLandlordDirect, LandlordUserID: 22, Status: h.ResourceStatusOnShelf, ApprovalStatus: h.ResourceApprovalPassed, Price: 1000}
	if err = db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	if err = (&LandlordResourceService{}).EditResource(23, LandlordEditRequest{ID: resource.ID, Price: 1500}); err == nil {
		t.Fatal("another landlord could edit")
	}
	if err = (&LandlordResourceService{}).EditResource(22, LandlordEditRequest{ID: resource.ID, Price: 1500}); err != nil {
		t.Fatal(err)
	}
	if err = db.First(&resource, resource.ID).Error; err != nil {
		t.Fatal(err)
	}
	if resource.Status != h.ResourceStatusOnShelf || resource.ApprovalStatus != h.ResourceApprovalPassed || resource.Price != 1500 || fake.adds != 1 {
		t.Fatalf("unexpected edit: %+v", resource)
	}
	var count int64
	if err = db.Model(&auditModel.AuditEvent{}).Where("event_type = ? AND operator_id = ?", auditModel.EventResourceEdited, 22).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("missing audit %d %v", count, err)
	}
}
func TestPublishRequiresVerifiedAgent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:publish-id-fix?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&human.IdentityVerification{}); err != nil {
		t.Fatal(err)
	}
	old := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = old })
	svc := &ResourceService{}
	if err = svc.ensureIdentityVerified(1); err == nil {
		t.Fatal("unverified allowed")
	}
	if err = db.Create(&human.IdentityVerification{UserID: 1, IdentityType: human.IdentityTypeAgent, Result: human.IdentityVerified}).Error; err != nil {
		t.Fatal(err)
	}
	if err = svc.ensureIdentityVerified(1); err != nil {
		t.Fatal(err)
	}
}
func TestAuthorizationImagesBoundToInviteAndSnapshot(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:invite-image-fix?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&h.Resource{}, &h.LandlordInvite{}, &human.LandlordProfile{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })
	draft, err := json.Marshal(h.Resource{Price: 1200})
	if err != nil {
		t.Fatal(err)
	}
	invite := h.LandlordInvite{DraftResource: string(draft), Status: h.InviteStatusPendingAuth, ExpiresAt: time.Now().Add(time.Hour), InviteNo: "image-test", ShareTokenHash: "image-test"}
	if err = db.Create(&invite).Error; err != nil {
		t.Fatal(err)
	}
	if err = (&LandlordInviteService{}).RecordUploadedImage(invite.ID, "/mine.jpg"); err != nil {
		t.Fatal(err)
	}
	req := AuthorizeRequest{PromiseAccepted: true, Mobile: "13800000000", Attachments: common.AttachmentMap{"house": {{Url: "/other.jpg"}}}}
	svc := &LandlordAuthorizationService{}
	if _, err = svc.commit(&invite, &human.WxUser{GVA_MODEL: global.GVA_MODEL{ID: 7}}, req, time.Now()); err == nil {
		t.Fatal("foreign image accepted")
	}
	var before int64
	if err = db.Model(&h.Resource{}).Count(&before).Error; err != nil || before != 0 {
		t.Fatalf("授权失败不应创建房源: %d %v", before, err)
	}
	req.Attachments["house"][0].Url = "/mine.jpg"
	result, err := svc.commit(&invite, &human.WxUser{GVA_MODEL: global.GVA_MODEL{ID: 7}}, req, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = db.First(&invite, invite.ID).Error; err != nil {
		t.Fatal(err)
	}
	var resource h.Resource
	if err = db.First(&resource, result.ResourceID).Error; err != nil {
		t.Fatal(err)
	}
	if invite.ResourceID != result.ResourceID || invite.AuthorizationResourceSnapshot == "" || resource.Attachments["house"][0].Url != "/mine.jpg" || resource.Status != h.ResourceStatusOffShelf || resource.SourceType != h.ResourceSourceLandlordDirect || resource.LandlordUserID != 7 {
		t.Fatalf("missing image or snapshot: %+v", resource)
	}
	if _, err = svc.commit(&invite, &human.WxUser{GVA_MODEL: global.GVA_MODEL{ID: 7}}, req, time.Now()); err == nil {
		t.Fatal("重复授权不应成功")
	}
	var count int64
	if err = db.Model(&h.Resource{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("重复提交生成多条房源: %d %v", count, err)
	}
}
