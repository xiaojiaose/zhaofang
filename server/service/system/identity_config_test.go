package system

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/spf13/viper"
)

func TestSetSystemConfigPreservesIdentityAppCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("identity:\n  app-code: local-test-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	old := global.GVA_VP
	global.GVA_VP = v
	t.Cleanup(func() { global.GVA_VP = old })
	if err := (&SystemConfigService{}).SetSystemConfig(model.System{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "local-test-secret") {
		t.Fatal("saving system configuration removed AppCode")
	}
	response, err := json.Marshal(model.System{})
	if err != nil || strings.Contains(string(response), "identity") || strings.Contains(string(response), "local-test-secret") {
		t.Fatal("identity configuration must not be returned by the system configuration API")
	}
}
