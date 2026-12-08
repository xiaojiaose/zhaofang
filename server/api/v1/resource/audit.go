package resource

import (
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	searchModel "github.com/flipped-aurora/gin-vue-admin/server/model/search"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 操作记录查询（规格 §8.2，§10.3 授权与下架留痕）。

type AuditApi struct{}

type auditTimelineResponse struct {
	List []auditModel.AuditEvent `json:"list"`
}
type resourceIndexSyncResponse = searchModel.ResourceIndexSync

// parseDateRangeQuery 从 query 取 start / end 日期区间，转成半开 [start, end)。
//
// 收日期而不是时刻：后台筛选框选的是日期。运营填的 end 是闭区间右端点
// （"到 11月30日"包含整个 30 日），所以这里加一天转成半开——
// 和数据中心统计同一个口径，避免同一个日期在两个页面上算出不同的数。
//
// 格式错误时返回 error 让调用方报错，而不是静默忽略：
// 把筛选条件悄悄丢掉会让运营以为自己看到的是筛选后的结果。
func parseDateRangeQuery(c *gin.Context) (*time.Time, *time.Time, error) {
	var start, end *time.Time

	if v := c.Query("start"); v != "" {
		t, err := time.ParseInLocation(time.DateOnly, v, time.Local)
		if err != nil {
			return nil, nil, err
		}
		start = &t
	}
	if v := c.Query("end"); v != "" {
		t, err := time.ParseInLocation(time.DateOnly, v, time.Local)
		if err != nil {
			return nil, nil, err
		}
		t = t.AddDate(0, 0, 1)
		end = &t
	}
	return start, end, nil
}

// uintQuery 从 query 取无符号整数，取不到或非法时返回 0（当作未传）。
func uintQuery(c *gin.Context, key string) uint {
	v, err := strconv.ParseUint(c.Query(key), 10, 64)
	if err != nil {
		return 0
	}
	return uint(v)
}

// List
// @Tags      Audit
// @Summary   [本期新增] 操作记录列表
// @Description 按对象、事件类型、操作人、来源和时间区间翻审计记录。objectId 需配合 objectType 使用，单传 ID 会被忽略（各表 ID 不通用）。时间区间为半开 [start, end)，日期格式 2006-01-02。
// @Produce   application/json
// @Param     objectType  query  string  false  "对象类型"
// @Param     objectId    query  int     false  "对象 ID，需配合 objectType"
// @Param     eventType   query  string  false  "事件类型"
// @Param     operatorId  query  int     false  "操作人 ID"
// @Param     source      query  string  false  "来源：api/admin/timer/migrate"
// @Param     reason      query  string  false  "原因"
// @Param     requestId   query  string  false  "请求 ID"
// @Param     start       query  string  false  "开始日期 2006-01-02"
// @Param     end         query  string  false  "结束日期 2006-01-02（含当日）"
// @Param     page        query  int     false  "页码"
// @Param     pageSize    query  int     false  "每页条数，上限 200"
// @Success   200  {object}  response.Response{data=response.PageResult{list=[]auditModel.AuditEvent}}  "操作记录"
// @Router    /house/audit/list [get]
func (a *AuditApi) List(c *gin.Context) {
	start, end, err := parseDateRangeQuery(c)
	if err != nil {
		response.FailWithMessage("日期格式应为 2006-01-02", c)
		return
	}

	page, pageSize := parsePageQuery(c)
	req := auditService.QueryRequest{
		ObjectType: c.Query("objectType"),
		ObjectID:   uintQuery(c, "objectId"),
		EventType:  c.Query("eventType"),
		OperatorID: uintQuery(c, "operatorId"),
		Source:     c.Query("source"),
		Reason:     c.Query("reason"),
		RequestID:  c.Query("requestId"),
		Start:      start,
		End:        end,
		Page:       page,
		PageSize:   pageSize,
	}

	list, total, err := AuditQueryService.Query(req)
	if err != nil {
		global.GVA_LOG.Error("查询操作记录失败", zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	response.OkWithData(gin.H{
		"list":     list,
		"total":    total,
		"page":     req.Page,
		"pageSize": req.PageSize,
	}, c)
}

// Timeline
// @Tags      Audit
// @Summary   [本期新增] 对象操作时间线
// @Description 取单个对象的完整事件时间线，按发生时间正序返回，不分页。排查"这套房源经历了什么"用这个接口。
// @Produce   application/json
// @Param     objectType  query  string  true   "对象类型"
// @Param     objectId    query  int     true   "对象 ID"
// @Param     limit       query  int     false  "条数上限，默认 200，最大 500"
// @Success   200  {object}  response.Response{data=auditTimelineResponse}  "事件时间线"
// @Router    /house/audit/timeline [get]
func (a *AuditApi) Timeline(c *gin.Context) {
	objectType := c.Query("objectType")
	objectID := uintQuery(c, "objectId")
	if objectType == "" || objectID == 0 {
		response.FailWithMessage("objectType 和 objectId 必填", c)
		return
	}

	limit, _ := strconv.Atoi(c.Query("limit"))
	list, err := AuditQueryService.ObjectTimeline(objectType, objectID, limit)
	if err != nil {
		global.GVA_LOG.Error("查询操作时间线失败",
			zap.String("objectType", objectType),
			zap.Uint("objectId", objectID),
			zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	response.OkWithData(gin.H{"list": list}, c)
}

// IndexSyncStatus
// @Tags      Audit
// @Summary   [本期新增] 房源索引同步状态
// @Description 查单套房源的索引同步状态。规格 §10.1 要求同步状态可查：事务提交后索引由补偿任务异步重试，运营需要能回答"这套房源为什么搜不到"。没有记录表示没有待补偿的同步。
// @Produce   application/json
// @Param     resourceId  query  int  true  "房源 ID"
// @Success   200  {object}  response.Response{data=resourceIndexSyncResponse}  "同步状态，为 null 表示无待补偿记录"
// @Router    /house/audit/indexSyncStatus [get]
func (a *AuditApi) IndexSyncStatus(c *gin.Context) {
	resourceID := uintQuery(c, "resourceId")
	if resourceID == 0 {
		response.FailWithMessage("resourceId 必填", c)
		return
	}

	record, err := IndexSyncService.SyncStatus(resourceID)
	if err != nil {
		global.GVA_LOG.Error("查询索引同步状态失败",
			zap.Uint("resourceId", resourceID),
			zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	// record 为 nil 表示队列里没有这套房源的待补偿记录。
	// 这是正常状态（同步已完成或从未失败），不是错误。
	response.OkWithData(gin.H{"record": record}, c)
}
