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
	agent := model.SysUser{UUID: uuid.New(), Username: "unified-agent", Phone: "13000000001", Openid: "agent-openid", Enable: 1}
	landlord := human.WxUser{Mobile: "13000000002", Openid: "landlord-openid", Nickname: "房东"}
	if err = db.Create(&agent).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&landlord).Error; err != nil {
		t.Fatal(err)
	}
	resolveWxOpenID = func(code string) (string, error) {
		if code == "real-wechat-code" {
			return landlord.Openid, nil
		}
		if code == "agent-wechat-code" {
			return agent.Openid, nil
		}
		return "", errors.New("invalid")
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/wx/login", (&WxUserApi{}).WxLogin)
	r.GET("/landlord", middleware.JWTAuth(), middleware.LandlordAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	r.GET("/agent", middleware.JWTAuth(), middleware.AgentOrSystemAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	login := func(body string) (int, string, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/wx/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		var decoded struct {
			Code int `json:"code"`
			Data struct {
				Token string `json:"token"`
				Role  string `json:"role"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded.Code, decoded.Data.Role, decoded.Data.Token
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
	global.SmsCache.Set("13000000003", 1234, time.Minute)
	for _, body := range []string{
		fmt.Sprintf(`{"mobile":%q,"smn":"1234","code":"agent-wechat-code"}`, landlord.Mobile),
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
}
