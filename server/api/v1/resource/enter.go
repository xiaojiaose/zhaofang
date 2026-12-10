package resource

import "github.com/flipped-aurora/gin-vue-admin/server/service"

type ApiGroup struct {
	HouseResourceApi
	XiaoQuApi
	StatisDataApi
	MembershipAdminApi
	PopupAdminApi
	FeatureSwitchApi
	DashboardApi
	AuditApi
	InviteAdminApi
	IdentityAdminApi
	CompanyAdminApi
}

var (
	XiaoQuService       = service.ServiceGroupApp.SystemServiceGroup.XiaoQuService
	DictService         = service.ServiceGroupApp.SystemServiceGroup.DictService
	ResourceService     = service.ServiceGroupApp.HouseServiceGroup.ResourceService
	UserService         = service.ServiceGroupApp.SystemServiceGroup.UserService
	StatisService       = service.ServiceGroupApp.HouseServiceGroup.StatisService
	RewardService       = service.ServiceGroupApp.HouseServiceGroup.RewardService
	ContactQuotaService = service.ServiceGroupApp.HouseServiceGroup.ContactQuotaService
	// 会员、权益批次和线下收款（R-19/R-21）
	MembershipGrantService       = service.ServiceGroupApp.MembershipServiceGroup.GrantService
	MembershipProductService     = service.ServiceGroupApp.MembershipServiceGroup.ProductService
	MembershipEntitlementService = service.ServiceGroupApp.MembershipServiceGroup.EntitlementService
	MembershipAdminListService   = service.ServiceGroupApp.MembershipServiceGroup.AdminGrantListService
	// 弹窗配置（R-23）
	PopupAdService = service.ServiceGroupApp.PopupServiceGroup.AdService
	// 功能开关（R-22）
	FeatureSwitchService = service.ServiceGroupApp.FeatureServiceGroup.SwitchService
	// 数据中心（§10.2，R-25/R-26）
	DashboardService = service.ServiceGroupApp.StatisticsServiceGroup.DashboardService
	// 审计查询（§8.2 操作记录、§10.3 留痕）
	AuditQueryService = service.ServiceGroupApp.AuditServiceGroup.QueryService
	// 索引同步状态（§10.1）
	IndexSyncService = service.ServiceGroupApp.HouseServiceGroup.IndexSyncService
	// 后台查询（§8.2）
	LandlordInviteService = service.ServiceGroupApp.HouseServiceGroup.LandlordInviteService
	IdentityService       = service.ServiceGroupApp.IdentityService
	CompanyService        = service.ServiceGroupApp.MembershipServiceGroup.CompanyService
)
