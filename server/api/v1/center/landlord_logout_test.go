package center

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	request "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/songzhibin97/gkit/cache/local_cache"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestLandlordLogoutInvalidatesTokenAcrossInstances(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:landlord-logout?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&human.WxUser{}, &system.JwtBlacklist{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldCfg, oldCache := global.GVA_DB, global.GVA_CONFIG, global.BlackCache
	global.GVA_DB, global.BlackCache = db, local_cache.NewCache()
	global.GVA_CONFIG.JWT.SigningKey = "test-logout"
	global.GVA_CONFIG.JWT.ExpiresTime = "1d"
	global.GVA_CONFIG.System.UseMultipoint = false
	t.Cleanup(func() { global.GVA_DB, global.GVA_CONFIG, global.BlackCache = oldDB, oldCfg, oldCache })
	landlord := human.WxUser{Openid: "logout-openid", Mobile: "13000000000"}
	if err = db.Create(&landlord).Error; err != nil {
		t.Fatal(err)
	}
	claims := request.CustomClaims{BaseClaims: request.BaseClaims{UUID: uuid.New(), ID: landlord.ID, Type: utils.ClaimTypeLandlord, Openid: landlord.Openid, Mobile: landlord.Mobile}, BufferTime: 7200, RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
	token, err := utils.NewJWT().CreateToken(claims)
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	group := r.Group("/landlord").Use(middleware.JWTAuth(), middleware.LandlordAuth())
	group.POST("/logout", (&LandlordResourceApi{}).Logout)
	group.GET("/profile", func(c *gin.Context) { c.Status(204) })
	requestToken := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("x-token", token)
		r.ServeHTTP(w, req)
		return w
	}
	if w := requestToken(http.MethodGet, "/landlord/profile"); w.Code != 204 {
		t.Fatalf("token initially rejected: %d", w.Code)
	}
	if w := requestToken(http.MethodPost, "/landlord/logout"); w.Code != 200 {
		t.Fatalf("logout failed: %d", w.Code)
	} else if w.Header().Get("new-token") != "" {
		t.Fatal("logout must not issue a fresh token")
	}
	global.BlackCache = local_cache.NewCache() // a second instance has no local cache entry
	if w := requestToken(http.MethodGet, "/landlord/profile"); w.Code != 401 {
		t.Fatalf("revoked token accepted on another instance: %d", w.Code)
	}
}
