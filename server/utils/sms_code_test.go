package utils

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/songzhibin97/gkit/cache/local_cache"
)

func TestSMSCodeCanOnlyBeConsumedOnce(t *testing.T) {
	oldCache, oldConfig := global.SmsCache, global.GVA_CONFIG
	global.SmsCache = local_cache.NewCache()
	global.GVA_CONFIG.System.UseRedis = false
	t.Cleanup(func() { global.SmsCache, global.GVA_CONFIG = oldCache, oldConfig })
	if err := StoreSMSCode("test-phone", 1234, time.Minute); err != nil {
		t.Fatal(err)
	}
	if ok, err := ConsumeSMSCode("test-phone", "9999"); err != nil || ok {
		t.Fatal("wrong code accepted")
	}
	var count int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := ConsumeSMSCode("test-phone", "1234")
			if err != nil {
				t.Error(err)
			}
			if ok {
				atomic.AddInt32(&count, 1)
			}
		}()
	}
	wg.Wait()
	if count != 1 {
		t.Fatalf("code consumed %d times", count)
	}
}
