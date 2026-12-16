package resource

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	humanService "github.com/flipped-aurora/gin-vue-admin/server/service/human"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 实名记录的后台查询与删除（规格 §8.2 的 /identity/admin/list、/identity/admin/delete）。

type IdentityAdminApi struct{}
type identityVerificationResponse = human.IdentityVerification

// IdentityList
// @Tags      IdentityAdmin
// @Summary   [本期新增] 实名记录列表（后台）
// @Description 按用户、身份类型、认证结果、脱敏姓名和时间区间翻实名记录。返回脱敏姓名、脱敏证件号和对应账号手机号；真实姓名字段不会返回，证件号明文从未入库。
// @Produce   application/json
// @Param     userId        query  string  false  "用户 ID"
// @Param     identityType  query  string  false  "身份类型：agent/landlord"
// @Param     result        query  string  false  "认证结果"
// @Param     keyword       query  string  false  "脱敏姓名前缀，如「张」"
// @Param     start         query  string  false  "开始日期 2006-01-02"
// @Param     end           query  string  false  "结束日期 2006-01-02（含当日）"
// @Param     page          query  int     false  "页码"
// @Param     pageSize      query  int     false  "每页条数，上限 100"
// @Success   200  {object}  response.Response{data=response.PageResult{list=[]human.IdentityVerification}}  "实名记录列表"
// @Router    /house/identity/admin/list [get]
func (a *IdentityAdminApi) IdentityList(c *gin.Context) {
	start, end, err := parseDateRangeQuery(c)
	if err != nil {
		response.FailWithMessage("日期格式应为 2006-01-02", c)
		return
	}

	page, pageSize := parsePageQuery(c)
	q := humanService.IdentityAdminQuery{
		UserID:       uintQuery(c, "userId"),
		IdentityType: c.Query("identityType"),
		Result:       c.Query("result"),
		Keyword:      c.Query("keyword"),
		Start:        start,
		End:          end,
		Page:         page,
		PageSize:     pageSize,
	}

	list, total, err := IdentityService.AdminList(q)
	if err != nil {
		global.GVA_LOG.Error("查询实名记录失败", zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	response.OkWithData(gin.H{
		"list":     list,
		"total":    total,
		"page":     q.Page,
		"pageSize": q.PageSize,
	}, c)
}

// IdentityDelete
// @Tags      IdentityAdmin
// @Summary   [本期新增] 删除实名记录（后台）
// @Description 删除一条实名记录，供运营处理认证错误。操作人取自登录态，不读请求体——请求体里的操作人可以被伪造，审计里就会记成别人干的。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.GetById  true  "实名记录 ID"
// @Success   200   {object}  response.Response{msg=string}  "删除成功"
// @Router    /house/identity/admin/delete [post]
func (a *IdentityAdminApi) IdentityDelete(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	// 负数挡在转 uint 之前：req.ID 是 int，-1 转成 uint 会变成
	// 一个巨大的数，服务层的 recordID == 0 校验拦不住它，
	// 最后变成一条"记录不存在"的报错，看不出是参数非法。
	if req.ID <= 0 {
		response.FailWithMessage("请指定实名记录", c)
		return
	}

	// 操作人必须来自 token。实名记录的删除要留痕，
	// 操作人读请求体等于让调用方自己填"是谁删的"。
	if err := IdentityService.DeleteRecord(uint(req.ID), utils.GetUserID(c)); err != nil {
		global.GVA_LOG.Error("删除实名记录失败",
			zap.Int("id", req.ID),
			zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}
