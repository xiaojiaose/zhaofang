package center

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/flipped-aurora/gin-vue-admin/server/model/account"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/songzhibin97/gkit/cache/local_cache"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInviteHTTPFlowCreatesResourceOnlyOnAuthorization(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:invite-http-flow?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &system.XiaoQu{}, &human.IdentityVerification{}, &human.WxUser{}, &human.LandlordProfile{}, &account.IdentityLock{}, &system.JwtBlacklist{}, &house.Resource{}, &house.LandlordInvite{}, &membership.Company{}, &membership.CompanyMember{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog, oldResolve := global.GVA_DB, global.GVA_LOG, resolveLandlordWxIdentity
	oldConfig, oldCache := global.GVA_CONFIG, global.BlackCache
	global.GVA_DB, global.GVA_LOG, global.BlackCache = db, zap.NewNop(), local_cache.NewCache()
	global.GVA_CONFIG.System.UseMultipoint = false
	global.GVA_CONFIG.JWT.SigningKey = "test-only-key"
	global.GVA_CONFIG.JWT.ExpiresTime = "1d"
	global.GVA_CONFIG.JWT.BufferTime = "1h"
	resolveLandlordWxIdentity = func(_, _ string) (string, string, error) { return "owner-openid", "13800000000", nil }
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG, resolveLandlordWxIdentity = oldDB, oldLog, oldResolve
		global.GVA_CONFIG, global.BlackCache = oldConfig, oldCache
	})
	user := system.SysUser{UUID: uuid.New(), Username: "invite-http-agent", NickName: "系统昵称", WxNickName: "微信昵称", CanInviteLandlord: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	company := membership.Company{Name: "测试公司"}
	if err := db.Create(&company).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&membership.CompanyMember{UserID: user.ID, CompanyID: company.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&human.IdentityVerification{UserID: user.ID, IdentityType: human.IdentityTypeAgent, Result: human.IdentityVerified}).Error; err != nil {
		t.Fatal(err)
	}
	xq := system.XiaoQu{Name: "测试小区"}
	if err := db.Create(&xq).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	agentAuth := func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: user.ID, Type: utils.ClaimTypeAgent}})
		c.Next()
	}
	api := &LandlordInviteApi{}
	r.POST("/create", agentAuth, api.Create)
	r.GET("/public", api.Public)
	r.POST("/phone", api.PhoneAuth)
	r.POST("/authorize", middleware.JWTAuth(), middleware.LandlordAuth(), api.Authorize)
	call := func(method, path, body, token string) map[string]json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("x-token", token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var out map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("invalid response: %s", w.Body.String())
		}
		if string(out["code"]) != "0" {
			t.Fatalf("request %s failed: %s", path, w.Body.String())
		}
		return out
	}
	created := call(http.MethodPost, "/create", fmt.Sprintf(`{"xiaoquId":%d,"doorNo":"1-2-3","houseType":"2居","price":1200,"promiseAccepted":true}`, xq.ID), "")
	var data struct {
		InviteID   uint   `json:"inviteId"`
		ShareToken string `json:"shareToken"`
		ResourceID *uint  `json:"resourceId"`
	}
	if err := json.Unmarshal(created["data"], &data); err != nil || data.InviteID == 0 || data.ShareToken == "" || data.ResourceID != nil {
		t.Fatalf("unexpected create response: %s %v", created["data"], err)
	}
	var count int64
	if err := db.Model(&house.Resource{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("房东授权前创建了房源: %d %v", count, err)
	}
	public := call(http.MethodGet, "/public?token="+data.ShareToken, "", "")
	var publicData struct {
		Resource       map[string]json.RawMessage `json:"resource"`
		CanAuthorize   bool                       `json:"canAuthorize"`
		InviterName    string                     `json:"inviterName"`
		InviterCompany string                     `json:"inviterCompany"`
	}
	if err := json.Unmarshal(public["data"], &publicData); err != nil || !publicData.CanAuthorize || string(publicData.Resource["price"]) != "1200" || publicData.Resource["id"] != nil {
		t.Fatalf("unexpected public response: %s %v", public["data"], err)
	}
	if publicData.InviterName != user.Username || publicData.InviterCompany != company.Name {
		t.Fatalf("unexpected inviter identity: %s, %s", publicData.InviterName, publicData.InviterCompany)
	}
	phone := call(http.MethodPost, "/phone", fmt.Sprintf(`{"shareToken":%q,"openidCode":"code1","mobileCode":"code2"}`, data.ShareToken), "")
	var phoneData struct {
		MaskedPhone string `json:"maskedPhone"`
		Token       string `json:"token"`
	}
	if err := json.Unmarshal(phone["data"], &phoneData); err != nil || phoneData.MaskedPhone != "138****0000" || phoneData.Token == "" {
		t.Fatalf("unexpected phone response: %s %v", phone["data"], err)
	}
	var pending house.LandlordInvite
	if err := db.First(&pending, data.InviteID).Error; err != nil || pending.Status != house.InviteStatusPendingAuth || pending.ResourceID != 0 {
		t.Fatalf("手机号授权不应发布房源: %+v %v", pending, err)
	}
	if err := db.Model(&house.Resource{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("手机号授权创建了房源: %d %v", count, err)
	}
	authorized := call(http.MethodPost, "/authorize", fmt.Sprintf(`{"shareToken":%q,"promiseAccepted":true}`, data.ShareToken), phoneData.Token)
	var authData struct {
		Result struct {
			ResourceID uint `json:"resourceId"`
		} `json:"result"`
	}
	if err := json.Unmarshal(authorized["data"], &authData); err != nil || authData.Result.ResourceID == 0 {
		t.Fatalf("unexpected authorize response: %s %v", authorized["data"], err)
	}
	var resource house.Resource
	if err := db.First(&resource, authData.Result.ResourceID).Error; err != nil || resource.SourceType != house.ResourceSourceLandlordDirect || resource.Owner != 0 || resource.Price != 1200 {
		t.Fatalf("房源错误: %+v %v", resource, err)
	}
	var invite house.LandlordInvite
	if err := db.First(&invite, data.InviteID).Error; err != nil || invite.ResourceID != resource.ID || invite.Status != house.InviteStatusAuthorized {
		t.Fatalf("邀约未关联房源: %+v %v", invite, err)
	}
}
