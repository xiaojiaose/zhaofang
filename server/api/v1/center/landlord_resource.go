package center

import (
	exampleAPI "github.com/flipped-aurora/gin-vue-admin/server/api/v1/example"
	systemAPI "github.com/flipped-aurora/gin-vue-admin/server/api/v1/system"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"time"
)

// 房东端房源管理（原型 17 / 17c / 17d）。
//
// 这组接口全部挂在 LandlordAuth 路由组下，所以到这里时身份已经是房东。
// 但仍然用 GetLandlordUserID 取 ID 而不是 GetUserID：
// 中间件保证了身份，访问器保证取到的是 wx_users.id。
// 两道各管一件事，少任何一道都会出问题。

type LandlordResourceApi struct{}

// Upload uploads an image for the authenticated landlord's house editing flow.
// @Tags Landlord
// @Summary 房东编辑房源图片上传
// @Security ApiKeyAuth
// @Accept multipart/form-data
// @Produce application/json
// @Param file formData file true "房源图片"
// @Success 200 {object} response.Response
// @Router /landlord/house/upload [post]
func (a *LandlordResourceApi) Upload(c *gin.Context) {
	(&exampleAPI.FileUploadAndDownloadApi{}).UploadFile1(c)
}

type landlordProfileResponse struct {
	// IdentityStatus 实名状态。
	IdentityStatus string `json:"identityStatus"`
	// IdentityVerified 是否已通过实名核验。
	IdentityVerified bool `json:"identityVerified"`
	// PublicPhoneMasked 房东公开手机号的脱敏值。
	PublicPhoneMasked string `json:"publicPhoneMasked"`
	// FirstAuthorizedAt 首次授权发布房源的时间；尚未授权时为 null。
	FirstAuthorizedAt *time.Time `json:"firstAuthorizedAt"`
}

// Logout
// @Tags Landlord
// @Summary [本期新增] 房东退出登录
// @Description 作废当前房东 token。
// @Produce application/json
// @Success 200 {object} response.Response
// @Router /landlord/logout [post]
func (a *LandlordResourceApi) Logout(c *gin.Context) {
	(&systemAPI.JwtApi{}).JsonInBlacklist(c)
}

// MyList
// @Tags      Landlord
// @Summary   [本期新增] 房东查看自己的房源列表
// @Description 只返回该房东名下的直租房源，带派生状态标签（待审核/已上架/已下架/未通过）和佣金信息。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.PageInfo  true  "分页参数"
// @Success   200   {object}  response.Response{data=response.PageResult{list=[]houseService.LandlordResourceItem}}  "房东房源列表"
// @Router    /landlord/house/my [post]
func (a *LandlordResourceApi) MyList(c *gin.Context) {
	var req request.PageInfo
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	landlordID := utils.GetLandlordUserID(c)
	list, total, err := LandlordResourceService.GetMyResources(landlordID, req.Page, req.PageSize)
	if err != nil {
		global.GVA_LOG.Error("获取房东房源列表失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(response.PageResult{
		List:     list,
		Total:    total,
		Page:     req.Page,
		PageSize: req.PageSize,
	}, "获取成功", c)
}

// Edit
// @Tags      Landlord
// @Summary   [本期新增] 房东编辑自己的房源
// @Description 房东可修改本人房源租金、图片（最多 6 张）及佣金；保存不改变房源上下架及审核状态。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      houseService.LandlordEditRequest  true  "参数"
// @Success   200
// @Router    /landlord/house/edit [post]
func (a *LandlordResourceApi) Edit(c *gin.Context) {
	var req houseService.LandlordEditRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	landlordID := utils.GetLandlordUserID(c)
	if err := LandlordResourceService.EditResource(landlordID, req); err != nil {
		global.GVA_LOG.Error("房东编辑房源失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("保存成功", c)
}

// OffShelf
// @Tags      Landlord
// @Summary   [本期新增] 房东下架自己的房源
// @Description 签约周期必选（not_rent/one_month/two_months/three_months/four_months/five_months/six_months/seven_months/eight_months/nine_months/ten_months/eleven_months/one_year/over_1_year）。under_1_year 为旧版兼容值。下架后房源移出直租池、虚拟号立即失效、未使用的呼叫凭证作废。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      houseService.LandlordOffShelfRequest  true  "参数"
// @Success   200
// @Router    /landlord/house/offShelf [post]
func (a *LandlordResourceApi) OffShelf(c *gin.Context) {
	var req houseService.LandlordOffShelfRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	landlordID := utils.GetLandlordUserID(c)
	if err := LandlordResourceService.OffShelf(landlordID, req); err != nil {
		global.GVA_LOG.Error("房东下架房源失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("下架成功", c)
}

// OnShelf
// @Tags      Landlord
// @Summary   [本期新增] 房东重新上架自己的房源
// @Description 只能重新上架审核通过且已下架的本人房东直租房源，不需要重新审核，也不占经纪人上架额度。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      houseService.LandlordOnShelfRequest  true  "参数"
// @Success   200
// @Router    /landlord/house/onShelf [post]
func (a *LandlordResourceApi) OnShelf(c *gin.Context) {
	var req houseService.LandlordOnShelfRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	landlordID := utils.GetLandlordUserID(c)
	if err := LandlordResourceService.OnShelf(landlordID, req); err != nil {
		global.GVA_LOG.Error("房东重新上架房源失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("上架成功", c)
}

// Profile
// @Tags      Landlord
// @Summary   [本期新增] 房东查看自己的档案
// @Description 返回实名状态和脱敏后的对外电话，不返回对外电话明文。
// @Produce   application/json
// @Success   200   {object}  response.Response{data=landlordProfileResponse}  "房东档案"
// @Router    /landlord/profile [get]
func (a *LandlordResourceApi) Profile(c *gin.Context) {
	landlordID := utils.GetLandlordUserID(c)
	if landlordID == 0 {
		response.FailWithMessage("请以业主身份登录", c)
		return
	}

	profile, err := LandlordResourceService.GetProfile(landlordID)
	if err != nil {
		global.GVA_LOG.Error("获取房东档案失败!", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	// 只回脱敏值和状态。明文字段在 model 上已经是 json:"-"，
	// 这里再显式挑字段返回，双重保险。
	response.OkWithDetailed(landlordProfileResponse{
		IdentityStatus: profile.IdentityStatus, IdentityVerified: profile.IsIdentityVerified(),
		PublicPhoneMasked: profile.PublicPhoneMasked, FirstAuthorizedAt: profile.FirstAuthorizedAt,
	}, "获取成功", c)
}
