package center

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type CenterRouter struct{}

func (s *CenterRouter) InitCenterRouter(Router *gin.RouterGroup) {
	//houseRouter := Router.Group("center")
	//wxUserApi := v1.ApiGroupApp.ApiCenterGroup.WxUserApi
	//{ // /api/center/verification
	//	//houseRouter.GET("login", wxUserApi.Login) // 创建
	//
	//}

}

func (s *CenterRouter) InitCenterAuthRouter(Router *gin.RouterGroup, publicRouter *gin.RouterGroup) {
	houseRouterRecord := Router.Group("center").Use(middleware.AgentOrSystemAuth(), middleware.OperationRecord())
	houseRouter := Router.Group("center").Use(middleware.AgentOrSystemAuth())
	public := publicRouter.Group("center")
	centerApi := v1.ApiGroupApp.ApiCenterGroup.WxUserApi
	resourceApi := v1.ApiGroupApp.ApiCenterGroup.HouseResourceApi
	xiaoQuApi := v1.ApiGroupApp.ApiCenterGroup.XiaoQuApi
	inviteApi := v1.ApiGroupApp.ApiCenterGroup.LandlordInviteApi
	landlordApi := v1.ApiGroupApp.ApiCenterGroup.LandlordResourceApi
	identityApi := v1.ApiGroupApp.ApiCenterGroup.IdentityApi
	membershipApi := v1.ApiGroupApp.ApiCenterGroup.MembershipApi
	companyApi := v1.ApiGroupApp.ApiCenterGroup.CompanyApi
	popupApi := v1.ApiGroupApp.ApiCenterGroup.PopupApi

	// 房东侧独立路由组，挂 LandlordAuth 中间件。
	// 和经纪人侧物理隔开：经纪人 token 到这里会被中间件拒掉，
	// 不依赖每个 handler 自己判身份。
	landlordRouter := Router.Group("landlord").Use(middleware.LandlordAuth())
	landlordCenterRouter := Router.Group("center").Use(middleware.LandlordAuth())
	sharedCenterRecordRouter := Router.Group("center").Use(middleware.AgentOrLandlordAuth(), middleware.OperationRecord())
	fileUploadApi := v1.ApiGroupApp.ExampleApiGroup.FileUploadAndDownloadApi

	{
		houseRouterRecord.GET("index", centerApi.WxProfile) //
		houseRouterRecord.GET("profile", centerApi.WxProfile)
		houseRouterRecord.POST("profile", centerApi.SetWxProfile)
		sharedCenterRecordRouter.POST("xiaoqu/list", xiaoQuApi.List)
		houseRouterRecord.GET("xiaoqu/show", xiaoQuApi.Show)
		public.GET("distance", xiaoQuApi.Distance)         //
		public.GET("distanceTree", xiaoQuApi.DistanceTree) //

		houseRouter.GET("test", resourceApi.Test) //
		public.GET("area", resourceApi.FilterArea)
		public.GET("options", resourceApi.FilterOptions)
		public.GET("/type/options", resourceApi.FilterTypeOptions)
		houseRouterRecord.POST("house/create", resourceApi.Create)
		houseRouterRecord.POST("/house/del", resourceApi.DeleteByUserId)
		public.GET("/house/view", resourceApi.View)
		public.GET("/house/shared", resourceApi.Shared)
		houseRouterRecord.GET("house/mobile", resourceApi.GetMobile)
		// 私有号码不能经过记录请求和响应正文的 OperationRecord。
		houseRouter.POST("house/private-phone", resourceApi.SetPrivateLandlordPhone)
		houseRouter.GET("house/private-phone", resourceApi.GetPrivateLandlordPhone)
		public.POST("/house/share/map", resourceApi.SharedMap)
		public.POST("/house/share/list", resourceApi.SharedMapList)
		houseRouterRecord.POST("house/share", resourceApi.CreateShare)
		houseRouter.POST("house/xiaoquAgg", resourceApi.ListByXiaoquAgg)
		houseRouter.POST("house/xiaoquPromotionAgg", resourceApi.ListByXiaoquPromotionAgg)
		houseRouter.POST("house/xiaoquAggList", resourceApi.ListByXiaoquAggList)
		houseRouterRecord.POST("house/listByXiaoqu", resourceApi.ListByXiaoquId)
		houseRouterRecord.POST("house/my", resourceApi.ListByUserId)
		houseRouter.POST("house/landlordDirect/list", resourceApi.LandlordDirectList)
		houseRouterRecord.POST("house/edit", resourceApi.Edit)
		houseRouterRecord.POST("upload", fileUploadApi.UploadFile1)
		houseRouterRecord.GET("favorite/add", resourceApi.FavoriteAdd)
		houseRouterRecord.GET("favorite/del", resourceApi.FavoriteDel)
		houseRouterRecord.POST("favorite/list", resourceApi.FavoriteList)
		houseRouterRecord.POST("house/state", resourceApi.States)
		houseRouterRecord.POST("house/refresh", resourceApi.Refresh)
		houseRouterRecord.POST("house/promote", resourceApi.Promote)
		houseRouterRecord.POST("house/call/token", resourceApi.CallToken)
		houseRouterRecord.POST("house/call", resourceApi.PlaceCall)

		// R-10/R-12：邀约。创建和取消是经纪人侧，挂鉴权组。
		houseRouterRecord.POST("invite/create", inviteApi.Create)
		houseRouterRecord.POST("invite/resubmit", inviteApi.ResubmitRejectedResource)
		houseRouterRecord.POST("invite/cancel", inviteApi.Cancel)
		houseRouter.GET("invite/list", inviteApi.InviteList)
		// 授权页是公开的：房东点分享卡片进来时还没有账号，
		// 不能要求先登录。身份校验靠分享 token 本身。
		public.GET("invite/public", inviteApi.Public)
		public.POST("invite/phone", inviteApi.PhoneAuth)
		landlordCenterRouter.POST("invite/authorize", inviteApi.Authorize)
		public.POST("invite/image", inviteApi.UploadImage)

		// 原型 17 / 17c / 17d：房东端房源管理。
		landlordRouter.POST("house/my", landlordApi.MyList)
		landlordRouter.POST("house/upload", landlordApi.Upload)
		landlordRouter.POST("house/edit", landlordApi.Edit)
		landlordRouter.POST("house/offShelf", landlordApi.OffShelf)
		landlordRouter.POST("house/onShelf", landlordApi.OnShelf)
		landlordRouter.GET("profile", landlordApi.Profile)
		landlordRouter.POST("logout", landlordApi.Logout)

		// 原型 10a / 10b / 17b：实名认证。
		// 两组走不同路由组，身份类型由 handler 按组写死，不从请求体读。
		houseRouter.POST("identity/verify", identityApi.Verify)
		houseRouterRecord.GET("identity/profile", identityApi.Profile)
		landlordRouter.POST("identity/verify", identityApi.LandlordVerify)
		landlordRouter.GET("identity/profile", identityApi.LandlordProfile)

		// 原型 13：会员中心。只有读接口——开通权益走后台线下收款登记（R-19）。
		houseRouter.GET("membership/center", membershipApi.Center)
		houseRouter.GET("membership/usage", membershipApi.Usage)
		houseRouter.GET("membership/feature", membershipApi.FeatureStatus)

		// 原型 01b：首页弹窗。经纪人和房东各自一组——
		// 受众隔离靠服务端从 token 判身份，不让前端传。
		// 不挂 OperationRecord：首页打开就会调，每次都写一条操作记录
		// 会让那张表被弹窗请求淹没，而展示记录本身已经存在 popup_ad_deliveries 里。
		houseRouter.GET("popup/active", popupApi.Active)
		houseRouter.POST("popup/close", popupApi.Close)
		landlordRouter.GET("popup/active", popupApi.Active)
		landlordRouter.POST("popup/close", popupApi.Close)

		// 公司查询及成员管理；加入公司由运营后台处理。
		houseRouter.GET("company/list", companyApi.SelectableList)
		houseRouterRecord.POST("company/apply", companyApi.Apply)
		houseRouter.GET("company/my", companyApi.My)
		houseRouter.GET("company/members", companyApi.Members)
		houseRouterRecord.POST("company/joinRequests", companyApi.JoinRequests)
		houseRouterRecord.POST("company/review", companyApi.Review)
		houseRouterRecord.POST("company/addMember", companyApi.DirectAddMember)
		houseRouterRecord.POST("company/removeMember", companyApi.RemoveMember)
		houseRouterRecord.GET("reward/recent", resourceApi.RewardRecent)
		houseRouterRecord.POST("reward/apply", resourceApi.RewardApply)
		houseRouterRecord.POST("reward/my/list", resourceApi.RewardMyApplyList)
		houseRouterRecord.POST("reward/publisher/list", resourceApi.RewardPublisherList)
		houseRouterRecord.POST("reward/publisher/action", resourceApi.RewardPublisherAction)

		//houseRouter.GET("incomeInfo", wxUserApi.GetIncomeInfo) //
	}

}
