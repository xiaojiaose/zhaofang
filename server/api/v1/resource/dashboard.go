package resource

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	statisticsService "github.com/flipped-aurora/gin-vue-admin/server/service/statistics"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 数据中心（规格 §10.2，R-25 / R-26，接口草案 /statistics/dashboard）。

type DashboardApi struct{}

// dashboardRequest 统计区间。
//
// 日期用 2006-01-02 格式的字符串，不收时间戳：
// 运营在后台选的是日期而不是时刻，收时间戳会让前端自己决定
// "一天从几点开始"，而那个判断应该由服务端统一。
type dashboardRequest struct {
	// Start 开始日期（含）。
	Start string `json:"start" binding:"required"`
	// End 结束日期（含）。
	//
	// 对运营来说"11月1日到11月30日"是包含 30 日的，
	// 所以这里收到的是闭区间右端点，服务端加一天转成半开区间。
	// 让前端传 12月1日 也能工作，但没人会那么填。
	End string `json:"end" binding:"required"`
}

// Dashboard
// @Tags      Statistics
// @Summary   [本期新增] 数据中心统计
// @Description 按日期区间返回新增/活跃经纪人、新增房源、浏览、联系方式点击、邀约发出/授权/过期、有效会员和收款汇总。邀约过期只算 expired，角色冲突的 failed 不计入（R-25）。收款只汇总有效的后台登记记录（R-26）。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      dashboardRequest  true  "开始和结束日期，格式 2006-01-02"
// @Success   200   {object}  response.Response{data=statisticsService.Dashboard}  "统计结果"
// @Router    /house/statistics/dashboard [post]
func (a *DashboardApi) Dashboard(c *gin.Context) {
	var req dashboardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	// ParseInLocation 而不是 Parse：后者按 UTC 解析，
	// 运营选的 11月1日 会变成北京时间 11月1日 08:00，
	// 当天早上 8 点前的数据全部落到前一天去。
	start, err := time.ParseInLocation(time.DateOnly, req.Start, time.Local)
	if err != nil {
		response.FailWithMessage("开始日期格式应为 2006-01-02", c)
		return
	}
	end, err := time.ParseInLocation(time.DateOnly, req.End, time.Local)
	if err != nil {
		response.FailWithMessage("结束日期格式应为 2006-01-02", c)
		return
	}
	if end.Before(start) {
		response.FailWithMessage("结束日期不能早于开始日期", c)
		return
	}

	// 闭区间右端点转半开：运营填的 11月30日 要包含那一整天，
	// 所以查询区间是 [11月1日 00:00, 12月1日 00:00)。
	// R-25 要求日期按半开区间，服务层接收的就是半开区间。
	end = end.AddDate(0, 0, 1)

	result, err := DashboardService.Get(statisticsService.DashboardRange{
		Start: start,
		End:   end,
	})
	if err != nil {
		global.GVA_LOG.Error("查询数据中心统计失败",
			zap.String("start", req.Start),
			zap.String("end", req.End),
			zap.Error(err))
		response.FailWithMessage("统计失败", c)
		return
	}
	response.OkWithData(result, c)
}
