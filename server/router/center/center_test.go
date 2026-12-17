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

func TestXiaoquListRouteRegisteredForSharedAgentLandlordAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	for _, route := range router.Routes() {
		if route.Method == "POST" && route.Path == "/authenticated/center/xiaoqu/list" {
			return
		}
	}
	t.Fatal("missing shared authenticated xiaoqu list route")
}

func TestInvitePhoneIsPublicAndPublishRequiresLandlordAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	phone, publish := false, false
	for _, route := range router.Routes() {
		if route.Method != "POST" {
			continue
		}
		switch route.Path {
		case "/center/invite/phone":
			phone = true
		case "/authenticated/center/invite/authorize":
			publish = true
		case "/center/invite/authorize":
			t.Fatal("发布接口不应开放匿名访问")
		}
	}
	if !phone || !publish {
		t.Fatalf("邀约路由不完整: phone=%v publish=%v", phone, publish)
	}
}

func TestRejectedInviteResubmitRouteRequiresAgentAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	for _, route := range router.Routes() {
		if route.Method == "POST" && route.Path == "/authenticated/center/invite/resubmit" {
			return
		}
	}
	t.Fatal("missing authenticated rejected invitation resubmit route")
}

func TestPromotionAggregationRouteRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	for _, route := range router.Routes() {
		if route.Method == "POST" && route.Path == "/authenticated/center/house/xiaoquPromotionAgg" {
			return
		}
	}
	t.Fatal("missing xiaoqu promotion aggregation route")
}

func TestLandlordDirectListRouteRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	for _, route := range router.Routes() {
		if route.Method == "POST" && route.Path == "/authenticated/center/house/landlordDirect/list" {
			return
		}
	}
	t.Fatal("missing landlord direct list route")
}

func TestLandlordHouseUploadRouteRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	for _, route := range router.Routes() {
		if route.Method == "POST" && route.Path == "/authenticated/landlord/house/upload" {
			return
		}
	}
	t.Fatal("missing landlord house upload route")
}

func TestLandlordHouseOnShelfRouteRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	for _, route := range router.Routes() {
		if route.Method == "POST" && route.Path == "/authenticated/landlord/house/onShelf" {
			return
		}
	}
	t.Fatal("missing landlord house re-publish route")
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

func TestCompanyJoinRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&CenterRouter{}).InitCenterAuthRouter(router.Group("/authenticated"), router.Group(""))
	required := map[string]bool{
		"/authenticated/center/company/apply":        false,
		"/authenticated/center/company/joinRequests": false,
		"/authenticated/center/company/review":       false,
		"/authenticated/center/company/addMember":    false,
	}
	for _, route := range router.Routes() {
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
