package resource

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 邀约的后台查询（规格 §8.2 的 /invite/admin/list）。

type InviteAdminApi struct{}

type InviteQualificationRequest struct {
	// UserID 经纪人用户 ID。
	UserID uint `json:"userId" binding:"required"`
	// Enabled 是否允许该经纪人发起房东邀约。
	Enabled *bool `json:"enabled" binding:"required"`
}

type inviteAdminListResponse struct {
	// List 当前页邀约记录。
	List []houseService.InviteAdminItem `json:"list"`
	// Total 符合筛选条件的邀约总数。
	Total int64 `json:"total"`
	// Page 当前页码，从 1 开始。
	Page int `json:"page"`
	// PageSize 每页条数。
	PageSize int `json:"pageSize"`
	// Summary 所有邀约状态的数量汇总。
	Summary *houseService.InviteStatusSummary `json:"summary"`
}

// SetQualification
// @Tags InviteAdmin
// @Summary [本期新增] 设置经纪人的邀约资格
// @accept application/json
// @Produce application/json
// @Param data body InviteQualificationRequest true "资格设置"
// @Success 200 {object} response.Response
// @Router /house/invite/admin/qualification [post]
func (a *InviteAdminApi) SetQualification(c *gin.Context) {
	var req InviteQualificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	result := global.GVA_DB.Model(&system.SysUser{}).Where("id = ?", req.UserID).Update("can_invite_landlord", *req.Enabled)
	if result.Error != nil {
		response.FailWithMessage("设置失败", c)
		return
	}
	if result.RowsAffected == 0 {
		var count int64
		if err := global.GVA_DB.Model(&system.SysUser{}).Where("id = ?", req.UserID).Count(&count).Error; err != nil || count == 0 {
			response.FailWithMessage("用户不存在", c)
			return
		}
	}
	response.Ok(c)
}

// InviteList
// @Tags      InviteAdmin
// @Summary   [本期新增] 邀约列表（后台）
// @Description 按状态、邀约人、房源和时间区间翻邀约记录，同时返回各状态数量。过期（expired）与角色冲突失败（failed）分开统计，不合并（R-25）。时间区间为半开 [start, end)，日期格式 2006-01-02。
// @Produce   application/json
// @Param     status         query  string  false  "状态"
// @Param     inviterUserId  query  int     false  "邀约人 ID"
// @Param     resourceId     query  int     false  "房源 ID"
// @Param     xiaoqu         query  string  false  "小区名称"
// @Param     doorNo         query  string  false  "门牌号"
// @Param     authorizedPhone query string false  "房东授权手机号"
// @Param     inviterPhone   query  string  false  "邀约人手机号"
// @Param     start          query  string  false  "开始日期 2006-01-02"
// @Param     end            query  string  false  "结束日期 2006-01-02（含当日）"
// @Param     page           query  int     false  "页码"
// @Param     pageSize       query  int     false  "每页条数，上限 100"
// @Success   200  {object}  response.Response{data=inviteAdminListResponse}  "邀约列表与状态汇总"
// @Router    /house/invite/admin/list [get]
func (a *InviteAdminApi) InviteList(c *gin.Context) {
	start, end, err := parseDateRangeQuery(c)
	if err != nil {
		response.FailWithMessage("日期格式应为 2006-01-02", c)
		return
	}

	page, pageSize := parsePageQuery(c)
	q := houseService.InviteAdminQuery{
		Status:          c.Query("status"),
		InviterUserID:   uintQuery(c, "inviterUserId"),
		ResourceID:      uintQuery(c, "resourceId"),
		Xiaoqu:          c.Query("xiaoqu"),
		DoorNo:          c.Query("doorNo"),
		AuthorizedPhone: c.Query("authorizedPhone"),
		InviterPhone:    c.Query("inviterPhone"),
		Start:           start,
		End:             end,
		Page:            page,
		PageSize:        pageSize,
	}

	rawList, total, err := LandlordInviteService.AdminList(q)
	if err != nil {
		global.GVA_LOG.Error("查询邀约列表失败", zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	list, err := LandlordInviteService.BuildAdminItems(rawList)
	if err != nil {
		global.GVA_LOG.Error("组装邀约列表详情失败", zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}

	// 状态汇总用不带 status / resourceId 的条件：
	// 顶部的状态分布要显示"全部状态各有多少"，
	// 带上 status 筛选之后其他状态会全是 0，那个数字没有意义。
	summary, err := LandlordInviteService.StatusSummary(houseService.InviteAdminQuery{
		InviterUserID: q.InviterUserID,
		Xiaoqu:        q.Xiaoqu, DoorNo: q.DoorNo, AuthorizedPhone: q.AuthorizedPhone, InviterPhone: q.InviterPhone,
		Start: q.Start,
		End:   q.End,
	})
	if err != nil {
		// 汇总失败不挡列表：列表是主体内容，
		// 顶部的状态分布拿不到时留空比整页报错好。
		global.GVA_LOG.Error("统计邀约状态失败", zap.Error(err))
		summary = &houseService.InviteStatusSummary{}
	}

	response.OkWithData(gin.H{
		"list":     list,
		"total":    total,
		"page":     q.Page,
		"pageSize": q.PageSize,
		"summary":  summary,
	}, c)
}
