package utils

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/redis/go-redis/v9"
)

type testRedis struct {
	redis.UniversalClient
	mu     sync.Mutex
	values map[string]string
}

func (r *testRedis) Set(_ context.Context, key string, value interface{}, _ time.Duration) *redis.StatusCmd {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.values[key] = fmt.Sprint(value)
	return redis.NewStatusResult("OK", nil)
}
func (r *testRedis) Get(_ context.Context, key string) *redis.StringCmd {
	r.mu.Lock()
	defer r.mu.Unlock()
	value, ok := r.values[key]
	if !ok {
		return redis.NewStringResult("", redis.Nil)
	}
	return redis.NewStringResult(value, nil)
}
func (r *testRedis) Eval(_ context.Context, script string, keys []string, args ...interface{}) *redis.Cmd {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.values[keys[0]]
	n := int64(0)
	switch script {
	case consumeSMSLua:
		if ok && current == fmt.Sprint(args[0]) {
			delete(r.values, keys[0])
			n = 1
		}
	case swapWxSessionLua:
		if ok && current == fmt.Sprint(args[1]) {
			n = 1
		} else if ok && current == fmt.Sprint(args[0]) {
			r.values[keys[0]] = fmt.Sprint(args[1])
			n = 1
		}
	}
	return redis.NewCmdResult(n, nil)
}

func TestRedisSMSAndWxSessions(t *testing.T) {
	oldRedis, oldCfg := global.GVA_REDIS, global.GVA_CONFIG
	global.GVA_REDIS = &testRedis{values: map[string]string{}}
	global.GVA_CONFIG.System.UseRedis = true
	global.GVA_CONFIG.System.UseMultipoint = true
	global.GVA_CONFIG.JWT.ExpiresTime = "1h"
	t.Cleanup(func() { global.GVA_REDIS, global.GVA_CONFIG = oldRedis, oldCfg })
	if err := StoreSMSCode("shared-phone", 1234, time.Minute); err != nil {
		t.Fatal(err)
	}
	if ok, err := ConsumeSMSCode("shared-phone", "1234"); err != nil || !ok {
		t.Fatal("shared SMS not accepted")
	}
	if ok, err := ConsumeSMSCode("shared-phone", "1234"); err != nil || ok {
		t.Fatal("shared SMS reused")
	}
	if err := RegisterWxSession("landlord:1", "old"); err != nil {
		t.Fatal(err)
	}
	if ok, err := IsCurrentWxSession("landlord:1", "old"); err != nil || !ok {
		t.Fatal("initial session missing")
	}
	if err := RegisterWxSession("landlord:1", "new-login"); err != nil {
		t.Fatal(err)
	}
	if ok, err := IsCurrentWxSession("landlord:1", "old"); err != nil || ok {
		t.Fatal("old session still current")
	}
	if ok, err := RefreshWxSession("landlord:1", "old", "stale-refresh", time.Hour); err != nil || ok {
		t.Fatal("stale refresh overwrote new login")
	}
	if ok, err := RefreshWxSession("landlord:1", "new-login", "refreshed", time.Hour); err != nil || !ok {
		t.Fatal("current session failed to refresh")
	}
	if ok, err := IsCurrentWxSession("landlord:1", "refreshed"); err != nil || !ok {
		t.Fatal("refreshed session missing")
	}
}
