package center

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 会员中心（原型 13）。
//
// 只有读接口。开通权益一律走后台的线下收款登记（R-19：不接线上支付），
// 所以这里没有任何写接口——前端不该有"立即购买"的下单动作，
// 点了之后是联系客服线下付款。

type MembershipApi struct{}

// Center
// @Tags      Membership
// @Summary   [新增] 会员中心
// @Description [新增接口] 一次返回当前会员、各权益总量/已用/剩余、批次明细、即将到期提醒、套餐对比和可购买的独立包。
// @Produce   application/json
// @Success   200   {object}  response.Response{data=object}  "会员中心"
// @Router    /center/membership/center [get]
func (a *MembershipApi) Center(c *gin.Context) {
	userID := utils.GetUserID(c)
	if userID == 0 {
		response.FailWithMessage("请先登录", c)
		return
	}

	view, err := MembershipEntitlementService.GetCenterView(userID)
	if err != nil {
		global.GVA_LOG.Error("获取会员中心失败!", zap.Uint("userID", userID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(view, "获取成功", c)
}

// Usage
// @Tags      Membership
// @Summary   [新增] 会员权益剩余量
// @Description [新增接口] 只返回各权益的总量、已用、剩余，以及会员额度和独立包额度分开的剩余量。比会员中心轻，供"我的房源"这类页面用。
// @Produce   application/json
// @Success   200   {object}  response.Response{data=object}  "权益剩余量"
// @Router    /center/membership/usage [get]
func (a *MembershipApi) Usage(c *gin.Context) {
	userID := utils.GetUserID(c)
	if userID == 0 {
		response.FailWithMessage("请先登录", c)
		return
	}

	summary, err := MembershipEntitlementService.Summary(userID)
	if err != nil {
		global.GVA_LOG.Error("获取权益剩余量失败!", zap.Uint("userID", userID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(summary, "获取成功", c)
}
