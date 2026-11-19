package center

import (
	"errors"

	systemAPI "github.com/flipped-aurora/gin-vue-admin/server/api/v1/system"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	humanService "github.com/flipped-aurora/gin-vue-admin/server/service/human"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/silenceper/wechat/v2"
	"github.com/silenceper/wechat/v2/cache"
	miniConfig "github.com/silenceper/wechat/v2/miniprogram/config"
	"go.uber.org/zap"
)

// 邀约和房东授权的接口（R-10 / R-12 / R-13）。

type LandlordInviteApi struct{}

// InviteCreateReq 经纪人创建邀约。
type InviteCreateReq struct {
	ResourceID uint `json:"resourceId"` // 可选：已有未上架草稿
	houseService.InviteDraftRequest
}

// Create
// @Tags      Center
// @Summary   [本期新增] 经纪人创建房东邀约
// @Description 经纪人需实名且具备邀约资格；可传资源 ID 或提交房源草稿，分享 token 有效期 48 小时。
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

	var invite *house.LandlordInvite
	var token string
	var err error
	if req.ResourceID != 0 {
		invite, token, err = InviteService.CreateInvite(inviterID, req.ResourceID, req.PromiseAccepted)
	} else {
		invite, token, err = InviteService.CreateDraftInvite(inviterID, req.InviteDraftRequest)
	}
	if err != nil {
		global.GVA_LOG.Error("创建邀约失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{
		"inviteNo":   invite.InviteNo,
		"inviteId":   invite.ID,
		"resourceId": invite.ResourceID,
		"shareToken": token, // 只在这次返回，库里存哈希
		"expiresAt":  invite.ExpiresAt,
	}, "创建成功", c)
}

// Cancel
// @Tags      Center
// @Summary   [本期新增] 经纪人取消邀约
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
// @Summary   [本期新增] 按分享token获取授权页数据
// @Description 凭分享 token 回显邀约、房源和已有图片；不返回手机号。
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
			"id":          resource.ID,
			"xiaoqu":      resource.Xiaoqu,
			"doorNo":      resource.DoorNo,
			"houseType":   resource.HouseType,
			"rentType":    resource.RentType,
			"price":       resource.Price,
			"attachments": resource.Attachments,
			"feature":     resource.Feature,
		},
	}, "获取成功", c)
}

// Authorize
// @Tags      Center
// @Summary   [本期新增] 房东授权房源
// @Description 凭分享 token、openidCode 和 mobileCode 完成微信授权；attachments 可提交原图片或本邀约上传的图片，未传沿用，空对象清空，目前最多 9 张。授权后待审核。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      houseService.AuthorizeRequest  true  "房东授权参数"
// @Success   200   {object}  response.Response{data=object}  "授权结果和房东token"
// @Router    /center/invite/authorize [post]
func (a *LandlordInviteApi) Authorize(c *gin.Context) {
	var req houseService.AuthorizeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	if req.OpenidCode == "" || req.MobileCode == "" {
		response.FailWithMessage("请先完成微信登录和手机号授权", c)
		return
	}
	openid, mobile, err := resolveLandlordWxIdentity(req.OpenidCode, req.MobileCode)
	if err != nil {
		global.GVA_LOG.Error("微信身份验证失败", zap.Error(err))
		response.FailWithMessage("微信授权失败，请重试", c)
		return
	}
	req.Openid, req.Mobile = openid, mobile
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

// resolveLandlordWxIdentity exchanges both one-time codes with WeChat. Never
// trust an OpenID or phone number supplied directly by the caller.
var resolveLandlordWxIdentity = func(openidCode, mobileCode string) (string, string, error) {
	cfg := &miniConfig.Config{AppID: global.GVA_CONFIG.System.AppID, AppSecret: global.GVA_CONFIG.System.AppSecret, Cache: cache.NewMemory()}
	result, err := wechat.NewWechat().GetMiniProgram(cfg).GetAuth().Code2Session(openidCode)
	if err != nil || result.OpenID == "" {
		return "", "", errors.New("微信登录凭证无效")
	}
	token, err := systemAPI.GetAccessToken(cfg.AppID, cfg.AppSecret)
	if err != nil || token == "" {
		return "", "", errors.New("无法获取微信访问凭证")
	}
	phone, err := systemAPI.GetPhoneNumber(token, mobileCode)
	if err != nil || phone == "" {
		return "", "", errors.New("微信手机号授权凭证无效")
	}
	return result.OpenID, phone, nil
}
