package house

import (
	"encoding/json"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInviteDraftRequiresQualificationAndRemainsPrivate(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:invite-draft?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &system.XiaoQu{}, &human.IdentityVerification{}, &houseModel.Resource{}, &houseModel.LandlordInvite{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })
	user := system.SysUser{UUID: uuid.New(), Username: "invite-agent"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	xq := system.XiaoQu{Name: "测试小区"}
	if err := db.Create(&xq).Error; err != nil {
		t.Fatal(err)
	}
	req := InviteDraftRequest{XiaoquID: xq.ID, DoorNo: "1-2-3", HouseType: "2居", Price: 1200, PromiseAccepted: true}
	service := &LandlordInviteService{}
	if _, _, err := service.CreateDraftInvite(user.ID, req); err == nil {
		t.Fatal("unqualified user was allowed")
	}
	if err := db.Model(&user).Update("can_invite_landlord", true).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.CreateDraftInvite(user.ID, req); err == nil {
		t.Fatal("unverified user was allowed")
	}
	if err := db.Create(&human.IdentityVerification{UserID: user.ID, IdentityType: human.IdentityTypeAgent, Result: human.IdentityVerified}).Error; err != nil {
		t.Fatal(err)
	}
	invite, token, err := service.CreateDraftInvite(user.ID, req)
	if err != nil || token == "" {
		t.Fatalf("create invite: %v", err)
	}
	var count int64
	if err := db.Model(&houseModel.Resource{}).Count(&count).Error; err != nil || count != 0 || invite.ResourceID != 0 {
		t.Fatalf("创建邀约不应创建房源: count=%d invite=%+v err=%v", count, invite, err)
	}
	var draft houseModel.Resource
	if err := json.Unmarshal([]byte(invite.DraftResource), &draft); err != nil || draft.XiaoquId != xq.ID || draft.Price != 1200 || invite.AgentPromiseAt == nil {
		t.Fatalf("邀约信息不完整: %+v %v", draft, err)
	}
	second, _, err := service.Reinvite(user.ID, invite.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	third, _, err := service.Reinvite(user.ID, invite.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if second.InviteGroupID != invite.ID || third.InviteGroupID != invite.ID {
		t.Fatal("重新发起未关联同一邀约组")
	}
	var pending int64
	if err := db.Model(&houseModel.LandlordInvite{}).Where("invite_group_id = ? AND status = ?", invite.ID, houseModel.InviteStatusPendingAuth).Count(&pending).Error; err != nil || pending != 1 {
		t.Fatalf("有效邀约数量错误: %d %v", pending, err)
	}
}
