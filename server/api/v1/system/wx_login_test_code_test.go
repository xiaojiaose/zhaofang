package system

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

func TestWxLoginTestCodeIsLocalAndMobileScoped(t *testing.T) {
	previous := global.GVA_CONFIG
	t.Cleanup(func() { global.GVA_CONFIG = previous })

	global.GVA_CONFIG.System.Env = "local"
	global.GVA_CONFIG.System.WxLoginTestMobile = "13800000000"
	global.GVA_CONFIG.System.WxLoginTestCode = "739204"
	if !isWxLoginTestCode("13800000000", "739204") {
		t.Fatal("configured local test mobile and code should bypass SMS")
	}
	if isWxLoginTestCode("13800000001", "739204") || isWxLoginTestCode("13800000000", "000000") {
		t.Fatal("test code must be restricted to its configured mobile and value")
	}

	global.GVA_CONFIG.System.Env = "public"
	if isWxLoginTestCode("13800000000", "739204") {
		t.Fatal("test code must be disabled outside local environment")
	}
}
