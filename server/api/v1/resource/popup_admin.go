package resource

import (
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	popupModel "github.com/flipped-aurora/gin-vue-admin/server/model/popup"
	popupService "github.com/flipped-aurora/gin-vue-admin/server/service/popup"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 后台弹窗配置（原型 01b，R-23，规格 8.2 的 /popup/admin/save）。

type PopupAdminApi struct{}
type popupModelResponse = popupModel.PopupAd

// popupSaveRequest 保存弹窗版本。
//
// 不复用 popupService.SaveRequest 做 binding：那个结构体带 OperatorID，
// 挂上 json tag 后前端就能传，等于让调用方自己声明自己是谁。
type popupSaveRequest struct {
	// Title 弹窗标题。
	Title string `json:"title" binding:"required"`
	// Lines 多行文本，Images 图片列表（原型 01b 的 content_lines + images）。
	Lines []string `json:"lines"`
	// Images 弹窗图片地址列表。
	Images []string `json:"images"`
	// Audience 受众：all / agent / landlord，空按 all 处理。
	Audience string `json:"audience"`
	// MaxShowCount 每人最多展示次数，0 表示每次打开都展示。
	MaxShowCount *int `json:"maxShowCount"`
	// Enabled 保存后是否启用该版本。
	Enabled bool `json:"enabled"`
	// StartsAt / EndsAt 投放时间窗口，格式 2006-01-02 15:04:05，可空。
	StartsAt string `json:"startsAt"`
	// EndsAt 投放结束时间，格式 2006-01-02 15:04:05，可空。
	EndsAt string `json:"endsAt"`
}

// PopupSave
// @Tags      PopupAdmin
// @Summary   [本期新增] 保存弹窗版本
// @Description 每次保存生成新版本，展示次数按版本重新计数（R-23）。启用新版本会自动停用旧版本。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      popupSaveRequest  true  "弹窗配置"
// @Success   200   {object}  response.Response{data=popupModelResponse}  "保存后的弹窗版本"
// @Router    /house/popup/save [post]
func (a *PopupAdminApi) PopupSave(c *gin.Context) {
	var req popupSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	startsAt, err := parseOptionalTime(req.StartsAt)
	if err != nil {
		response.FailWithMessage("投放开始时间格式应为 2006-01-02 15:04:05", c)
		return
	}
	endsAt, err := parseOptionalTime(req.EndsAt)
	if err != nil {
		response.FailWithMessage("投放结束时间格式应为 2006-01-02 15:04:05", c)
		return
	}
	maxShowCount := 1
	if req.MaxShowCount != nil {
		maxShowCount = *req.MaxShowCount
	}

	ad, err := PopupAdService.Save(popupService.SaveRequest{
		Title: req.Title,
		Content: popupService.Content{
			Lines:  req.Lines,
			Images: req.Images,
		},
		Audience:     req.Audience,
		MaxShowCount: maxShowCount,
		Enabled:      req.Enabled,
		StartsAt:     startsAt,
		EndsAt:       endsAt,
		OperatorID:   utils.GetUserID(c),
	})
	if err != nil {
		global.GVA_LOG.Error("保存弹窗版本失败", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(ad, "保存成功", c)
}

// PopupList
// @Tags      PopupAdmin
// @Summary   [本期新增] 弹窗版本列表
// @Description 按版本倒序返回历史配置。
// @Produce   application/json
// @Param     page      query  int  false  "页码"
// @Param     pageSize  query  int  false  "每页条数"
// @Success   200  {object}  response.Response{data=response.PageResult}  "版本列表"
// @Router    /house/popup/list [get]
func (a *PopupAdminApi) PopupList(c *gin.Context) {
	page, pageSize := parsePageQuery(c)

	list, total, err := PopupAdService.List(page, pageSize)
	if err != nil {
		global.GVA_LOG.Error("查询弹窗版本失败", zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	response.OkWithDetailed(response.PageResult{
		List:     list,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, "获取成功", c)
}

// popupToggleRequest 启用或停用某个版本。
type popupToggleRequest struct {
	// ID 要切换状态的弹窗版本 ID。
	ID uint `json:"id" binding:"required"`
	// Enabled 用指针：值类型的 false 和"没传"无法区分，
	// 前端漏传这个字段会被当成"停用"，把正在投的弹窗意外关掉。
	// Enabled 是否启用该版本。
	Enabled *bool `json:"enabled" binding:"required"`
}

// PopupToggle
// @Tags      PopupAdmin
// @Summary   [本期新增] 启用或停用弹窗版本
// @Description 启用某版本会自动停用其他版本——同一时间只有一个弹窗在投。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      popupToggleRequest  true  "弹窗版本和启用状态"
// @Success   200   {object}  response.Response  "操作结果"
// @Router    /house/popup/toggle [post]
func (a *PopupAdminApi) PopupToggle(c *gin.Context) {
	var req popupToggleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	err := PopupAdService.SetEnabled(req.ID, *req.Enabled, utils.GetUserID(c))
	if err != nil {
		global.GVA_LOG.Error("切换弹窗状态失败",
			zap.Uint("adID", req.ID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("操作成功", c)
}

// parseOptionalTime 解析可空的时间字符串。
//
// 用 ParseInLocation 而不是 Parse：后者按 UTC 解析，
// 运营填的"2026-11-20 00:00:00"会变成北京时间早上 8 点，
// 弹窗比预期晚 8 小时才开始投。
func parseOptionalTime(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation(time.DateTime, value, time.Local)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// parsePageQuery 从 query 取分页参数。
//
// 后台列表接口都用 query 传分页，而这个包里原有的接口是 POST + body。
// 两种并存是因为列表是只读的，GET 更符合语义，而且前端刷新不会弹
// "重新提交表单"的提示。
func parsePageQuery(c *gin.Context) (page int, pageSize int) {
	page, _ = strconv.Atoi(c.Query("page"))
	pageSize, _ = strconv.Atoi(c.Query("pageSize"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		// 上限 100 是防护：前端传 pageSize=100000 会把整张表读进内存。
		pageSize = 20
	}
	return page, pageSize
}
