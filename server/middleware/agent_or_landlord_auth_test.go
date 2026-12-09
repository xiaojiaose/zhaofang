package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

func TestAgentOrLandlordAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name      string
		claimType string
		wantCode  int
	}{
		{name: "agent", claimType: utils.ClaimTypeAgent, wantCode: 204},
		{name: "landlord", claimType: utils.ClaimTypeLandlord, wantCode: 204},
		{name: "unknown", claimType: "unknown", wantCode: 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Set("claims", &request.CustomClaims{BaseClaims: request.BaseClaims{Type: tc.claimType}})
				c.Next()
			})
			router.GET("/shared", AgentOrLandlordAuth(), func(c *gin.Context) { c.Status(204) })
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest("GET", "/shared", nil))
			if response.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", response.Code, tc.wantCode)
			}
		})
	}
}
