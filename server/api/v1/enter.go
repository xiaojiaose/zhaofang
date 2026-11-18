package v1

import (
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/center"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/example"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/resource"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/system"
)

var ApiGroupApp = new(ApiGroup)

type ApiGroup struct {
	SystemApiGroup  system.ApiGroup
	ExampleApiGroup example.ApiGroup
	ApiCenterGroup  center.ApiCenter
	House           resource.HouseResourceApi
	Statis          resource.StatisDataApi
	XiaoQu          resource.XiaoQuApi
	MembershipAdmin resource.MembershipAdminApi
	PopupAdmin      resource.PopupAdminApi
	FeatureSwitch   resource.FeatureSwitchApi
	Dashboard       resource.DashboardApi
	Audit           resource.AuditApi
	InviteAdmin     resource.InviteAdminApi
	IdentityAdmin   resource.IdentityAdminApi
	CompanyAdmin    resource.CompanyAdminApi
}
