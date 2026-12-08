package center

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/popup"
	popupService "github.com/flipped-aurora/gin-vue-admin/server/service/popup"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 首页弹窗投放（原型 01b，R-23）。

type PopupApi struct{}
type activePopupResponse = popupService.ActiveAd

// audienceOf 把 token 里的身份类型映射成弹窗受众值。
//
// 为什么要映射：token 里经纪人的类型是 "wx"（历史字面量，改了会让
// 所有已登录用户掉线），而弹窗受众用的是 "agent"。
// 直接拿 token 里的值去比对受众，经纪人端的弹窗永远匹配不上，
// 而且不报错——运营会看到"配了弹窗但不弹"。
func audienceOf(c *gin.Context) string {
	if utils.GetClaimType(c) == utils.ClaimTypeLandlord {
		return popup.AudienceLandlord
	}
	return popup.AudienceAgent
}

// Active
// @Tags      Popup
// @Summary   [本期新增] 获取当前可展示的弹窗
// @Description 按受众和每人展示次数筛选。返回 null 表示不弹。同一会话重复调用不重复计数。
// @Produce   application/json
// @Param     sessionId  query  string  false  "本次打开的会话标识，不传则服务端生成"
// @Success   200  {object}  response.Response{data=activePopupResponse}  "弹窗内容，data 为 null 表示不弹"
// @Router    /center/popup/active [get]
func (a *PopupApi) Active(c *gin.Context) {
	userID := utils.GetUserID(c)
	sessionID := c.Query("sessionId")

	ad, err := PopupAdService.Active(userID, audienceOf(c), sessionID)
	if err != nil {
		global.GVA_LOG.Error("获取弹窗失败",
			zap.Uint("userID", userID), zap.Error(err))
		// 弹窗拿不到不该影响首页。返回空而不是错误——
		// 前端收到错误码通常会弹个 toast，而用户完全不关心
		// "弹窗接口失败了"这件事。
		response.OkWithData(nil, c)
		return
	}
	response.OkWithData(ad, c)
}

// popupCloseRequest 关闭弹窗参数。
type popupCloseRequest struct {
	// Version 弹窗版本号。
	Version int `json:"version" binding:"required"`
	// SessionID 获取弹窗时返回的会话标识。
	SessionID string `json:"sessionId" binding:"required"`
}

// Close
// @Tags      Popup
// @Summary   [本期新增] 记录用户关闭弹窗
// @Description 用会话标识定位展示记录。幂等，重复调用不报错。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      popupCloseRequest  true  "弹窗版本和会话标识"
// @Success   200   {object}  response.Response  "记录成功"
// @Router    /center/popup/close [post]
func (a *PopupApi) Close(c *gin.Context) {
	var req popupCloseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	userID := utils.GetUserID(c)
	if err := PopupAdService.Close(userID, req.Version, req.SessionID); err != nil {
		global.GVA_LOG.Error("记录弹窗关闭失败",
			zap.Uint("userID", userID), zap.Error(err))
		response.FailWithMessage("记录失败", c)
		return
	}
	response.OkWithMessage("已记录", c)
}
