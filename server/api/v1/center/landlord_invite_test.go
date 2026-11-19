package center

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAuthorizeRejectsClientSuppliedIdentityWithoutWeChatCodes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/authorize", (&LandlordInviteApi{}).Authorize)
	req := httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader(`{"shareToken":"x","openid":"forged","mobile":"forged","promiseAccepted":true}`))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if !strings.Contains(res.Body.String(), "请先完成微信登录和手机号授权") {
		t.Fatalf("unverified identity was not rejected: %s", res.Body.String())
	}
}
