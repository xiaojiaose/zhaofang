package center

import (
	"github.com/gin-gonic/gin"
	"testing"
)

func TestInviteImageRouteRegisteredPublicly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	for _, route := range router.Routes() {
		if route.Method == "POST" && route.Path == "/center/invite/image" {
			return
		}
	}
	t.Fatal("missing public invitation image upload route")
}

func TestLandlordLogoutRouteRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	for _, route := range router.Routes() {
		if route.Method == "POST" && route.Path == "/authenticated/landlord/logout" {
			return
		}
	}
	t.Fatal("missing landlord logout route")
}

func TestCompanySelfJoinRoutesAreNotRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	blocked := map[string]bool{
		"/authenticated/center/company/apply":     true,
		"/authenticated/center/company/addMember": true,
	}
	required := map[string]bool{
		"/authenticated/center/company/joinRequests": false,
		"/authenticated/center/company/review":       false,
	}
	for _, route := range router.Routes() {
		if blocked[route.Path] {
			t.Fatalf("self-service company join route remains available: %s", route.Path)
		}
		if _, ok := required[route.Path]; ok && route.Method == "POST" {
			required[route.Path] = true
		}
	}
	for path, present := range required {
		if !present {
			t.Fatalf("company invitation review route missing: %s", path)
		}
	}
}
