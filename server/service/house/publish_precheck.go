package house

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/model/feature"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	featureService "github.com/flipped-aurora/gin-vue-admin/server/service/feature"
	humanService "github.com/flipped-aurora/gin-vue-admin/server/service/human"
)

// 录入前置校验：实名核验（原型 04e 第 1 条「录入房源前必须完成实名」）。

// ensureIdentityVerified 校验上架人是否已实名。
//
// 开关来自 feature_switches（R-22），默认关闭。
//
// 为什么默认关闭：第三方核验通道还没接（IdentityProvider 目前是空实现）。
// 直接强制的话所有存量经纪人下一次上架就会被拦住，
// 而他们没有任何自助通过的途径——只能等运营一个个手工核验。
// 等通道接通、存量用户核验完再由运营在后台打开。
//
// 开关读失败时 IsEnabled 返回默认值（关闭），也就是放行。
// 这是刻意的：数据库抖一下就把录入功能全局关停，比放行几个
// 未实名用户严重得多。
func (service *ResourceService) ensureIdentityVerified(userID uint) error {
	if userID == 0 {
		return nil
	}

	switchService := featureService.SwitchService{}
	if !switchService.IsEnabled(feature.KeyPublishRequireIdentity) {
		return nil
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
