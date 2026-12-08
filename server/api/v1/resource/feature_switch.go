package resource

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/feature"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 功能开关（R-22，规格 8.2 的 /feature-switches）。

type FeatureSwitchApi struct{}
type featureSwitchListResponse []feature.FeatureSwitch

// List
// @Tags      FeatureSwitch
// @Summary   [本期新增] 查询功能开关
// @Description 返回全部开关。数据库里没有记录的键用代码里的默认值补齐，所以列表永远是完整的。
// @Produce   application/json
// @Success   200  {object}  response.Response{data=[]feature.FeatureSwitch}  "开关列表"
// @Router    /house/feature/list [get]
func (a *FeatureSwitchApi) List(c *gin.Context) {
	list, err := FeatureSwitchService.List()
	if err != nil {
		global.GVA_LOG.Error("查询功能开关失败", zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	response.OkWithData(list, c)
}

// featureToggleRequest 修改开关状态。
type featureToggleRequest struct {
	// Key 功能开关键。
	Key string `json:"key" binding:"required"`
	// Enabled 用指针：值类型的 false 和"没传"无法区分，
	// 前端漏传这个字段会被当成"关闭"，把正在用的功能意外关停。
	// Enabled 是否启用该功能。
	Enabled *bool `json:"enabled" binding:"required"`
}

// Toggle
// @Tags      FeatureSwitch
// @Summary   [本期新增] 修改功能开关
// @Description 关闭只拒绝新操作，不影响已有记录（R-22）。修改会写审计。改动在本实例立即生效，其他实例最多 30 秒。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      featureToggleRequest  true  "开关标识和状态"
// @Success   200   {object}  response.Response  "操作结果"
// @Router    /house/feature/toggle [post]
func (a *FeatureSwitchApi) Toggle(c *gin.Context) {
	var req featureToggleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	err := FeatureSwitchService.SetEnabled(req.Key, *req.Enabled, utils.GetUserID(c))
	if err != nil {
		global.GVA_LOG.Error("修改功能开关失败",
			zap.String("key", req.Key), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("操作成功", c)
}
