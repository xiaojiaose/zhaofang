package human

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/spf13/viper"
)

func TestAliyunIdentityProvider(t *testing.T) {
	cases := []struct {
		name, response string
		status         int
		passed         bool
		failure        bool
		hasErr         bool
	}{
		{"match", `{"code":"0","result":{"res":"1"}}`, 200, true, false, false},
		{"mismatch", `{"code":"0","result":{"res":"2"}}`, 200, false, true, false},
		{"no record", `{"code":"0","result":{"res":"3"}}`, 200, false, true, false},
		{"provider error", `{"code":"1001","message":"unavailable"}`, 200, false, false, true},
		{"unknown result", `{"code":"0","result":{"res":"4"}}`, 200, false, false, true},
		{"missing result", `{"code":"0"}`, 200, false, false, true},
		{"invalid json", `bad`, 200, false, false, true},
		{"http error", `{}`, 503, false, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.Header.Get("Authorization") != "APPCODE test-code" || r.URL.RawQuery != "" {
					t.Error("invalid request method, credentials, or query")
				}
				if err := r.ParseForm(); err != nil || r.Form.Get("name") != "测试" || r.Form.Get("idcard") != "test-id" {
					t.Error("invalid form")
				}
				w.Header().Set("X-Ca-Request-Id", "request-1")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.response)
			}))
			defer server.Close()
			p := newAliyunIdentityProvider("test-code")
			p.endpoint = server.URL
			p.client = server.Client()
			requestID, passed, reason, err := p.Verify("测试", "test-id")
			if (err != nil) != tc.hasErr || passed != tc.passed || (reason != "") != tc.failure || requestID != "request-1" {
				t.Fatalf("unexpected result id=%s passed=%v reason=%q err=%v", requestID, passed, reason, err)
			}
		})
	}
}

func TestAliyunIdentityDoesNotFollowRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.invalid", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	p := newAliyunIdentityProvider("test-code")
	p.endpoint = server.URL
	_, passed, _, err := p.Verify("测试", "test-id")
	if err == nil || passed || strings.Contains(err.Error(), "test-id") {
		t.Fatalf("redirect should fail without exposing input: %v", err)
	}
}

func TestIdentityProviderConfigurationPriority(t *testing.T) {
	old := global.GVA_VP
	global.GVA_VP = viper.New()
	global.GVA_VP.SetConfigType("yaml")
	if err := global.GVA_VP.ReadConfig(strings.NewReader("identity:\n  app-code: yaml-value\n")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { global.GVA_VP = old })
	t.Setenv("ALIYUN_IDENTITY_APPCODE", "env-value")
	p, ok := currentIdentityProvider().(*aliyunIdentityProvider)
	if !ok || p.appCode != "yaml-value" {
		t.Fatal("config.yaml AppCode should take precedence")
	}
	global.GVA_VP.Set("identity.app-code", "")
	p, ok = currentIdentityProvider().(*aliyunIdentityProvider)
	if !ok || p.appCode != "env-value" {
		t.Fatal("environment fallback should be available")
	}
	t.Setenv("ALIYUN_IDENTITY_APPCODE", "")
	if _, ok := currentIdentityProvider().(noopIdentityProvider); !ok {
		t.Fatal("missing configuration should not enable provider")
	}
}
