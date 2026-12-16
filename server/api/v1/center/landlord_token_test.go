package center

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type invitationSessionRedis struct {
	redis.UniversalClient
	key, value string
}

func (r *invitationSessionRedis) Set(_ context.Context, key string, value interface{}, _ time.Duration) *redis.StatusCmd {
	r.key = key
	r.value = fmt.Sprint(value)
	return redis.NewStatusResult("OK", nil)
}

func TestInvitationLandlordTokenRegistersMultipointSession(t *testing.T) {
	oldCfg, oldRedis := global.GVA_CONFIG, global.GVA_REDIS
	fake := &invitationSessionRedis{}
	global.GVA_REDIS = fake
	global.GVA_CONFIG.System.UseMultipoint = true
	global.GVA_CONFIG.JWT.SigningKey = "test-invitation"
	global.GVA_CONFIG.JWT.ExpiresTime = "1h"
	t.Cleanup(func() { global.GVA_CONFIG, global.GVA_REDIS = oldCfg, oldRedis })
	token, err := issueLandlordToken(7, "openid", "mobile", "name")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := utils.NewJWT().ParseToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Username != "landlord:7" || claims.Type != utils.ClaimTypeLandlord || fake.key != utils.WxSessionKey(utils.ClaimTypeLandlord, 7, uuid.Nil) || fake.value != token {
		t.Fatal("invitation session was not registered for landlord")
	}
}
