package center

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	humanService "github.com/flipped-aurora/gin-vue-admin/server/service/human"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 邀约和房东授权的接口（R-10 / R-12 / R-13）。

type LandlordInviteApi struct{}

// InviteCreateReq 经纪人创建邀约。
type InviteCreateReq struct {
	ResourceID uint `json:"resourceId" binding:"required"` // 房源ID
}

// Create
// @Tags      Center
// @Summary   [新增] 经纪人创建房东邀约
// @Description [新增接口] 为自己录入的房源草稿生成邀约和分享链接，48 小时有效。同一房源重复发起会作废上一个未授权的邀约。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      InviteCreateReq  true  "参数"
// @Success   200   {object}  response.Response{data=object}  "邀约编号和分享token"
// @Router    /center/invite/create [post]
func (a *LandlordInviteApi) Create(c *gin.Context) {
	var req InviteCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	// 用 GetAgentUserID 而不是 GetUserID：挡住房东 token。
	// 两张表的 ID 会撞，不检查身份类型等于让房东能以某个经纪人的名义发邀约。
	inviterID := utils.GetAgentUserID(c)
	if inviterID == 0 {
		response.FailWithMessage("请以经纪人身份登录", c)
		return
	}

	invite, token, err := InviteService.CreateInvite(inviterID, req.ResourceID)
	if err != nil {
		global.GVA_LOG.Error("创建邀约失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{
		"inviteNo":   invite.InviteNo,
		"inviteId":   invite.ID,
		"shareToken": token, // 只在这次返回，库里存哈希
		"expiresAt":  invite.ExpiresAt,
	}, "创建成功", c)
}

// Cancel
// @Tags      Center
// @Summary   [新增] 经纪人取消邀约
// @accept    application/json
// @Produce   application/json
// @Success   200
// @Router    /center/invite/cancel [post]
func (a *LandlordInviteApi) Cancel(c *gin.Context) {
	var req struct {
		ID uint `json:"id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	inviterID := utils.GetAgentUserID(c)
	if inviterID == 0 {
		response.FailWithMessage("请以经纪人身份登录", c)
		return
	}
	if err := InviteService.CancelInvite(inviterID, req.ID); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}

// Public
// @Tags      Center
// @Summary   [新增] 按分享token获取授权页数据
// @Description [新增接口] 公开接口，房东点分享卡片进来时调用，不需要登录。返回房源信息和邀约状态，不含任何手机号。
// @Produce   application/json
// @Param     token  query     string  true  "分享token"
// @Success   200   {object}  response.Response{data=object}  "授权页数据"
// @Router    /center/invite/public [get]
func (a *LandlordInviteApi) Public(c *gin.Context) {
	token := c.Query("token")
	invite, err := InviteService.FindByShareToken(token)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	resource, err := ResourceService.GetInfo(invite.ResourceID)
	if err != nil {
		response.FailWithMessage("房源信息不存在", c)
		return
	}

	// 授权前只显示待验证，不返回任何手机号（原型 16）。
	// 这是公开接口，谁拿到链接都能调，响应体里不能有联系方式。
	resource.Phone = ""
	response.OkWithDetailed(gin.H{
		"inviteNo":     invite.InviteNo,
		"status":       invite.Status,
		"expiresAt":    invite.ExpiresAt,
		"canAuthorize": houseService.CanAuthorizeInvite(invite),
		"resource": gin.H{
			"id":        resource.ID,
			"xiaoqu":    resource.Xiaoqu,
			"doorNo":    resource.DoorNo,
			"houseType": resource.HouseType,
			"rentType":  resource.RentType,
			"price":     resource.Price,
			"feature":   resource.Feature,
		},
	}, "获取成功", c)
}

// Authorize
// @Tags      Center
// @Summary   [新增] 房东授权房源
// @Description [新增接口] 公开接口，内含微信授权建号。校验 token 和 48 小时有效期；手机号已是经纪人账号时拒绝并把邀约置为 failed。授权成功后房源转入待审核，不直接上架。
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  response.Response{data=object}  "授权结果和房东token"
// @Router    /center/invite/authorize [post]
func (a *LandlordInviteApi) Authorize(c *gin.Context) {
	var req houseService.AuthorizeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	result, err := AuthorizationService.Authorize(req)
	if err != nil {
		// 角色冲突是预期的业务拒绝，不记 error 日志。
		if !errors.Is(err, humanService.ErrRoleConflictAgent) {
			global.GVA_LOG.Error("房东授权失败!", zap.Error(err))
		}
		response.FailWithMessage(err.Error(), c)
		return
	}

	// 签发房东 token，让他能直接进「我的房源」。
	token, err := issueLandlordToken(result.LandlordUserID, req.Openid, req.Mobile, req.Nickname)
	if err != nil {
		global.GVA_LOG.Error("房东token签发失败!", zap.Error(err))
		// 授权已经成功，token 失败不该让房东以为授权没成。
		// 让他重新登录即可。
		response.OkWithDetailed(gin.H{"result": result}, "授权成功，请重新登录查看房源", c)
		return
	}
	response.OkWithDetailed(gin.H{
		"result": result,
		"token":  token,
	}, "授权成功", c)
}
