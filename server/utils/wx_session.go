package utils

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var ErrSessionUnavailable = errors.New("登录会话服务暂不可用")

// WxSessionKey keeps agent and landlord sessions separate from each other and
// from the backend's username-based sessions.
func WxSessionKey(claimType string, id uint, userUUID uuid.UUID) string {
	if claimType == ClaimTypeAgent && userUUID != uuid.Nil {
		return "wx:session:agent:" + userUUID.String()
	}
	if claimType == ClaimTypeLandlord && id != 0 {
		return fmt.Sprintf("wx:session:landlord:%d", id)
	}
	return ""
}

// RegisterWxSession respects the existing use-multipoint switch.
func RegisterWxSession(username, token string) error {
	if !global.GVA_CONFIG.System.UseMultipoint {
		return nil
	}
	if username == "" || global.GVA_REDIS == nil {
		return ErrSessionUnavailable
	}
	if err := SetRedisJWT(token, username); err != nil {
		return ErrSessionUnavailable
	}
	return nil
}

func IsCurrentWxSession(username, token string) (bool, error) {
	if !global.GVA_CONFIG.System.UseMultipoint {
		return true, nil
	}
	if username == "" || global.GVA_REDIS == nil {
		return false, ErrSessionUnavailable
	}
	current, err := global.GVA_REDIS.Get(context.Background(), username).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, ErrSessionUnavailable
	}
	return current == token, nil
}

const swapWxSessionLua = `local v=redis.call('GET',KEYS[1]); if v==ARGV[2] then return 1 end; if v~=ARGV[1] then return 0 end; redis.call('SET',KEYS[1],ARGV[2],'PX',ARGV[3]); return 1`

func RefreshWxSession(username, previous, next string, ttl time.Duration) (bool, error) {
	if !global.GVA_CONFIG.System.UseMultipoint {
		return true, nil
	}
	if username == "" || global.GVA_REDIS == nil || ttl <= 0 {
		return false, ErrSessionUnavailable
	}
	n, err := global.GVA_REDIS.Eval(context.Background(), swapWxSessionLua, []string{username}, previous, next, ttl.Milliseconds()).Int64()
	if err != nil {
		return false, ErrSessionUnavailable
	}
	return n == 1, nil
}
