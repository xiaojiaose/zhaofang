package center

import "github.com/flipped-aurora/gin-vue-admin/server/service"

type ApiCenter struct {
	WxUserApi
	XiaoQuApi
	HouseResourceApi
	LandlordInviteApi
	LandlordResourceApi
	IdentityApi
	MembershipApi
	CompanyApi
	PopupApi
}

var (
	XiaoQuService                = service.ServiceGroupApp.SystemServiceGroup.XiaoQuService
	ResourceService              = service.ServiceGroupApp.HouseServiceGroup.ResourceService
	ExpiryService                = service.ServiceGroupApp.HouseServiceGroup.ResourceExpiryService
	VirtualNumberService         = service.ServiceGroupApp.HouseServiceGroup.VirtualNumberService
	InviteService                = service.ServiceGroupApp.HouseServiceGroup.LandlordInviteService
	AuthorizationService         = service.ServiceGroupApp.HouseServiceGroup.LandlordAuthorizationService
	LandlordResourceService      = service.ServiceGroupApp.HouseServiceGroup.LandlordResourceService
	FavoriteService              = service.ServiceGroupApp.HouseServiceGroup.FavoriteService
	RewardService                = service.ServiceGroupApp.HouseServiceGroup.RewardService
	ShareService                 = service.ServiceGroupApp.HouseServiceGroup.ShareService
	ContactQuotaService          = service.ServiceGroupApp.HouseServiceGroup.ContactQuotaService
	userService                  = service.ServiceGroupApp.SystemServiceGroup.UserService
	StatisService                = service.ServiceGroupApp.HouseServiceGroup.StatisService
	IdentityService              = service.ServiceGroupApp.IdentityService
	MembershipEntitlementService = service.ServiceGroupApp.MembershipServiceGroup.EntitlementService
	MembershipProductService     = service.ServiceGroupApp.MembershipServiceGroup.ProductService
	CompanyService               = service.ServiceGroupApp.MembershipServiceGroup.CompanyService
	PopupAdService               = service.ServiceGroupApp.PopupServiceGroup.AdService
)
