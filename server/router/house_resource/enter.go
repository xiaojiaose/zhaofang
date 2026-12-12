package house_resource

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type ApiRouter struct{}

func (s *ApiRouter) InitApiRouter(Router *gin.RouterGroup) {
	//houseRouter := Router.Group("center")
	//wxUserApi := v1.ApiGroupApp.ApiCenterGroup.WxUserApi
	//{ // /api/center/verification
	//	//houseRouter.GET("login", wxUserApi.Login) // 创建
	//
	//}

}

func (s *ApiRouter) InitApiAuthRouter(Router *gin.RouterGroup) {
	houseRouter := Router.Group("house")
	houseRecordRouter := Router.Group("house").Use(middleware.OperationRecord())
	resourceApi := v1.ApiGroupApp.House
	statisApi := v1.ApiGroupApp.Statis
	xiaoQuApi := v1.ApiGroupApp.XiaoQu
	fileUploadApi := v1.ApiGroupApp.ExampleApiGroup.FileUploadAndDownloadApi
	membershipApi := v1.ApiGroupApp.MembershipAdmin
	popupApi := v1.ApiGroupApp.PopupAdmin
	featureApi := v1.ApiGroupApp.FeatureSwitch
	dashboardApi := v1.ApiGroupApp.Dashboard
	auditApi := v1.ApiGroupApp.Audit
	inviteAdminApi := v1.ApiGroupApp.InviteAdmin
	identityAdminApi := v1.ApiGroupApp.IdentityAdmin
	companyAdminApi := v1.ApiGroupApp.CompanyAdmin

	{
		houseRouter.POST("xiaoqu", xiaoQuApi.List)
		houseRouter.GET("area", resourceApi.FilterArea)
		houseRouter.GET("options", resourceApi.FilterOptions)
		houseRouter.GET("type/options", resourceApi.FilterTypeOptions)
		houseRecordRouter.POST("create", resourceApi.Create)
		houseRouter.GET("view", resourceApi.View)
		houseRecordRouter.POST("list", resourceApi.List)
		houseRecordRouter.POST("landlordDirect/list", resourceApi.LandlordDirectReviewList)
		houseRecordRouter.POST("landlordDirect/all", resourceApi.LandlordDirectAllList)
		houseRecordRouter.POST("landlordDirect/addWechat", resourceApi.LandlordDirectWechat)
		houseRecordRouter.POST("del", resourceApi.DeleteByUserId)
		houseRecordRouter.POST("my", resourceApi.ListByUserId)
		houseRecordRouter.POST("edit", resourceApi.Edit)
		houseRecordRouter.POST("batchUpload", resourceApi.BatchUpload)
		houseRouter.POST("upload", fileUploadApi.UploadFile1)
		houseRecordRouter.POST("approvalState", resourceApi.ApprovalStatus)
		houseRecordRouter.POST("state", resourceApi.States)
		houseRecordRouter.POST("reward/list", resourceApi.RewardAdminList)
		houseRecordRouter.POST("reward/action", resourceApi.RewardAdminAction)
		houseRecordRouter.POST("contactQuota/grant", resourceApi.ContactQuotaGrant)
		houseRecordRouter.POST("contactQuota/list", resourceApi.ContactQuotaList)
		houseRecordRouter.POST("landlordContactView/list", resourceApi.LandlordContactViewList)
		houseRecordRouter.POST("landlordContactView/action", resourceApi.LandlordContactViewAction)

		// R-19/R-21：线下收款登记是权益开通的唯一入口，小程序侧没有下单动作。
		// 全部挂 OperationRecord：这些操作会改用户的付费权益，必须留审计。
		houseRecordRouter.POST("membership/payment", membershipApi.PaymentRegister)
		houseRecordRouter.POST("membership/payment/cancel", membershipApi.PaymentCancel)
		houseRecordRouter.POST("membership/disable", membershipApi.DisableGrant)
		houseRecordRouter.POST("membership/payment/list", membershipApi.PaymentList)
		houseRouter.POST("membership/list", membershipApi.MemberList)
		houseRecordRouter.GET("membership/product/list", membershipApi.ProductList)
		houseRecordRouter.POST("membership/plan/save", membershipApi.PlanSave)
		houseRecordRouter.POST("membership/package/save", membershipApi.PackageSave)
		houseRecordRouter.GET("membership/user", membershipApi.UserEntitlement)

		// R-23：首页弹窗配置。挂 OperationRecord——
		// 弹窗是直接面向所有用户的内容，改了要能查出是谁改的。
		houseRecordRouter.POST("popup/save", popupApi.PopupSave)
		houseRecordRouter.GET("popup/list", popupApi.PopupList)
		houseRecordRouter.POST("popup/toggle", popupApi.PopupToggle)

		// R-22：功能开关。查询不挂 OperationRecord（只读，而且后台页面
		// 每次打开都会调），修改挂上——关停一个功能影响所有用户。
		houseRouter.GET("feature/list", featureApi.List)
		houseRecordRouter.POST("feature/toggle", featureApi.Toggle)

		// §10.2：数据中心。只读，不挂 OperationRecord——
		// 后台首页打开就会调，每次都写操作记录会把那张表淹掉。
		houseRouter.POST("statistics/dashboard", dashboardApi.Dashboard)

		// §8.2 操作记录、§10.3 留痕查询。全部只读，不挂 OperationRecord——
		// 给审计查询再写一条操作记录，查的人自己就成了最新一条记录。
		houseRouter.GET("audit/list", auditApi.List)
		houseRouter.GET("audit/timeline", auditApi.Timeline)
		// §10.1：索引同步状态，回答"这套房源为什么搜不到"。
		houseRouter.GET("audit/indexSyncStatus", auditApi.IndexSyncStatus)

		// §8.2 后台查询。列表只读不挂 OperationRecord，
		// 删除实名记录挂上——那是不可逆的操作。
		houseRouter.GET("invite/admin/list", inviteAdminApi.InviteList)
		houseRecordRouter.POST("invite/admin/qualification", inviteAdminApi.SetQualification)
		houseRouter.GET("identity/admin/list", identityAdminApi.IdentityList)
		houseRecordRouter.POST("identity/admin/delete", identityAdminApi.IdentityDelete)
		houseRouter.GET("company/admin/list", companyAdminApi.CompanyList)
		houseRouter.GET("company/admin/members", companyAdminApi.CompanyMembers)
		houseRecordRouter.POST("company/admin/joinRequests", companyAdminApi.CompanyJoinRequests)
		houseRecordRouter.POST("company/admin/review", companyAdminApi.CompanyReviewRequest)
		houseRecordRouter.POST("company/admin/create", companyAdminApi.CompanyCreate)
		houseRecordRouter.POST("company/admin/status", companyAdminApi.CompanyStatus)
		houseRecordRouter.POST("company/admin/member/invite", companyAdminApi.CompanyInviteMember)
		houseRecordRouter.POST("company/admin/member/remove", companyAdminApi.CompanyRemoveMember)
	}

	{
		houseRecordRouter.GET("/statis/view", statisApi.View)
		houseRecordRouter.POST("/statis/visit", statisApi.VisitRecord)
		houseRecordRouter.POST("/statis/list", statisApi.VisitHouse)
		houseRecordRouter.POST("/statis/all", statisApi.VisitHouse)
	}

}
