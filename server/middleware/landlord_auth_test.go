package middleware

import (
	"net/http"
	"net/http/httptest"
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
	"github.com/songzhibin97/gkit/cache/local_cache"
	"gorm.io/gorm"
)

func TestLandlordTokenIsAcceptedOnlyOnLandlordRoutes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:landlord-auth?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&human.WxUser{}, &system.JwtBlacklist{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldCfg, oldCache := global.GVA_DB, global.GVA_CONFIG, global.BlackCache
	global.GVA_DB, global.BlackCache = db, local_cache.NewCache()
	global.GVA_CONFIG.JWT.SigningKey = "test-only-signing-key"
	t.Cleanup(func() { global.GVA_DB, global.GVA_CONFIG, global.BlackCache = oldDB, oldCfg, oldCache })
	landlord := human.WxUser{Openid: "test-openid", Mobile: "test-mobile"}
	if err := db.Create(&landlord).Error; err != nil {
		t.Fatal(err)
	}
	claims := request.CustomClaims{BaseClaims: request.BaseClaims{UUID: uuid.New(), ID: landlord.ID, Type: utils.ClaimTypeLandlord, Openid: landlord.Openid, Mobile: landlord.Mobile}, RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
	token, err := utils.NewJWT().CreateToken(claims)
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/landlord", JWTAuth(), LandlordAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.GET("/agent", JWTAuth(), AgentOrSystemAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	for _, tc := range []struct {
		path string
		want int
	}{{"/landlord", http.StatusNoContent}, {"/agent", http.StatusUnauthorized}} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("x-token", token)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.path, res.Code, tc.want)
		}
	}
}
