package service

import (
	"github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/service/example"
	"github.com/flipped-aurora/gin-vue-admin/server/service/feature"
	"github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"github.com/flipped-aurora/gin-vue-admin/server/service/human"
	"github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/service/popup"
	"github.com/flipped-aurora/gin-vue-admin/server/service/statistics"
	"github.com/flipped-aurora/gin-vue-admin/server/service/system"
)

var ServiceGroupApp = new(ServiceGroup)

type ServiceGroup struct {
	SystemServiceGroup     system.ServiceGroup
	ExampleServiceGroup    example.ServiceGroup
	HumanService           human.HumanService
	LandlordAccountService human.LandlordAccountService
	IdentityService        human.IdentityService
	HouseServiceGroup      house.ServiceGroup
	MembershipServiceGroup membership.ServiceGroup
	PopupServiceGroup      popup.ServiceGroup
	FeatureServiceGroup    feature.ServiceGroup
	StatisticsServiceGroup statistics.ServiceGroup
	AuditServiceGroup      audit.ServiceGroup
}

// 房东账号（wx_users）的建号和跨表角色冲突拦截，见 service/human/landlord_account.go
// 实名认证（R-17/R-18），经纪人和房东共用，按 identity_type 区分
// 会员、权益批次和线下收款（R-19/R-21，规格 3.4.1）
