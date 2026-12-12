package house

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestResubmitRejectedInviteResourceClearsRejection(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:invite-resubmit-rejected?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&house.Resource{}, &house.LandlordInvite{}, &auditModel.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog, oldSearch := global.GVA_DB, global.GVA_LOG, global.Gva_ResourceSearch
	global.GVA_DB, global.GVA_LOG, global.Gva_ResourceSearch = db, zap.NewNop(), nil
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG, global.Gva_ResourceSearch = oldDB, oldLog, oldSearch })

	resource := house.Resource{Xiaoqu: "测试小区", DoorNo: "1-1-101", HouseType: "1室", RentType: "整租", Price: 1800, SourceType: house.ResourceSourceLandlordDirect, LandlordUserID: 9, Status: house.ResourceStatusOffShelf, ApprovalStatus: house.ResourceApprovalRejected, ApprovalRejectReasonCode: house.RejectReasonDuplicate, ApprovalRejectReasonText: "重复房源"}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	invite := house.LandlordInvite{InviteNo: "resubmit-test", ShareTokenHash: "resubmit-hash", ResourceID: resource.ID, InviterUserID: 7, LandlordUserID: 9, Status: house.InviteStatusAuthorized, ExpiresAt: now.Add(time.Hour)}
	if err := db.Create(&invite).Error; err != nil {
		t.Fatal(err)
	}
	service := &LandlordInviteService{}
	if err := service.ResubmitRejectedInviteResource(8, InviteRejectedResubmitRequest{ResourceID: resource.ID, Price: 2000}); err == nil {
		t.Fatal("a different agent must not resubmit the invite resource")
	}
	if err := service.ResubmitRejectedInviteResource(7, InviteRejectedResubmitRequest{ResourceID: resource.ID, DoorNo: "1-1-102", Price: 2000}); err != nil {
		t.Fatal(err)
	}
	var updated house.Resource
	if err := db.First(&updated, resource.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updated.ApprovalStatus != house.ResourceApprovalNone || updated.Status != house.ResourceStatusOffShelf || updated.ApprovalRejectReasonCode != "" || updated.ApprovalRejectReasonText != "" || updated.DoorNo != "1-1-102" || updated.Price != 2000 {
		t.Fatalf("unexpected resubmitted resource: %+v", updated)
	}
}
