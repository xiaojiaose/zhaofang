package utils

import (
	"net/http/httptest"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 身份类型的取值不能相同，否则两种身份互相可冒用。
func TestClaimTypesAreDistinct(t *testing.T) {
	if ClaimTypeAgent == ClaimTypeLandlord {
		t.Fatal("经纪人和房东的 Type 取值不能相同")
	}
	// 经纪人的值必须保持 "wx"：线上已签发的 token 里是这个值，
	// 改了会让所有已登录用户掉线。
	if ClaimTypeAgent != "wx" {
		t.Errorf("ClaimTypeAgent = %q，必须保持 \"wx\" 以兼容已签发的 token", ClaimTypeAgent)
	}
}

// newContextWithClaims 造一个带 claims 的 gin.Context。
func newContextWithClaims(claimType string, id uint) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	c.Set("claims", &systemReq.CustomClaims{
		BaseClaims: systemReq.BaseClaims{
			ID:   id,
			Type: claimType,
		},
	})
	return c
}

// 这组是整个房东功能最关键的隔离测试。
//
// wx_users.id 和 sys_users.id 各自自增，数值会撞。如果取 ID 时不看 Type，
// 经纪人 5 号的 token 调房东接口就能操作房东 5 号的房源。
func TestLandlordAndAgentIDIsolation(t *testing.T) {
	const sameID = uint(5)

	landlordCtx := newContextWithClaims(ClaimTypeLandlord, sameID)
	agentCtx := newContextWithClaims(ClaimTypeAgent, sameID)

	// 房东 token 取房东 ID：正常拿到。
	if got := GetLandlordUserID(landlordCtx); got != sameID {
		t.Errorf("GetLandlordUserID(房东token) = %d, 期望 %d", got, sameID)
	}
	// 经纪人 token 取房东 ID：必须是 0，不能把 sys_users.id 当成房东 ID。
	if got := GetLandlordUserID(agentCtx); got != 0 {
		t.Errorf("GetLandlordUserID(经纪人token) = %d, 期望 0——否则经纪人能操作同号房东的数据", got)
	}

	// 反向同理。
	if got := GetAgentUserID(agentCtx); got != sameID {
		t.Errorf("GetAgentUserID(经纪人token) = %d, 期望 %d", got, sameID)
	}
	if got := GetAgentUserID(landlordCtx); got != 0 {
		t.Errorf("GetAgentUserID(房东token) = %d, 期望 0", got)
	}

	// GetUserID 不看 Type，两种身份都会返回 ID。
	// 这不是 bug，是存量行为——房东走独立路由组到不了经纪人接口。
	// 这条断言是提醒：新接口不要用 GetUserID 做身份判断。
	if GetUserID(landlordCtx) != sameID || GetUserID(agentCtx) != sameID {
		t.Error("GetUserID 的存量行为变了，依赖它的经纪人侧代码需要复查")
	}
}

// 未知身份和空身份都不能拿到任何 ID。
func TestClaimTypeRejectsUnknown(t *testing.T) {
	for _, claimType := range []string{"", "unknown", "admin"} {
		ctx := newContextWithClaims(claimType, 7)
		if got := GetLandlordUserID(ctx); got != 0 {
			t.Errorf("Type=%q 时 GetLandlordUserID = %d, 期望 0", claimType, got)
		}
		if got := GetAgentUserID(ctx); got != 0 {
			t.Errorf("Type=%q 时 GetAgentUserID = %d, 期望 0", claimType, got)
		}
	}
}

// 没有 claims 时不能 panic，要返回 0。
//
// 这条会走到 GetClaims → GetToken 的回退路径，那里会写日志。
// 测试环境里 global.GVA_LOG 是 nil，所以先塞一个空 logger——
// 这是既有代码的前提（生产环境 GVA_LOG 一定初始化过），
// 不该为了让测试跑过去改访问器的结构。
func TestClaimAccessorsWithoutClaims(t *testing.T) {
	if global.GVA_LOG == nil {
		global.GVA_LOG = zap.NewNop()
		defer func() { global.GVA_LOG = nil }()
	}

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)

	if got := GetLandlordUserID(c); got != 0 {
		t.Errorf("无 claims 时 GetLandlordUserID = %d, 期望 0", got)
	}
	if got := GetAgentUserID(c); got != 0 {
		t.Errorf("无 claims 时 GetAgentUserID = %d, 期望 0", got)
	}
	if got := GetClaimType(c); got != "" {
		t.Errorf("无 claims 时 GetClaimType = %q, 期望空串", got)
	}
}
