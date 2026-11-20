package center

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func TestAuthorizeRejectsClientSuppliedIdentityWithoutLogin(t *testing.T) {
	oldLog := global.GVA_LOG
	global.GVA_LOG = zap.NewNop()
	t.Cleanup(func() { global.GVA_LOG = oldLog })
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/authorize", (&LandlordInviteApi{}).Authorize)
	req := httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader(`{"shareToken":"x","openid":"forged","mobile":"forged","promiseAccepted":true}`))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if !strings.Contains(res.Body.String(), "请以业主身份登录") {
		t.Fatalf("unverified identity was not rejected: %s", res.Body.String())
	}
}
