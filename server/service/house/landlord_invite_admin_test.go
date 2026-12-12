package house

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	humanModel "github.com/flipped-aurora/gin-vue-admin/server/model/human"
	systemModel "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAdminInviteListFieldsAndFilters(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:invite-admin-details?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&auditModel.LandlordInvite{}, &auditModel.Resource{}, &humanModel.WxUser{}, &humanModel.IdentityVerification{}, &systemModel.SysUser{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })

	inviter := systemModel.SysUser{Phone: "13800000001", WxNickName: "邀约经纪人"}
	if err := db.Create(&inviter).Error; err != nil {
		t.Fatal(err)
	}
	landlord := humanModel.WxUser{Mobile: "13900000002", Nickname: "房东昵称"}
	if err := db.Create(&landlord).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&humanModel.IdentityVerification{UserID: landlord.ID, IdentityType: humanModel.IdentityTypeLandlord, Result: humanModel.IdentityVerified, RealName: "张三"}).Error; err != nil {
		t.Fatal(err)
	}
	resource := auditModel.Resource{Xiaoqu: "测试小区", DoorNo: "3-1-801", RentType: "整租", LandlordUserID: landlord.ID, SourceType: auditModel.ResourceSourceLandlordDirect}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	invite := auditModel.LandlordInvite{InviteNo: "admin-authorized", ResourceID: resource.ID, InviterUserID: inviter.ID, LandlordUserID: landlord.ID, Status: auditModel.InviteStatusAuthorized, AuthorizedPhone: "13900000002", ShareTokenHash: "hash-authorized", AuthorizedAt: &now, ExpiresAt: now.Add(time.Hour)}
	if err := db.Create(&invite).Error; err != nil {
		t.Fatal(err)
	}
	draft := auditModel.Resource{Xiaoqu: "草稿小区", DoorNo: "2-2-502", RentType: "合租"}
	draftJSON, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	pending := auditModel.LandlordInvite{InviteNo: "admin-pending", InviterUserID: inviter.ID, Status: auditModel.InviteStatusPendingAuth, DraftResource: string(draftJSON), ShareTokenHash: "hash-pending", ExpiresAt: now.Add(time.Hour)}
	if err := db.Create(&pending).Error; err != nil {
		t.Fatal(err)
	}

	service := &LandlordInviteService{}
	items, total, err := service.AdminList(InviteAdminQuery{Status: auditModel.InviteStatusAuthorized, Xiaoqu: "测试", DoorNo: "801", AuthorizedPhone: "900000", InviterPhone: "800000", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("authorized filtered results = (%d, %d), want (1, 1)", total, len(items))
	}
	adminItems, err := service.BuildAdminItems(items)
	if err != nil {
		t.Fatal(err)
	}
	got := adminItems[0]
	if got.Xiaoqu != "测试小区" || got.DoorNo != "3-1-801" || got.RentType != "整租" || got.LandlordName != "张三" || got.AuthorizedPhone != "13900000002" || got.InviterName != "邀约经纪人" || got.InviterPhone != "13800000001" {
		t.Fatalf("unexpected invite projection: %+v", got)
	}

	pendingItems, pendingTotal, err := service.AdminList(InviteAdminQuery{Xiaoqu: "草稿", DoorNo: "502", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if pendingTotal != 1 || len(pendingItems) != 1 || pendingItems[0].DraftResource == "" {
		t.Fatalf("draft filters returned (%d, %d), want one pending invite", pendingTotal, len(pendingItems))
	}
	pendingProjection, err := service.BuildAdminItems(pendingItems)
	if err != nil {
		t.Fatal(err)
	}
	if pendingProjection[0].Xiaoqu != "草稿小区" || pendingProjection[0].DoorNo != "2-2-502" || pendingProjection[0].RentType != "合租" {
		t.Fatalf("unexpected pending draft projection: %+v", pendingProjection[0])
	}
}
