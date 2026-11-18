package resource

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 公司的后台查询（规格 §8.2 的 /company/admin/list）。

type CompanyAdminApi struct{}

// CompanyList
// @Tags      CompanyAdmin
// @Summary   [新增] 公司列表（后台）
// @Description [新增接口] 按公司名和状态翻公司列表，带各公司成员数。status 为空时返回全部状态（含停用）——后台必须能找到停用的公司，不然停用之后就没法重新启用。这一点和经纪人侧的可选公司列表不同，那里只返回启用中的（R-27）。
// @Produce   application/json
// @Param     keyword   query  string  false  "公司名模糊匹配"
// @Param     status    query  string  false  "状态，空=全部"
// @Param     page      query  int     false  "页码"
// @Param     pageSize  query  int     false  "每页条数，上限 100"
// @Success   200  {object}  response.Response{data=object}  "公司列表"
// @Router    /house/company/admin/list [get]
func (a *CompanyAdminApi) CompanyList(c *gin.Context) {
	page, pageSize := parsePageQuery(c)
	q := membershipService.CompanyAdminQuery{
		Keyword:  c.Query("keyword"),
		Status:   c.Query("status"),
		Page:     page,
		PageSize: pageSize,
	}

	list, total, err := CompanyService.AdminList(q)
	if err != nil {
		global.GVA_LOG.Error("查询公司列表失败", zap.Error(err))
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
