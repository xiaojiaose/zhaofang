package system

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/flipped-aurora/gin-vue-admin/server/model/account"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/songzhibin97/gkit/cache/local_cache"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestUnifiedWxLoginRolesAndBoundaries(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:wx-login-roles?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&model.SysUser{}, &human.WxUser{}, &account.IdentityLock{}, &model.JwtBlacklist{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog, oldConfig, oldSms, oldBlack := global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG, global.SmsCache, global.BlackCache
	oldOpenID := resolveWxOpenID
	global.GVA_DB, global.GVA_LOG, global.SmsCache, global.BlackCache = db, zap.NewNop(), local_cache.NewCache(), local_cache.NewCache()
	global.GVA_CONFIG.JWT.SigningKey = "test-only-key"
	global.GVA_CONFIG.JWT.ExpiresTime = "1d"
	global.GVA_CONFIG.JWT.BufferTime = "1h"
	global.GVA_CONFIG.System.UseMultipoint = false
	global.GVA_CONFIG.System.UseRedis = false
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG, global.SmsCache, global.BlackCache = oldDB, oldLog, oldConfig, oldSms, oldBlack
		resolveWxOpenID = oldOpenID
	})
	boundAt := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	agent := model.SysUser{UUID: uuid.New(), Username: "unified-agent", Phone: "13000000001", Openid: "agent-openid", BindAt: &boundAt, Enable: 1}
	colleague := model.SysUser{UUID: uuid.New(), Username: "unified-colleague", Phone: "13000000004", Openid: "colleague-openid", BindAt: &boundAt, Enable: 1}
	unbound := model.SysUser{UUID: uuid.New(), Username: "unified-unbound", Phone: "13000000005", Enable: 1}
	landlord := human.WxUser{Mobile: "13000000002", Openid: "landlord-openid", Nickname: "房东"}
	for _, user := range []*model.SysUser{&agent, &colleague, &unbound} {
		if err = db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err = db.Create(&landlord).Error; err != nil {
		t.Fatal(err)
	}
	resolveWxOpenID = func(code string) (string, error) {
		if code == "real-wechat-code" {
			return landlord.Openid, nil
		}
		if code == "agent-wechat-code" || code == "agent-wechat-code-switch" || code == "agent-wechat-code-return" || code == "agent-silent-code" {
			return agent.Openid, nil
		}
		if code == "unbound-wechat-code" {
			return "unbound-openid", nil
		}
		if code == "colleague-wechat-code" {
			return colleague.Openid, nil
		}
		return "", errors.New("invalid")
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/wx/login", (&WxUserApi{}).WxLogin)
	r.POST("/wx/silentLogin", (&WxUserApi{}).SilentLogin)
	r.GET("/landlord", middleware.JWTAuth(), middleware.LandlordAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	r.GET("/agent", middleware.JWTAuth(), middleware.AgentOrSystemAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	type loginResult struct {
		Code int `json:"code"`
		Data struct {
			Token  string `json:"token"`
			Role   string `json:"role"`
			Reason string `json:"reason"`
		} `json:"data"`
	}
	postLogin := func(path, body string) (int, loginResult) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		var decoded loginResult
		if err := json.Unmarshal(w.Body.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
		return w.Code, decoded
	}
	login := func(body string) (int, string, string) {
		_, result := postLogin("/wx/login", body)
		return result.Code, result.Data.Role, result.Data.Token
	}
	checkToken := func(token, path string, want int) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("x-token", token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s got %d want %d", path, w.Code, want)
		}
	}
	for _, tc := range []struct {
		code, mobile, role string
		id                 uint
		claimType          string
	}{{"agent-wechat-code", agent.Phone, "agent", agent.ID, utils.ClaimTypeAgent}, {"real-wechat-code", landlord.Mobile, "landlord", landlord.ID, utils.ClaimTypeLandlord}} {
		global.SmsCache.Set(tc.mobile, 1234, time.Minute)
		result, role, token := login(fmt.Sprintf(`{"mobile":%q,"smn":"1234","code":%q}`, tc.mobile, tc.code))
		if result != 0 || role != tc.role || token == "" {
			t.Fatalf("%s login failed: code %d role %s", tc.code, result, role)
		}
		if replay, _, _ := login(fmt.Sprintf(`{"mobile":%q,"smn":"1234","code":%q}`, tc.mobile, tc.code)); replay == 0 {
			t.Fatal("SMS code was accepted more than once")
		}
		claims, err := utils.NewJWT().ParseToken(token)
		if err != nil || claims.BaseClaims.ID != tc.id || claims.BaseClaims.Type != tc.claimType {
			t.Fatalf("unexpected claims: %+v %v", claims, err)
		}
		if tc.role == "landlord" {
			checkToken(token, "/landlord", 204)
			checkToken(token, "/agent", 401)
			claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Second))
			expired, err := utils.NewJWT().CreateToken(*claims)
			if err != nil {
				t.Fatal(err)
			}
			checkToken(expired, "/landlord", 401)
			global.SmsCache.Set(landlord.Mobile, 1234, time.Minute)
			code, role, renewed := login(fmt.Sprintf(`{"mobile":%q,"smn":"1234","code":"real-wechat-code"}`, landlord.Mobile))
			if code != 0 || role != "landlord" || renewed == "" {
				t.Fatal("landlord could not log in again after expiration")
			}
			checkToken(renewed, "/landlord", 204)
		} else {
			checkToken(token, "/agent", 204)
			checkToken(token, "/landlord", 401)
			global.SmsCache.Set(agent.Phone, 1234, time.Minute)
			code, _, second := login(fmt.Sprintf(`{"mobile":%q,"smn":"1234","code":"agent-wechat-code"}`, agent.Phone))
			if code != 0 || second == "" || second == token {
				t.Fatal("separate agent logins must issue distinct tokens")
			}
		}
	}

	// The same WeChat can act as a colleague, return to its own account and
	// help an unbound colleague, without making itself the bound WeChat.
	for _, tc := range []struct {
		wxCode string
		target model.SysUser
	}{
		{"agent-wechat-code-switch", colleague},
		{"agent-wechat-code-return", agent},
		{"agent-wechat-code", unbound},
	} {
		global.SmsCache.Set(tc.target.Phone, 1234, time.Minute)
		result, role, token := login(fmt.Sprintf(`{"mobile":%q,"smn":"1234","code":%q}`, tc.target.Phone, tc.wxCode))
		if result != 0 || role != "agent" || token == "" {
			t.Fatalf("SMS login to %s failed: code %d role %s", tc.target.Username, result, role)
		}
		claims, err := utils.NewJWT().ParseToken(token)
		if err != nil || claims.BaseClaims.ID != tc.target.ID || claims.UUID != tc.target.UUID || claims.Openid != tc.target.Openid {
			t.Fatalf("token does not belong to %s: %+v %v", tc.target.Username, claims, err)
		}
		var stored model.SysUser
		if err := db.First(&stored, tc.target.ID).Error; err != nil || stored.Openid != tc.target.Openid {
			t.Fatalf("WeChat binding changed for %s: %q %v", tc.target.Username, stored.Openid, err)
		}
		if tc.target.BindAt == nil && stored.BindAt != nil ||
			tc.target.BindAt != nil && (stored.BindAt == nil || !stored.BindAt.Equal(*tc.target.BindAt)) {
			t.Fatalf("binding time changed for %s", tc.target.Username)
		}
		if tc.target.ID == colleague.ID {
			// Silent login uses A's WeChat binding even right after using
			// SMS to obtain B's token.
			status, result := postLogin("/wx/silentLogin", fmt.Sprintf(`{"code":"agent-silent-code","mobile":%q}`, colleague.Phone))
			if status != http.StatusOK || result.Code != 0 || result.Data.Role != "agent" {
				t.Fatalf("silent login failed after helping a colleague: status=%d code=%d", status, result.Code)
			}
			claims, err := utils.NewJWT().ParseToken(result.Data.Token)
			if err != nil || claims.BaseClaims.ID != agent.ID || claims.UUID != agent.UUID {
				t.Fatalf("silent login did not return A's token: %v", err)
			}
		}
	}

	global.SmsCache.Set(landlord.Mobile, 1234, time.Minute)
	if code, _, token := login(fmt.Sprintf(`{"mobile":%q,"smn":"1234","code":"agent-wechat-code"}`, landlord.Mobile)); code == 0 || token != "" {
		t.Fatal("landlord SMS login accepted a different WeChat")
	}
	global.SmsCache.Set(colleague.Phone, 1234, time.Minute)
	if code, _, token := login(fmt.Sprintf(`{"mobile":%q,"smn":"1234","code":"invalid-wechat-code"}`, colleague.Phone)); code == 0 || token != "" {
		t.Fatal("colleague SMS login accepted an invalid WeChat code")
	}
	if err := db.Model(&colleague).Update("enable", 2).Error; err != nil {
		t.Fatal(err)
	}
	global.SmsCache.Set(colleague.Phone, 1234, time.Minute)
	if code, _, token := login(fmt.Sprintf(`{"mobile":%q,"smn":"1234","code":"agent-wechat-code"}`, colleague.Phone)); code == 0 || token != "" {
		t.Fatal("colleague SMS login accepted a frozen agent account")
	}

	status, silent := postLogin("/wx/silentLogin", `{"code":"real-wechat-code"}`)
	if status != http.StatusOK || silent.Code != 0 || silent.Data.Role != "landlord" || silent.Data.Token == "" {
		t.Fatalf("landlord silent login failed: status=%d code=%d", status, silent.Code)
	}
	checkToken(silent.Data.Token, "/landlord", 204)
	checkToken(silent.Data.Token, "/agent", 401)
	for _, tc := range []struct {
		body, reason string
		status       int
	}{
		{`{"code":"unbound-wechat-code"}`, "WX_NOT_BOUND", http.StatusOK},
		{`{"code":"colleague-wechat-code"}`, "", http.StatusUnauthorized},
		{`{"code":"invalid-wechat-code"}`, "", http.StatusOK},
		{`{"openid":"agent-openid"}`, "", http.StatusOK},
	} {
		status, result := postLogin("/wx/silentLogin", tc.body)
		if status != tc.status || result.Code != 7 || result.Data.Token != "" || result.Data.Reason != tc.reason {
			t.Fatalf("unexpected silent login result for %s: status=%d code=%d reason=%q", tc.body, status, result.Code, result.Data.Reason)
		}
	}

	global.SmsCache.Set("13000000003", 1234, time.Minute)
	for _, body := range []string{
		`{"mobile":"13000000003","smn":"1234","code":"real-wechat-code"}`,
		fmt.Sprintf(`{"mobile":%q,"smn":"0000","code":"real-wechat-code"}`, landlord.Mobile),
		fmt.Sprintf(`{"mobile":%q,"smn":"111111","code":"real-wechat-code"}`, landlord.Mobile),
		fmt.Sprintf(`{"mobile":%q,"smn":"111111","code":"22222"}`, agent.Phone),
		`{"code":"real-wechat-code","mobileCode":"valid-phone-code"}`,
	} {
		if code, _, token := login(body); code == 0 || token != "" {
			t.Fatalf("unsafe login accepted: %s", body)
		}
	}

	// Local Apifox path: no SMS cache entry and no WeChat code are required.
	global.GVA_CONFIG.System.Env = "local"
	global.GVA_CONFIG.System.WxLoginTestMobile = agent.Phone
	global.GVA_CONFIG.System.WxLoginTestCode = "739204"
	code, role, token := login(fmt.Sprintf(`{"mobile":%q,"smn":"739204"}`, agent.Phone))
	if code != 0 || role != "agent" || token == "" {
		t.Fatalf("local Apifox login without SMS or WeChat code failed: code=%d role=%q", code, role)
	}
	checkToken(token, "/agent", 204)

	if _, err := findWxLoginAccount("other-openid", landlord.Mobile); !errors.Is(err, errLoginIdentityConflict) {
		t.Fatalf("landlord account must not silently rebind: %v", err)
	}
	var total int64
	if err := db.Model(&human.WxUser{}).Count(&total).Error; err != nil || total != 1 {
		t.Fatalf("login unexpectedly created account: %d %v", total, err)
	}
	if err := db.Model(&landlord).Update("openid", agent.Openid).Error; err != nil {
		t.Fatal(err)
	}
	_, silent = postLogin("/wx/silentLogin", `{"code":"agent-wechat-code"}`)
	if silent.Code != 7 || silent.Data.Token != "" || silent.Data.Reason != "" {
		t.Fatal("silent login accepted an OpenID bound to both roles")
	}
}

func TestAgentPhoneLoginCannotRebindToAnotherOpenID(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:wx-login-no-rebind?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SysUser{}, &human.WxUser{}, &account.IdentityLock{}); err != nil {
		t.Fatal(err)
	}
	oldDB := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = oldDB })
	agent := model.SysUser{UUID: uuid.New(), Username: "bound-agent", Phone: "13000000009", Openid: "original-openid", Enable: 1}
	if err := db.Create(&agent).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := findWxLoginAccount("different-openid", agent.Phone); !errors.Is(err, errLoginIdentityConflict) {
		t.Fatalf("expected identity conflict, got %v", err)
	}
	var stored model.SysUser
	if err := db.First(&stored, agent.ID).Error; err != nil || stored.Openid != "original-openid" {
		t.Fatalf("existing openid was changed: %q, err=%v", stored.Openid, err)
	}
}
