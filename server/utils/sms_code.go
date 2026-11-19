package utils

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

var smsCodeMu sync.Mutex
var errSMSStoreUnavailable = errors.New("验证码服务暂不可用")

const consumeSMSLua = `if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('DEL', KEYS[1]) else return 0 end`

func StoreSMSCode(mobile string, code int, ttl time.Duration) error {
	if global.GVA_CONFIG.System.UseRedis {
		if global.GVA_REDIS == nil {
			return errSMSStoreUnavailable
		}
		return global.GVA_REDIS.Set(context.Background(), "sms:verification:"+mobile, strconv.Itoa(code), ttl).Err()
	}
	smsCodeMu.Lock()
	defer smsCodeMu.Unlock()
	global.SmsCache.Set(mobile, code, ttl)
	return nil
}

// ConsumeSMSCode checks and removes a matching code atomically. Redis shares
// the same code across instances when use-redis is enabled.
func ConsumeSMSCode(mobile, code string) (bool, error) {
	if global.GVA_CONFIG.System.UseRedis {
		if global.GVA_REDIS == nil {
			return false, errSMSStoreUnavailable
		}
		n, err := global.GVA_REDIS.Eval(context.Background(), consumeSMSLua, []string{"sms:verification:" + mobile}, code).Int64()
		return n == 1, err
	}
	smsCodeMu.Lock()
	defer smsCodeMu.Unlock()
	value, ok := global.SmsCache.Get(mobile)
	if !ok {
		return false, nil
	}
	expected, ok := value.(int)
	if !ok || strconv.Itoa(expected) != code {
		return false, nil
	}
	global.SmsCache.Delete(mobile)
	return true, nil
}
