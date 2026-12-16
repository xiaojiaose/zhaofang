package house

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	humanService "github.com/flipped-aurora/gin-vue-admin/server/service/human"
)

// 录入前置校验：实名核验（原型 04e 第 1 条「录入房源前必须完成实名」）。

// ensureIdentityVerified 校验上架人是否已实名。
func (service *ResourceService) ensureIdentityVerified(userID uint) error {
	if userID == 0 {
		return errors.New("请先登录")
	}

	identity := humanService.IdentityService{}
	// 身份类型固定是 agent：这里校验的是经纪人上架。
	// 房东直租房源走另一条链路（landlord_resource），不经过这里。
	verified, err := identity.IsVerified(userID, human.IdentityTypeAgent)
	if err != nil {
		return err
	}
	if !verified {
		return errors.New("请先完成实名认证后再录入房源")
	}
	return nil
}
