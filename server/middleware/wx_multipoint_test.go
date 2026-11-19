package middleware

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	request "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/songzhibin97/gkit/cache/local_cache"
	"gorm.io/gorm"
)

type sessionRedis struct {
	redis.UniversalClient
	mu     sync.Mutex
	values map[string]string
}

func (r *sessionRedis) Set(_ context.Context, key string, value interface{}, _ time.Duration) *redis.StatusCmd {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.values[key] = fmt.Sprint(value)
	return redis.NewStatusResult("OK", nil)
}
func (r *sessionRedis) Get(_ context.Context, key string) *redis.StringCmd {
	r.mu.Lock()
	defer r.mu.Unlock()
	value, ok := r.values[key]
	if !ok {
		return redis.NewStringResult("", redis.Nil)
	}
	return redis.NewStringResult(value, nil)
}

func TestWxMultipointRejectsPreviousLandlordSession(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:wx-multipoint?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&human.WxUser{}, &system.JwtBlacklist{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldCfg, oldCache, oldRedis := global.GVA_DB, global.GVA_CONFIG, global.BlackCache, global.GVA_REDIS
	fakeRedis := &sessionRedis{values: map[string]string{}}
	global.GVA_DB, global.BlackCache, global.GVA_REDIS = db, local_cache.NewCache(), fakeRedis
	global.GVA_CONFIG.JWT.SigningKey = "test-multipoint"
	global.GVA_CONFIG.JWT.ExpiresTime = "1h"
	global.GVA_CONFIG.System.UseMultipoint = true
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_CONFIG, global.BlackCache, global.GVA_REDIS = oldDB, oldCfg, oldCache, oldRedis
	})
	landlord := human.WxUser{Openid: "multi-openid", Mobile: "13000000000"}
	if err = db.Create(&landlord).Error; err != nil {
		t.Fatal(err)
	}
	makeToken := func() string {
		claims := request.CustomClaims{BaseClaims: request.BaseClaims{UUID: uuid.New(), ID: landlord.ID, Type: utils.ClaimTypeLandlord, Openid: landlord.Openid, Mobile: landlord.Mobile, Username: "landlord:1"}, RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
		token, err := utils.NewJWT().CreateToken(claims)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	first, second := makeToken(), makeToken()
	if err = utils.RegisterWxSession(utils.WxSessionKey(utils.ClaimTypeLandlord, landlord.ID, uuid.Nil), first); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/landlord", JWTAuth(), LandlordAuth(), func(c *gin.Context) { c.Status(204) })
	check := func(token string, want int) {
		req := httptest.NewRequest(http.MethodGet, "/landlord", nil)
		req.Header.Set("x-token", token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("status %d want %d", w.Code, want)
		}
	}
	check(first, 204)
	if err = utils.RegisterWxSession(utils.WxSessionKey(utils.ClaimTypeLandlord, landlord.ID, uuid.Nil), second); err != nil {
		t.Fatal(err)
	}
	check(first, 401)
	check(second, 204)
	global.GVA_REDIS = nil
	check(second, 503)
	var n int64
	if err = db.Model(&system.JwtBlacklist{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("temporary Redis failure must not blacklist tokens")
	}
	global.GVA_REDIS = fakeRedis
	if err = db.Migrator().DropTable(&system.JwtBlacklist{}); err != nil {
		t.Fatal(err)
	}
	check(second, 503)
	if err = db.AutoMigrate(&system.JwtBlacklist{}); err != nil {
		t.Fatal(err)
	}
	check(second, 204)
}
