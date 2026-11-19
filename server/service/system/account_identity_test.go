package system

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/account"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	humanService "github.com/flipped-aurora/gin-vue-admin/server/service/human"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAccountIdentityConflictOnCreateAndEdit(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:account-conflicts?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&account.IdentityLock{}, &model.SysUser{}, &human.WxUser{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })
	landlord := human.WxUser{Mobile: "13000000001", Openid: "landlord-openid"}
	if err = db.Create(&landlord).Error; err != nil {
		t.Fatal(err)
	}
	svc := &UserService{}
	if _, err = svc.Register(model.SysUser{Username: "conflicting", Phone: landlord.Mobile, Password: "test"}); err == nil {
		t.Fatal("agent registration ignored landlord phone")
	}
	if _, err = svc.Register(model.SysUser{Username: "conflicting-openid", Phone: "13000000002", Openid: landlord.Openid, Password: "test"}); err == nil {
		t.Fatal("agent registration ignored landlord openid")
	}
	agent := model.SysUser{UUID: uuid.New(), Username: "valid-agent", Phone: "13000000003", Openid: "agent-openid", Enable: 1, PublishQuotaTotal: 20}
	if err = db.Create(&agent).Error; err != nil {
		t.Fatal(err)
	}
	change := agent
	change.Phone = landlord.Mobile
	if err = svc.SetUserInfo(change); err == nil {
		t.Fatal("admin change ignored landlord phone")
	}
	if err = svc.SetSelfInfo(model.SysUser{GVA_MODEL: global.GVA_MODEL{ID: agent.ID}, Phone: landlord.Mobile}); err == nil {
		t.Fatal("self change ignored landlord phone")
	}
	change = agent
	change.Openid = landlord.Openid
	if err = svc.SetUserInfo(change); err == nil {
		t.Fatal("admin change ignored landlord openid")
	}
	if _, err = (&humanService.LandlordAccountService{}).EnsureLandlord("new-openid", agent.Phone, "", "", 0); err == nil {
		t.Fatal("landlord registration ignored agent phone")
	}
	if _, err = (&humanService.LandlordAccountService{}).EnsureLandlord(agent.Openid, "13000000004", "", "", 0); err == nil {
		t.Fatal("landlord registration ignored agent openid")
	}
	if err = db.First(&agent, agent.ID).Error; err != nil || agent.Phone != "13000000003" {
		t.Fatal("failed edit modified agent")
	}
}
