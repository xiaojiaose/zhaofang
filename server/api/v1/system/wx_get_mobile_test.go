package system

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/flipped-aurora/gin-vue-admin/server/model/account"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	request "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/songzhibin97/gkit/cache/local_cache"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestGetMobileSupportsExistingRolesAndPhoneFallback(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:wx-get-mobile-roles?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&model.SysUser{}, &human.WxUser{}, &account.IdentityLock{}, &model.JwtBlacklist{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog, oldConfig, oldBlack := global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG, global.BlackCache
	oldSession, oldInfo, oldPhone := resolveWxMobileSession, decodeWxMobileUserInfo, resolveWxMobilePhone
	global.GVA_DB, global.GVA_LOG, global.BlackCache = db, zap.NewNop(), local_cache.NewCache()
	global.GVA_CONFIG.JWT.SigningKey = "test-only-key"
	global.GVA_CONFIG.JWT.ExpiresTime = "1d"
	global.GVA_CONFIG.JWT.BufferTime = "1h"
	global.GVA_CONFIG.System.UseMultipoint = false
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG, global.BlackCache = oldDB, oldLog, oldConfig, oldBlack
		resolveWxMobileSession, decodeWxMobileUserInfo, resolveWxMobilePhone = oldSession, oldInfo, oldPhone
	})
	agent := model.SysUser{UUID: uuid.New(), Username: "wx-fast-agent", Phone: "13000000001", Openid: "agent-openid", Enable: 1}
	unboundAgent := model.SysUser{UUID: uuid.New(), Username: "wx-fast-unbound", Phone: "13000000005", Enable: 1}
	landlord := human.WxUser{Mobile: "13000000002", Openid: "landlord-openid"}
	unbound := human.WxUser{Mobile: "13000000003"}
	if err = db.Create(&agent).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&unboundAgent).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&landlord).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&unbound).Error; err != nil {
		t.Fatal(err)
	}
	resolveWxMobileSession = func(code string) (string, string, error) {
		if code == "bad" {
			return "", "", errors.New("invalid")
		}
		return code, "session", nil
	}
	decodeWxMobileUserInfo = func(session, encrypted, iv string) (*request.UserInfo, error) {
		if encrypted == "bad" {
			return nil, errors.New("invalid")
		}
		return &request.UserInfo{}, nil
	}
	phoneCalls := 0
	resolveWxMobilePhone = func(code string) (string, error) {
		phoneCalls++
		switch code {
		case "existing-phone":
			return unbound.Mobile, nil
		case "missing-phone":
			return "13000000004", nil
		case "agent-phone":
			return unboundAgent.Phone, nil
		case "conflict-phone":
			return agent.Phone, nil
		default:
			return "", errors.New("bad phone code")
		}
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/wx/getMobile", (&WxUserApi{}).GetWxMobile)
	r.GET("/landlord", middleware.JWTAuth(), middleware.LandlordAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	r.GET("/agent", middleware.JWTAuth(), middleware.AgentOrSystemAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	login := func(body string) (int, int, string, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/wx/getMobile", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		var decoded struct {
			Code int `json:"code"`
			Data struct {
				Role  string `json:"role"`
				Token string `json:"token"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
		return w.Code, decoded.Code, decoded.Data.Role, decoded.Data.Token
	}
	verify := func(token, path string, want int) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("x-token", token)
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: got %d, want %d", path, w.Code, want)
		}
	}
	for _, tc := range []struct {
		openid, role string
		id           uint
		claim        string
	}{{agent.Openid, "agent", agent.ID, utils.ClaimTypeAgent}, {landlord.Openid, "landlord", landlord.ID, utils.ClaimTypeLandlord}} {
		status, code, role, token := login(`{"openidCode":"` + tc.openid + `","mobileCode":"unused"}`)
		if status != 200 || code != 0 || role != tc.role || token == "" {
			t.Fatalf("failed %s status %d code %d role %s", tc.role, status, code, role)
		}
		claims, err := utils.NewJWT().ParseToken(token)
		if err != nil || claims.BaseClaims.ID != tc.id || claims.BaseClaims.Type != tc.claim {
			t.Fatal("wrong identity claims")
		}
		if tc.role == "agent" {
			verify(token, "/agent", 204)
			verify(token, "/landlord", 401)
		} else {
			verify(token, "/landlord", 204)
			verify(token, "/agent", 401)
		}
	}
	if phoneCalls != 0 {
		t.Fatal("known OpenID unnecessarily exchanged phone code")
	}
	// A stale user object from login must not overwrite a concurrent quota change.
	if err = db.Model(&agent).Update("publish_quota_total", 77).Error; err != nil {
		t.Fatal(err)
	}
	updateUserInfoIfChanged(&agent, &request.UserInfo{NickName: "updated-name"})
	var refreshed model.SysUser
	if err = db.First(&refreshed, agent.ID).Error; err != nil || refreshed.PublishQuotaTotal != 77 || refreshed.WxNickName != "updated-name" {
		t.Fatal("profile update overwrote other user fields")
	}
	status, code, role, token := login(`{"openidCode":"new-landlord-openid","mobileCode":"existing-phone"}`)
	if status != 200 || code != 0 || role != "landlord" || token == "" {
		t.Fatal("existing landlord phone fallback failed")
	}
	if err = db.First(&unbound, unbound.ID).Error; err != nil || unbound.Openid != "new-landlord-openid" {
		t.Fatalf("landlord binding failed: %v", err)
	}
	status, code, role, token = login(`{"openidCode":"new-agent-openid","mobileCode":"agent-phone"}`)
	if status != 200 || code != 0 || role != "agent" || token == "" {
		t.Fatal("existing agent phone fallback failed")
	}
	if err = db.First(&unboundAgent, unboundAgent.ID).Error; err != nil || unboundAgent.Openid != "new-agent-openid" {
		t.Fatalf("agent binding failed: %v", err)
	}
	if err = db.Model(&unboundAgent).Update("enable", 2).Error; err != nil {
		t.Fatal(err)
	}
	status, _, _, token = login(`{"openidCode":"new-agent-openid","mobileCode":"unused"}`)
	if status != http.StatusUnauthorized || token != "" {
		t.Fatal("disabled agent was allowed to log in")
	}
	for _, body := range []string{`{"openidCode":"new-unknown","mobileCode":"missing-phone"}`, `{"openidCode":"landlord-openid","mobileCode":"unused","encryptedData":"bad"}`, `{"openidCode":"bad","mobileCode":"unused"}`, `{"openidCode":"new-unknown","mobileCode":"bad"}`, `{"openidCode":"agent-openid"}`} {
		status, code, _, token := login(body)
		if status == 200 && code == 0 || token != "" {
			t.Fatalf("unexpected success for %s", body)
		}
	}
	// An OpenID bound in both tables must not pick either role.
	if err = db.Model(&landlord).Update("openid", agent.Openid).Error; err != nil {
		t.Fatal(err)
	}
	_, code, _, token = login(`{"openidCode":"agent-openid","mobileCode":"unused"}`)
	if code == 0 || token != "" {
		t.Fatal("cross-role OpenID conflict allowed")
	}
	var total int64
	if err = db.Model(&human.WxUser{}).Count(&total).Error; err != nil || total != 2 {
		t.Fatal("login must not create accounts")
	}
}
