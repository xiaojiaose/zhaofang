package center

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	humanService "github.com/flipped-aurora/gin-vue-admin/server/service/human"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 实名认证（原型 10a / 10b，R-17）。
//
// 经纪人和房东共用这组接口的服务层，但走不同的路由组：
// 经纪人在 /center 下（身份来自 sys_users），房东在 /landlord 下（wx_users）。
// 身份类型不能让前端传——那等于让调用方自己声明自己是谁。

type IdentityApi struct{}

// identitySubmitRequest 实名提交参数。
//
// 不复用 humanService.SubmitRequest 做 binding：那个结构体带 UserID 和
// IdentityType，一旦挂上 json tag，前端就能传。这两个值必须由服务端从
// token 里取，所以请求体里只收姓名和证件号。
type identitySubmitRequest struct {
	// RealName 身份证上的真实姓名。
	RealName string `json:"realName" binding:"required"`
	// IDNumber 身份证号码。
	IDNumber string `json:"idNumber" binding:"required"`
}

type identitySubmitResponse struct {
	// Verified 本次实名核验是否通过。
	Verified bool `json:"verified"`
	// Status 核验状态。
	Status string `json:"status"`
	// RealNameMasked 脱敏后的姓名。
	RealNameMasked string `json:"realNameMasked"`
	// MaskedIDNumber 脱敏后的身份证号码。
	MaskedIDNumber string `json:"maskedIdNumber"`
	// VerifiedAt 核验通过时间；未通过时为 null。
	VerifiedAt *time.Time `json:"verifiedAt"`
}

// Verify
// @Tags      Identity
// @Summary   [本期新增] 提交实名核验（经纪人）
// @Description 经纪人提交真实姓名及身份证号，先校验格式，再调用实名服务；核验成功才标记实名。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      identitySubmitRequest  true  "真实姓名和身份证号"
// @Success   200   {object}  response.Response{data=identitySubmitResponse}  "脱敏核验结果"
// @Router    /center/identity/verify [post]
func (a *IdentityApi) Verify(c *gin.Context) {
	a.submit(c, utils.GetUserID(c), human.IdentityTypeAgent)
}

// Profile
// @Tags      Identity
// @Summary   [本期新增] 查看实名档案（经纪人）
// @Description 返回脱敏姓名、脱敏证件号、核验方式和核验时间。档案不可编辑。
// @Produce   application/json
// @Success   200   {object}  response.Response{data=humanService.IdentityProfile}  "脱敏实名档案"
// @Router    /center/identity/profile [get]
func (a *IdentityApi) Profile(c *gin.Context) {
	a.profile(c, utils.GetUserID(c), human.IdentityTypeAgent)
}

// LandlordVerify
// @Tags      Landlord
// @Summary   [本期新增] 提交实名核验（房东）
// @Description 房东提交真实姓名及身份证号进行实名核验；房东授权发布不强制实名。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      identitySubmitRequest  true  "真实姓名和身份证号"
// @Success   200   {object}  response.Response{data=identitySubmitResponse}  "脱敏核验结果"
// @Router    /landlord/identity/verify [post]
func (a *IdentityApi) LandlordVerify(c *gin.Context) {
	a.submit(c, utils.GetLandlordUserID(c), human.IdentityTypeLandlord)
}

// LandlordProfile
// @Tags      Landlord
// @Summary   [本期新增] 查看实名档案（房东）
// @Description 返回脱敏姓名、脱敏证件号、核验方式和核验时间。
// @Produce   application/json
// @Success   200   {object}  response.Response{data=humanService.IdentityProfile}  "脱敏实名档案"
// @Router    /landlord/identity/profile [get]
func (a *IdentityApi) LandlordProfile(c *gin.Context) {
	a.profile(c, utils.GetLandlordUserID(c), human.IdentityTypeLandlord)
}

// submit 两端共用的提交逻辑。
//
// 身份类型由调用方（上面四个 handler）按路由组写死，不从请求体读。
func (a *IdentityApi) submit(c *gin.Context, userID uint, identityType string) {
	var req identitySubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if userID == 0 {
		response.FailWithMessage("请先登录", c)
		return
	}

	record, err := IdentityService.Submit(humanService.SubmitRequest{
		UserID:       userID,
		IdentityType: identityType,
		RealName:     req.RealName,
		IDNumber:     req.IDNumber,
	})
	if err != nil {
		// 日志不带 req：那里有证件号原文和姓名。
		// 只记用户 ID 和身份类型，足够定位是谁的哪次提交。
		global.GVA_LOG.Error("实名核验失败!",
			zap.Uint("userID", userID),
			zap.String("identityType", identityType),
			zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}

	// 只回脱敏值。record 上的 RealName 打了 json:"-"，
	// 这里仍然显式挑字段，不把整个结构体丢出去。
	response.OkWithDetailed(identitySubmitResponse{
		Verified: record.IsVerified(), Status: record.Result,
		RealNameMasked: record.RealNameMasked, MaskedIDNumber: record.MaskedIDNumber, VerifiedAt: record.VerifiedAt,
	}, "实名核验通过", c)
}

// profile 两端共用的档案查询。
func (a *IdentityApi) profile(c *gin.Context, userID uint, identityType string) {
	if userID == 0 {
		response.FailWithMessage("请先登录", c)
		return
	}
	profile, err := IdentityService.GetProfile(userID, identityType)
	if err != nil {
		global.GVA_LOG.Error("获取实名档案失败!",
			zap.Uint("userID", userID),
			zap.String("identityType", identityType),
			zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	response.OkWithDetailed(profile, "获取成功", c)
}
