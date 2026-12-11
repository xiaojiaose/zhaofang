package membership

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	accountModel "github.com/flipped-aurora/gin-vue-admin/server/model/account"
	humanModel "github.com/flipped-aurora/gin-vue-admin/server/model/human"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCompanyDirectAddMember(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:company-direct-add?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &accountModel.IdentityLock{}, &humanModel.IdentityVerification{}, &model.Company{}, &model.CompanyMember{}, &model.CompanyJoinRequest{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })

	users := []system.SysUser{
		{UUID: uuid.New(), Username: "direct-admin", Phone: "13800000001", AuthorityId: 555},
		{UUID: uuid.New(), Username: "direct-agent", Phone: "13800000002", AuthorityId: 555},
		{UUID: uuid.New(), Username: "direct-other", Phone: "13800000003", AuthorityId: 555},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	company := model.Company{Name: "直接添加测试公司", OwnerUserID: users[0].ID, Status: model.CompanyActive}
	if err := (&CompanyService{}).SaveCompany(&company); err != nil {
		t.Fatal(err)
	}

	service := &CompanyService{}
	if err := service.DirectAddMember(company.ID, users[1].ID, users[0].ID); err != nil {
		t.Fatal(err)
	}
	var member model.CompanyMember
	if err := db.Where("company_id = ? AND user_id = ?", company.ID, users[1].ID).First(&member).Error; err != nil || member.Role != model.CompanyRoleMember {
		t.Fatalf("direct member was not created: %+v, %v", member, err)
	}
	var requests int64
	if err := db.Model(&model.CompanyJoinRequest{}).Where("user_id = ?", users[1].ID).Count(&requests).Error; err != nil || requests != 0 {
		t.Fatalf("direct add must not create pending request: count=%d err=%v", requests, err)
	}
	if err := service.DirectAddMember(company.ID, users[1].ID, users[0].ID); err == nil {
		t.Fatal("duplicate direct add should fail")
	}
	if err := service.DirectAddMember(company.ID, users[2].ID, users[1].ID); err == nil {
		t.Fatal("non-admin should not directly add a member")
	}
}
