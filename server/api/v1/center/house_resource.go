package center

import (
	"context"
	"errors"
	"fmt"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	response2 "github.com/flipped-aurora/gin-vue-admin/server/model/house/response"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/linxdeep/linxdeep-framework/pkg/searchx"
	"go.uber.org/zap"
	"strconv"
	"strings"
	"time"
)

type HouseResourceApi struct {
}

type refreshResourceResponse struct {
	// ExpiresAt 刷新后房源新的展示到期时间。
	ExpiresAt *time.Time `json:"expiresAt"`
}

type houseCallTokenResponse struct {
	// CallToken 联系房东时使用的一次性呼叫凭证。
	CallToken string `json:"callToken"`
	// ExpiresAt 呼叫凭证过期时间。
	ExpiresAt time.Time `json:"expiresAt"`
}

type houseMobileResponse struct {
	// Mobile 房东联系电话。
	Mobile string `json:"mobile"`
	// Username 房源发布人的账号用户名。
	Username string `json:"username,omitempty"`
	// ContactViewQuotaTotal 当前可查看房东联系方式的总次数；不适用时省略。
	ContactViewQuotaTotal *int `json:"contactViewQuotaTotal,omitempty"`
}

type createResourceResponse struct {
	// ResourceID 新建房源 ID。
	ResourceID uint `json:"resourceId"`
}

type contactViewQuotaResponse struct {
	// Remaining 当前剩余的房东电话查看次数。
	Remaining int `json:"remaining"`
	// Unlimited 是否拥有不限次数的查看权益。
	Unlimited bool `json:"unlimited"`
}

type landlordDirectListResponse struct {
	// List 当前页房东直租房源。
	List []houseService.LandlordDirectItem `json:"list"`
	// Total 符合条件的房源总数。
	Total int64 `json:"total"`
	// Page 当前页码，从 1 开始。
	Page int `json:"page"`
	// PageSize 每页条数。
	PageSize int `json:"pageSize"`
	// ContactViewQuota 当前用户查看房东电话的剩余权益。
	ContactViewQuota contactViewQuotaResponse `json:"contactViewQuota"`
}

var houseType = map[string]string{
	"房东房源": "房东房源",
	"1居":   "1居",
	"2居":   "2居",
	"3居":   "3居",
	"4居+":  "4居+",
	"开间":   "开间",
	"主卧":   "主卧",
	"次卧":   "次卧",
	"暗间":   "暗间",
}

// View
// @Tags     Center
// @Summary  [本期变更] 查看房源详情（房东房源隐藏门牌号）
// @Description 房东房源详情页不再返回门牌号，避免地址暴露过细。
// @Produce  application/json
// @Param    data  query    string  true  "id"
// @Success  200   {object}  response.Response{data=response2.ResourceResponse}  "结果"
// @Router   /center/house/view [get]
func (h *HouseResourceApi) View(c *gin.Context) {
	var req request.GetById
	err := c.ShouldBindQuery(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	info, err := ResourceService.GetInfo(uint(req.ID))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	agentID := utils.GetAgentUserID(c)
	if info.Status != house.ResourceStatusOnShelf || info.ApprovalStatus == house.ResourceApprovalRejected ||
		(isLandlordResource(*info) && info.ApprovalStatus != house.ResourceApprovalPassed) {
		response.FailWithMessage("房源不存在或不可查看", c)
		return
	}
	xq, err := XiaoQuService.GetInfo(info.XiaoquId)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	r := response2.ResourceResponse{
		Resource:  *info,
		Latitude:  xq.Latitude,
		Longitude: xq.Longitude,
	}
	// The public endpoint must not expose contact or private operational data.
	r.Phone = ""
	r.RentalPeriod = ""
	r.OffShelfReason = ""
	r.OffShelfSource = ""
	if agentID == 0 || !userHasTeamPermission(agentID) {
		r.Remarks = ""
	}
	if agentID == 0 {
		r.DoorNo, r.BuildingId, r.UnitId, r.HouseId, r.RoomCode = "", "", "", "", ""
	}
	// 门牌号跟联系方式一起解锁：没扣过次的经纪人，门牌号不进响应体。
	// 在后端摘掉而不是靠前端隐藏——前端隐藏的话抓包就能拿到。
	//
	// 闸门和扣次用同一个 isLandlordResource：只有需要扣次的房源才锁门牌号，
	// 普通找房超市房源不涉及扣次，门牌号照常返回。
	if isLandlordResource(*info) {
		unlocked, err := ContactQuotaService.HasUnlockedContact(agentID, uint(req.ID))
		if err != nil {
			global.GVA_LOG.Error("门牌号解锁状态查询失败!", zap.Error(err))
			// 查不出来按未解锁处理：宁可少给信息，也不要把地址漏出去。
			unlocked = false
		}
		if !unlocked {
			r.DoorNo, r.BuildingId, r.UnitId, r.HouseId, r.RoomCode = "", "", "", "", ""
		}
	}

	flist, err := FavoriteService.GetByUserIdRIds(utils.GetUserID(c), []uint{uint(req.ID)})
	if err != nil {
		global.GVA_LOG.Error("获取失败 favorite.GetByUserIdRIds!", zap.Error(err))
	}
	for _, favorite := range flist {
		if favorite.ResourceId == uint(req.ID) {
			r.Follow = true
		}
	}

	err = ResourceService.FollowViewClickAdd(uint(req.ID), "view")
	if err != nil {
		global.GVA_LOG.Error("view add failed !", zap.Error(err))
	}

	StatisService.InsertRecord(uint(req.ID), "view", utils.GetUserID(c))

	response.OkWithDetailed(r, "获取成功", c)
}

// @Tags      Center
// @Summary   [本期变更] 房源上下架 可批量
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.HouseStateReq   true  "参数"
// @Success   200
// @Router    /center/house/state [post]
func (h *HouseResourceApi) States(c *gin.Context) {
	var req request.HouseStateReq
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	status := house.ResourceStatusOnShelf
	if req.State == 2 {
		status = house.ResourceStatusOffShelf
	}
	// 走 SetStateByOwner 而不是 SetState：req.Ids 是客户端给的，
	// 必须确认每个 ID 都归当前用户，否则能替别人上下架。
	err = ResourceService.SetStateByOwner(utils.GetUserID(c), req.Ids, status)
	if err != nil {
		global.GVA_LOG.Error("房源上下架失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
	return
}

// Refresh
// @Tags      Center
// @Summary   [本期新增] 刷新房源，续一个完整的展示窗口
// @Description 刷新在架房源，到期时间按当前时间重新计算（默认 15 天）。不消耗任何额度。房东直租房源长期展示，不支持刷新。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.HouseRefreshReq  true  "参数"
// @Success   200   {object}  response.Response{data=refreshResourceResponse}  "新的到期时间"
// @Router    /center/house/refresh [post]
func (h *HouseResourceApi) Refresh(c *gin.Context) {
	var req request.HouseRefreshReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	// 归属校验在服务层做：那里已经取了房源，不用在这里多查一次。
	expiresAt, err := ExpiryService.RefreshResource(utils.GetUserID(c), req.ID)
	if err != nil {
		global.GVA_LOG.Error("刷新房源失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(refreshResourceResponse{ExpiresAt: expiresAt}, "刷新成功", c)
}

// Promote
// @Tags Center
// @Summary [本期新增] 开启、取消或替换房源推广
// @accept application/json
// @Produce application/json
// @Param data body request.HousePromotionReq true "推广参数"
// @Success 200 {object} response.Response
// @Router /center/house/promote [post]
func (h *HouseResourceApi) Promote(c *gin.Context) {
	var req request.HousePromotionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	if err := ResourceService.SetPromotion(utils.GetUserID(c), req.ID, *req.Enabled, req.ReplaceID); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}

// CallToken
// @Tags      Center
// @Summary   [本期新增] 申请虚拟号呼叫token
// @Description 申请一个短期有效（5分钟）的呼叫凭证。需先解锁联系方式。虚拟号功能未对接供应商时返回「暂未开放」。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.HouseCallTokenReq  true  "参数"
// @Success   200   {object}  response.Response{data=houseCallTokenResponse}  "呼叫凭证"
// @Router    /center/house/call/token [post]
func (h *HouseResourceApi) CallToken(c *gin.Context) {
	var req request.HouseCallTokenReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	userID := utils.GetUserID(c)

	// 先确认已解锁：没扣过次的人不能拿到呼叫凭证，
	// 否则虚拟号就成了绕过扣次拿联系方式的后门。
	unlocked, err := ContactQuotaService.HasUnlockedContact(userID, req.ID)
	if err != nil {
		global.GVA_LOG.Error("解锁状态查询失败!", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	if !unlocked {
		response.FailWithMessage("请先获取联系方式", c)
		return
	}

	// 关联扣次事件，便于对账。自己的房源没有事件，ID 为 0 是允许的。
	var contactEventID uint
	if event, err := ContactQuotaService.ActiveContactEvent(userID, req.ID); err == nil && event != nil {
		contactEventID = event.ID
	}

	token, record, err := VirtualNumberService.IssueCallToken(userID, req.ID, contactEventID)
	if err != nil {
		// 功能未开放是预期状态，不记 error 日志刷屏。
		if !errors.Is(err, houseService.ErrProviderNotConfigured) {
			global.GVA_LOG.Error("呼叫token发放失败!", zap.Error(err))
		}
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(houseCallTokenResponse{CallToken: token, ExpiresAt: record.ExpiresAt}, "获取成功", c)
}

// PlaceCall
// @Tags Center
// @Summary [本期新增] 使用呼叫凭证联系房东
// @accept application/json
// @Produce application/json
// @Param data body request.HouseCallReq true "呼叫凭证"
// @Success 200 {object} response.Response
// @Router /center/house/call [post]
func (h *HouseResourceApi) PlaceCall(c *gin.Context) {
	var req request.HouseCallReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	if err := VirtualNumberService.PlaceCall(utils.GetUserID(c), req.CallToken); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}

// View
// @Tags     Center
// @Summary  [本期变更] 获取房源手机号（房东房源扣查看次数）
// @Description 普通房源返回经纪人联系方式；房东直租需有可用虚拟号并消耗查看次数，24 小时内重复查看不重复扣次。虚拟号未开放时不扣次。
// @Produce  application/json
// @Param    data  query    string  true  "id"
// @Success  200   {object}  response.Response{data=houseMobileResponse}  "手机号以及适用时的剩余直租查看次数"
// @Router   /center/house/mobile [get]
func (h *HouseResourceApi) GetMobile(c *gin.Context) {
	var req request.GetById
	err := c.ShouldBindQuery(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	info, err := ResourceService.GetInfo(uint(req.ID))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if info.Status != house.ResourceStatusOnShelf || info.ApprovalStatus == house.ResourceApprovalRejected ||
		(isLandlordResource(*info) && info.ApprovalStatus != house.ResourceApprovalPassed) ||
		(info.IsTeamHouse && !userHasTeamPermission(utils.GetUserID(c))) {
		response.FailWithMessage("房源不存在或不可查看", c)
		return
	}
	if isLandlordResource(*info) {
		// Refuse before charging if there is no usable virtual-number binding.
		if !VirtualNumberService.IsEnabled() {
			response.FailWithMessage("虚拟号功能暂未开放", c)
			return
		}
		var binding house.VirtualNumberBinding
		if err := global.GVA_DB.Where("resource_id = ? AND status = ?", info.ID, house.VirtualBindingActive).First(&binding).Error; err != nil || !house.IsBindingUsable(&binding, time.Now()) {
			response.FailWithMessage("该房源暂不支持虚拟号拨打", c)
			return
		}
		remaining, err := ContactQuotaService.Consume(utils.GetUserID(c), info.ID, "查看房东房源联系方式")
		if err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
		response.OkWithDetailed(houseMobileResponse{Mobile: binding.MaskedPhone, ContactViewQuotaTotal: &remaining}, "获取成功", c)
		return
	}
	username := ""
	if user, userErr := userService.FindUserById(int(info.Owner)); userErr == nil {
		username = user.Username
		if len(info.Phone) == 0 {
			info.Phone = user.Phone
		}
	}
	data := houseMobileResponse{Mobile: info.Phone, Username: username}

	err = ResourceService.FollowViewClickAdd(uint(req.ID), "click")
	if err != nil {
		global.GVA_LOG.Error("view add failed !", zap.Error(err))
	}
	StatisService.InsertRecord(uint(req.ID), "click", utils.GetUserID(c))
	response.OkWithDetailed(data, "获取成功", c)
}

func isLandlordResource(resource house.Resource) bool {
	// 只保留  rent_type 就行了。可以先这样 没啥影响
	// 历史数据里“房东房源”可能落在 house_type 或 rent_type，
	// 且可能出现前后缀/空格，统一用包含匹配做兼容。
	houseTyp := strings.TrimSpace(resource.HouseType)
	rentType := strings.TrimSpace(resource.RentType)
	return house.IsLandlordSource(resource.SourceType) || strings.Contains(houseTyp, "房东房源") || strings.Contains(rentType, "房东房源")
}

// sanitizeResourceForList applies the same privacy boundary to map and share
// results as the detail endpoint. Contact retrieval has a separate API.
func sanitizeResourceForList(resource *house.Resource, canSeeRemarks, allowAgentAddress bool) {
	resource.Phone, resource.RentalPeriod, resource.OffShelfReason, resource.OffShelfSource = "", "", "", ""
	if !canSeeRemarks {
		resource.Remarks = ""
	}
	if isLandlordResource(*resource) || !allowAgentAddress {
		resource.DoorNo, resource.BuildingId, resource.UnitId, resource.HouseId, resource.RoomCode = "", "", "", "", ""
	}
}

// applyHouseSourceCondition moved to service/house/share_map.go
func applyHouseSourceCondition(condition *searchx.Condition, houseSource string, allowTeam bool) {
	for _, item := range strings.Split(houseSource, ",") {
		switch strings.TrimSpace(item) {
		case "commission", "有返佣":
			condition.Ranges = append(condition.Ranges, searchx.Range{Field: "commission_price", GreatEqual: "1"})
		case "landlord", "房东房源":
			condition.Terms = append(condition.Terms, searchx.Term{Field: "rent_type", Value: "房东房源"})
		case "team", "团队房源":
			if allowTeam {
				condition.Terms = append(condition.Terms, searchx.Term{Field: "is_team_house", Value: "1"})
			}
		}
	}
}

// @Summary   [本期变更] 地图聚合查询房源小区列表
// @Description 支持返佣、房东房源、团队房源筛选；普通用户后端默认过滤团队房源。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.ResourceSearch   true  "查询条件"
// @Success  200   {object}  response.Response{data=[]response.XiaoquRsp}  "返回小区列表，num 为房源数量"
// @Router    /center/house/xiaoquAgg [post]
func (h *HouseResourceApi) ListByXiaoquAgg(c *gin.Context) {
	var req request.ResourceSearch
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	global.GVA_LOG.Info("xiaoquAgg 参数", zap.String("req", fmt.Sprintf("%+v", req)))
	xiaoquAgg, err := aggregateXiaoqu(c, req, false)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(buildXiaoquAggResponse(xiaoquAgg), "获取成功", c)
}

// @Tags      Center
// @Summary   [本期新增] 地图聚合查询小区急租数量
// @Description 使用与 xiaoquAgg 相同的筛选条件，仅统计推广房源数量；返回字段 num 表示急租数量。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.ResourceSearch   true  "查询条件"
// @Success  200   {object}  response.Response{data=[]response.XiaoquRsp}  "返回小区急租数量"
// @Router    /center/house/xiaoquPromotionAgg [post]
func (h *HouseResourceApi) ListByXiaoquPromotionAgg(c *gin.Context) {
	var req request.ResourceSearch
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	xiaoquAgg, err := aggregateXiaoqu(c, req, true)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(buildXiaoquAggResponse(xiaoquAgg), "获取成功", c)
}

func buildXiaoquAggResponse(agg map[string]int) []response.XiaoquRsp {
	list := make([]response.XiaoquRsp, 0, len(agg))
	for id, num := range agg {
		xID, _ := strconv.Atoi(id)
		name := ""
		if xiaoqu, err := XiaoQuService.GetInfo(uint(xID)); err == nil {
			name = xiaoqu.Name
		}
		list = append(list, response.XiaoquRsp{Id: xID, Name: name, Num: num})
	}
	return list
}

func aggregateXiaoqu(c *gin.Context, req request.ResourceSearch, promotedOnly bool) (map[string]int, error) {
	condition := searchx.Condition{
		Terms: []searchx.Term{{Field: "status", Value: house.ResourceStatusOnShelf}},
		Ors:   []searchx.Condition{{Terms: []searchx.Term{}}},
		Nots:  []searchx.Condition{{Terms: []searchx.Term{}}},
		Aggs:  []searchx.Agg{{Field: "xiaoqu_id"}},
	}
	if promotedOnly {
		condition.Terms = append(condition.Terms, searchx.Term{Field: "is_promoted", Value: "1"})
	}
	if len(req.Feature) > 0 {
		for _, feature := range strings.Split(req.Feature, ",") {
			condition.Terms = append(condition.Terms, searchx.Term{Field: "feature", Value: "*" + feature + "*"})
		}
	}
	if len(req.HouseType) > 0 {
		for _, value := range houseType {
			if !strings.Contains(req.HouseType, value) {
				condition.Nots[0].Terms = append(condition.Nots[0].Terms, searchx.Term{Field: "house_type", Value: value})
			}
		}
	}
	if rentType := strings.TrimSpace(req.RentType); rentType != "" {
		if rentType == "整租" {
			condition.Nots[0].Terms = append(condition.Nots[0].Terms,
				searchx.Term{Field: "rent_type", Value: "分整租*"},
				searchx.Term{Field: "rent_type", Value: "合租*"})
		} else {
			condition.Terms = append(condition.Terms, searchx.Term{Field: "rent_type", Value: rentType + "*"})
		}
	}
	canSeeTeam := userHasTeamPermission(utils.GetUserID(c))
	if !canSeeTeam {
		condition.Terms = append(condition.Terms, searchx.Term{Field: "is_team_house", Value: "0"})
	}
	if len(req.HouseSource) > 0 {
		applyHouseSourceCondition(&condition, req.HouseSource, canSeeTeam)
	}
	if req.Price > 0 {
		priceOption := ResourceService.GetPriceByOption(strconv.Itoa(req.Price))
		if len(priceOption) >= 2 {
			condition.Ranges = append(condition.Ranges, searchx.Range{Field: "price", GreatEqual: fmt.Sprintf("%d", priceOption[0]), LessEqual: fmt.Sprintf("%d", priceOption[1])})
		}
	}

	result := map[string]int{}
	searchAgg := func(searchCondition searchx.Condition) error {
		_, _, agg, err := global.Gva_ResourceSearch.SearchAgg(context.Background(), searchCondition, searchx.QueryParams{
			Fields: []string{"id", "xiaoqu", "xiaoqu_id"},
			Size:   0,
		})
		if err != nil {
			return err
		}
		for id, num := range agg["xiaoqu_id"] {
			result[id] += num
		}
		return nil
	}
	if len(req.XiaoquId) == 0 {
		return result, searchAgg(condition)
	}
	seen := map[int]struct{}{}
	ids := make([]int, 0, len(req.XiaoquId))
	for _, id := range req.XiaoquId {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	const chunkSize = 30
	for start := 0; start < len(ids); start += chunkSize {
		end := start + chunkSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := condition
		chunk.Ors = []searchx.Condition{{Terms: []searchx.Term{}}}
		for _, id := range ids[start:end] {
			chunk.Ors[0].Terms = append(chunk.Ors[0].Terms, searchx.Term{Field: "xiaoqu_id", Value: strconv.Itoa(id)})
		}
		if err := searchAgg(chunk); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// @Tags      Center
// @Summary   [本期变更] 地图查询指定条件房源列表
// @Description 支持返佣、房东房源、团队房源筛选；普通用户后端默认过滤团队房源。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.ResourceSearch   true  "查询条件"
// @Success   200   {object}  response.Response{data=response.PageResult{list=[]response2.ResourceResponse},msg=string}  "指定查询条件  返回指定小区房源列表"
// @Router    /center/house/xiaoquAggList [post]
func (h *HouseResourceApi) ListByXiaoquAggList(c *gin.Context) {
	var req request.ResourceSearch
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	condition := searchx.Condition{
		Terms: []searchx.Term{
			{Field: "status", Value: house.ResourceStatusOnShelf},
		},
		Ors: []searchx.Condition{
			{
				Terms: []searchx.Term{},
			},
		},
		Aggs: []searchx.Agg{
			{Field: "xiaoqu_id"},
		},
		Nots: []searchx.Condition{
			{
				Terms: []searchx.Term{},
			},
		},
	}

	if len(req.Feature) > 0 {
		for _, f := range strings.Split(req.Feature, ",") {
			condition.Terms = append(condition.Terms, searchx.Term{Field: "feature", Value: "*" + f + "*"})
		}
	}

	if len(req.HouseType) > 0 {
		for _, v := range houseType {
			if strings.Contains(req.HouseType, v) {
				continue
			}
			condition.Nots[0].Terms = append(condition.Nots[0].Terms, searchx.Term{Field: "house_type", Value: v})
		}
	}

	// 临时需求：搜索整租 要求 房东房源也返回
	if rentType := strings.TrimSpace(req.RentType); rentType != "" {
		if rentType == "整租" {
			// 当前出租类型只有：整租、分整租、合租、房东房源。
			// 前台选“整租”时，业务上要同时包含“房东房源”，所以排除另外两类即可保持一次 Zinc 查询。
			condition.Nots[0].Terms = append(condition.Nots[0].Terms,
				searchx.Term{Field: "rent_type", Value: "分整租*"},
				searchx.Term{Field: "rent_type", Value: "合租*"},
			)
		} else {
			condition.Terms = append(condition.Terms, searchx.Term{Field: "rent_type", Value: rentType + "*"})
		}
	}

	if !userHasTeamPermission(utils.GetUserID(c)) {
		// 聚合接口和列表接口都需要做同样的权限兜底，避免两边数据口径不一致。
		condition.Terms = append(condition.Terms, searchx.Term{Field: "is_team_house", Value: "0"})
	}
	if len(req.HouseSource) > 0 {
		applyHouseSourceCondition(&condition, req.HouseSource, userHasTeamPermission(utils.GetUserID(c)))
	}
	if req.Price > 0 {
		priceOption := ResourceService.GetPriceByOption(strconv.Itoa(req.Price))
		g := priceOption[0]
		l := priceOption[1]
		condition.Ranges = append(condition.Ranges, searchx.Range{Field: "price", GreatEqual: fmt.Sprintf("%d", g), LessEqual: fmt.Sprintf("%d", l)})
	}

	for _, i := range req.XiaoquId {
		condition.Ors[0].Terms = append(condition.Ors[0].Terms, searchx.Term{Field: "xiaoqu_id", Value: strconv.Itoa(i)})
	}

	if req.PageSize == 0 {
		req.PageSize = 50
	}
	if req.Page > 0 {
		req.Page = req.Page - 1
	}
	houseList, total, err := global.Gva_ResourceSearch.Search(context.Background(), condition, searchx.QueryParams{
		Fields: []string{"house_id", "xiaoqu", "xiaoqu_id", "_id"},
		Size:   req.PageSize,
		Page:   req.Page,
		Asc:    false,
		By:     "promotion_sort",
	})

	var houseIds []uint
	for _, buffer := range houseList {
		x, _ := strconv.ParseUint(buffer.HouseId, 10, 0)
		houseIds = append(houseIds, uint(x))
	}

	var resources []*house.Resource
	if len(houseIds) > 0 {
		resources, err = ResourceService.GetListByIdsSafe(houseIds, house.ResourceStatusOnShelf, userHasTeamPermission(utils.GetUserID(c)))
		if err != nil {
			return
		}
	}
	for _, resource := range resources {
		sanitizeResourceForList(resource, userHasTeamPermission(utils.GetUserID(c)), true)
	}

	response.OkWithDetailed(response.PageResult{
		List:     resources,
		Total:    int64(total),
		Page:     req.Page,
		PageSize: req.PageSize,
	}, "获取成功", c)
}

// @Tags      Center
// @Summary   [本期变更] 分页获取指定小区房源列表
// @Description 普通用户查询时默认排除团队房源，保持与地图筛选口径一致。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.SearchResource   true  "分页获取API列表"
// @Success   200   {object}  response.Response{data=response.PageResult{list=[]response2.ResourceResponse},msg=string}  "分页获取API列表,返回包括列表,总数,页码,每页数量"
// @Router    /center/house/listByXiaoqu [post]
func (h *HouseResourceApi) ListByXiaoquId(c *gin.Context) {
	var pageInfo request.SearchResource
	err := c.ShouldBindJSON(&pageInfo)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	if pageInfo.PageInfo.Page == 0 {
		pageInfo.PageInfo.Page = 1
	}

	if pageInfo.PageInfo.PageSize == 0 {
		pageInfo.PageInfo.PageSize = 50
	}

	other := request.SearchOther{}
	if !userHasTeamPermission(utils.GetUserID(c)) {
		// 走数据库分页的接口同样排除团队房源，保持与 ES 检索结果一致。
		other.IsTeamHouse = "false"
	}
	list, total, err := ResourceService.GetPage(pageInfo.XiaoquId, 0, "", house.ResourceStatusOnShelf, pageInfo.PageInfo, "is_promoted DESC, updated_last_at", true, other)
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	var ids []uint
	for _, i2 := range list.([]house.Resource) {
		ids = append(ids, i2.ID)
	}

	flist, err := FavoriteService.GetByUserIdRIds(utils.GetUserID(c), ids)
	if err != nil {
		global.GVA_LOG.Error("获取失败 favorite.GetByUserIdRIds!", zap.Error(err))
	}
	fmap := make(map[uint]bool)
	for _, favorite := range flist {
		fmap[favorite.ResourceId] = true
	}
	var res []response2.ResourceResponse
	for _, i2 := range list.([]house.Resource) {
		if i2.ApprovalStatus == house.ResourceApprovalRejected || (isLandlordResource(i2) && i2.ApprovalStatus != house.ResourceApprovalPassed) {
			continue
		}
		sanitizeResourceForList(&i2, userHasTeamPermission(utils.GetUserID(c)), true)
		r := response2.ResourceResponse{
			Resource: i2,
		}
		if _, ok := fmap[i2.ID]; ok {
			r.Follow = true
		}
		res = append(res, r)
	}
	response.OkWithDetailed(response.PageResult{
		List:     res,
		Total:    total,
		Page:     pageInfo.Page,
		PageSize: pageInfo.PageSize,
	}, "获取成功", c)
	return
}

// @Tags      Center
// @Summary   [本期变更] 我的房源列表
// @Description 返回微信资料、返佣金额、已上架数量和剩余可上架数量。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.FavoriteSearch   true  "分页获取API列表"
// @Success   200   {object}  response.Response{data=response.PageResult{list=[]house.Resource},msg=string}  "分页获取API列表,返回包括列表,总数,页码,每页数量"
// @Router    /center/house/my [post]
func (h *HouseResourceApi) ListByUserId(c *gin.Context) {
	var pageInfo request.FavoriteSearch
	err := c.ShouldBindJSON(&pageInfo)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	if pageInfo.PageInfo.Page == 0 {
		pageInfo.PageInfo.Page = 1
	}

	if pageInfo.PageInfo.PageSize == 0 {
		pageInfo.PageInfo.PageSize = 50
	}
	userId := utils.GetUserID(c) // 获取登陆用户
	list, total, err := ResourceService.GetPage(0, userId, "", "", pageInfo.PageInfo, pageInfo.OrderKey, pageInfo.Desc, request.SearchOther{})
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	user, _ := userService.FindUserById(int(userId))
	var result []response2.MyResourceResponse
	publishUsed := 0
	if user != nil {
		count, _ := ResourceService.CountOnShelfByUser(userId)
		publishUsed = int(count)
	}
	// 上架总数取自权益批次，和 ensurePublishQuota 的判断同一个来源。
	// 继续读 user.PublishQuotaTotal 的话，开通会员后这里显示的还是旧数字，
	// 用户会看到"剩余 0"但实际能上架。
	publishTotal, err := MembershipEntitlementService.TotalCapacity(userId, membershipModel.EntitlementPublishSlot)
	if err != nil {
		global.GVA_LOG.Error("读取上架额度失败", zap.Uint("userID", userId), zap.Error(err))
	}
	for _, item := range list.([]house.Resource) {
		result = append(result, response2.MyResourceResponse{
			Resource:           item,
			WxNo:               user.WxNo,
			WxNickName:         user.WxNickName,
			HeaderImg:          user.HeaderImg,
			PublishQuotaTotal:  publishTotal,
			PublishQuotaUsed:   publishUsed,
			PublishQuotaRemain: maxInt(publishTotal-publishUsed, 0),
		})
	}
	response.OkWithDetailed(response.PageResult{
		List:     result,
		Total:    total,
		Page:     pageInfo.Page,
		PageSize: pageInfo.PageSize,
	}, "获取成功", c)
	return
}

// Create
// @Tags     Center
// @Summary  [本期变更] 创建房源
// @Description 经纪人发布普通房源需有可用录房槽位；找房超市备注仅有资格者可提交。成功返回 resourceId，私有房东电话通过单独接口保存。
// @Produce  application/json
// @Param    data  body      house.Resource  true  "初始化内容"
// @Success  200   {object}  response.Response{data=createResourceResponse}  "结果，包含 resourceId"
// @Router   /center/house/create [post]
func (h *HouseResourceApi) Create(c *gin.Context) {
	var req house.Resource
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	loginUser := utils.GetUserInfo(c)
	req.ID = 0
	req.Owner = loginUser.BaseClaims.ID // 获取登陆用户
	if req.Remarks != "" && !userHasTeamPermission(req.Owner) {
		response.FailWithMessage("未开通找房超市权限", c)
		return
	}
	req.Phone = loginUser.BaseClaims.Mobile
	req.SourceType = house.ResourceSourceAgent
	req.LandlordUserID = 0
	req.IsPromoted = false
	req.PromotedAt = nil
	req.ApprovalStatus = house.ResourceApprovalNone
	req.OffShelfReason, req.OffShelfSource, req.RentalPeriod = "", "", ""
	req.PublishedAt, req.ExpiresAt = nil, nil

	if req.XiaoquId == 0 {
		response.FailWithMessage("小区id不能为空", c)
		return
	}

	xiaoqu, err := XiaoQuService.GetInfo(req.XiaoquId)
	if err != nil {
		response.FailWithMessage("小区不存在", c)
		return
	}

	req.Xiaoqu = xiaoqu.Name
	req.Districts = xiaoqu.Districts
	req.DistrictIds = xiaoqu.DistrictIds
	req.City = xiaoqu.City
	req.Region = xiaoqu.Area
	req.Status = house.ResourceStatusOnShelf
	err = ResourceService.CreateOrUpdate(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	} else {
		global.GVA_Lock.Lock()
		defer global.GVA_Lock.Unlock()
		xx, _ := XiaoQuService.GetInfo(req.XiaoquId)
		xx.HouseNum++
		err = XiaoQuService.EditNum(xx.ID, xx.HouseNum)
		if err != nil {
			global.GVA_LOG.Error(err.Error())
			return
		}
	}
	response.OkWithDetailed(createResourceResponse{ResourceID: req.ID}, "创建成功", c)
}

// @Tags      Center
// @Summary   [本期变更] 删除房源
// @accept    application/json
// @Produce   application/json
// @Param    data  query    string  true  "id"
// @Success   200   {object}  response.Response{data=string}  "结果"
// @Router    /center/house/del [post]
func (h *HouseResourceApi) DeleteByUserId(c *gin.Context) {
	var req request.GetById
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	userId := utils.GetUserID(c) // 获取登陆用户

	err = ResourceService.DelByUser(uint(req.ID), userId)
	if err != nil {
		global.GVA_LOG.Error("删除失败!", zap.Error(err))
		response.FailWithMessage("删除失败", c)
		return
	}
	response.Ok(c)
	return
}

// Edit
// @Tags     Center
// @Summary  [本期变更] 编辑房源
// @Description 仅录入人可编辑；有找房超市资格时可传 remarks，省略保留原备注，空字符串清空。私有房东电话通过单独接口维护。
// @Produce  application/json
// @Param    data  body      house.Resource  true  "初始化内容"
// @Success  200   {object}  response.Response{data=string}  "结果"
// @Router   /center/house/edit [post]
func (h *HouseResourceApi) Edit(c *gin.Context) {
	var req struct {
		house.Resource
		Remarks *string `json:"remarks"`
	}
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	origin, err := ResourceService.GetInfo(req.ID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	// req.ID 是客户端给的，不校验归属就能改别人房源的价格、返佣和手机号。
	// 和 house/state 用同一套判断（CanEditBy），标准保持一致。
	if !origin.BelongsToAgent(utils.GetUserID(c)) {
		global.GVA_LOG.Error("编辑房源越权", zap.Uint("resourceID", req.ID), zap.Uint("userID", utils.GetUserID(c)))
		response.FailWithMessage("无权操作该房源", c)
		return
	}

	origin.Feature = req.Feature
	origin.Price = req.Price
	origin.CommissionPrice = req.CommissionPrice
	origin.Attachments = req.Attachments
	origin.HouseType = req.HouseType
	origin.RentType = req.RentType
	updateRemarks := req.Remarks != nil
	if updateRemarks {
		if !userHasTeamPermission(utils.GetUserID(c)) {
			response.FailWithMessage("未开通找房超市权限", c)
			return
		}
		origin.Remarks = *req.Remarks
	}
	origin.RoomCode = req.RoomCode
	origin.Phone = req.Phone

	err = ResourceService.CreateOrUpdate(origin, updateRemarks)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}

func (h *HouseResourceApi) Test(c *gin.Context) {
	//list, _, err := XiaoQuService.GetAreaList(request.SearchArea{CityId: "1"})
	//if err != nil {
	//	response.FailWithMessage(err.Error(), c)
	//	return
	//}
	//
	//areaMap := make(map[string]uint)
	//for _, v := range list {
	//	areaMap[v.Name] = v.ID
	//}
	//
	//listq, _, err := XiaoQuService.GetDistrictList(request.SearchDistrict{})
	//if err != nil {
	//	response.FailWithMessage(err.Error(), c)
	//	return
	//}
	//
	//districtMap := make(map[string]uint)
	//for _, v := range listq {
	//	districtMap[v.Name] = v.ID
	//}
	//
	//// 裕华区	紫荆家园	嘉华路11号	南货场	石家庄市裕华区嘉华路11号 紫荆家园	114.50723	37.976481
	//for _, xx := range strings.Split(payload, "\n") {
	//	fields := strings.Split(xx, "\t")
	//
	//	if len(fields) < 7 {
	//		continue
	//	}
	//	areaName := fields[0]
	//	name := fields[1]
	//	postion := fields[2]
	//	districts := strings.Replace(fields[3], " ", "", -1)
	//
	//	address := fields[4]
	//	latitude := fields[5]
	//	longitude := fields[6]
	//
	//	if areaMap[areaName] == 0 {
	//		fmt.Println(areaName, "不存在")
	//	}
	//	var districtsIds string
	//	for _, s := range strings.Split(districts, ",") {
	//		districtsIds += fmt.Sprintf("|%d|,", districtMap[s])
	//	}
	//	districtsIds = districtsIds[:len(districtsIds)-1]
	//
	//	fmt.Printf("insert into xiao_qu (name, area_id, area, district_ids, districts, position, address, latitude, longitude) "+
	//		"values ('%s', %d, '%s', '%s', '%s', '%s', '%s', '%v', '%v'); \n ", name, areaMap[areaName], areaName, districtsIds, districts, postion, address, latitude, longitude)
	//
	//}
	response.Ok(c)
}

// FilterArea
// @Tags     Center
// @Summary  指定城市（默认石家庄 1 ） 获取区域列表（丰台区、朝阳区）
// @Produce  application/json
// @Param cityId query string true "城市id"  default(1)
// @Success  200   {object}  response.Response{data=map[string]response.Area}  "结果"
// @Router   /center/area [get]
func (h *HouseResourceApi) FilterArea(c *gin.Context) {
	cityId := c.Query("cityId")

	areaList, _, err := XiaoQuService.GetAreaList(request.SearchArea{CityId: cityId})
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	list := make(map[string]*response.Area)

	for _, area := range areaList {
		list[area.Name] = &response.Area{
			Name: area.Name,
			Id:   int(area.ID),
			Sort: area.Sort,
		}

		districtList, _, err := XiaoQuService.GetDistrictList(request.SearchDistrict{AreaId: area.ID})
		if err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
		for _, district := range districtList {
			list[area.Name].Districts = append(list[area.Name].Districts, response.Districts{
				Name:      district.Name,
				Id:        district.ID,
				Latitude:  district.Latitude,
				Longitude: district.Longitude,
			})
		}

	}
	response.OkWithDetailed(list, "获取成功", c)

	return
}

type landlordDirectListRequest struct {
	// Page 页码，从 1 开始；未传时由服务端采用默认值。
	Page int `json:"page"`
	// PageSize 每页条数；未传时由服务端采用默认值。
	PageSize int `json:"pageSize"`
	// XiaoquIds 按小区 ID 筛选，沿用地图找房参数。
	XiaoquIds []int `json:"xiaoquIds"`
	// XiaoquName 按小区名称模糊筛选。
	XiaoquName string `json:"xiaoquName"`
	// Districts 按位置/商圈名称模糊筛选。
	Districts string `json:"districts"`
	// HouseType 按户型筛选。
	HouseType string `json:"houseType"`
}

// LandlordDirectList
// @Tags      Center
// @Summary   [本期新增] 房东直租房源列表
// @Description 仅返回房东发布、审核通过且在架的房源。查看次数为当前经纪人的直租联系方式剩余额度；本期权益模型不支持不限次配置，unlimited 固定为 false。
// @accept    application/json
// @Produce   application/json
// @Param     data body landlordDirectListRequest true "分页参数"
// @Success   200 {object} response.Response{data=landlordDirectListResponse}
// @Router    /center/house/landlordDirect/list [post]
func (h *HouseResourceApi) LandlordDirectList(c *gin.Context) {
	var req landlordDirectListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("分页参数不合法", c)
		return
	}
	userID := utils.GetAgentUserID(c)
	if userID == 0 {
		response.NoAuth("请以经纪人身份登录", c)
		return
	}
	items, total, err := ResourceService.ListLandlordDirect(req.Page, req.PageSize, req.XiaoquIds, req.XiaoquName, req.Districts, req.HouseType)
	if err != nil {
		global.GVA_LOG.Error("获取房东直租房源列表失败", zap.Error(err))
		response.FailWithMessage("获取房东直租房源列表失败", c)
		return
	}
	quotas, err := MembershipEntitlementService.Summary(userID)
	if err != nil {
		global.GVA_LOG.Error("获取直租查看次数失败", zap.Uint("userID", userID), zap.Error(err))
		response.FailWithMessage("获取直租查看次数失败", c)
		return
	}
	remaining := 0
	if quota := quotas[membershipModel.EntitlementLandlordContact]; quota != nil {
		remaining = quota.Remaining
	}
	response.OkWithData(landlordDirectListResponse{
		List: items, Total: total, Page: normalizedListPage(req.Page), PageSize: normalizedListPageSize(req.PageSize),
		ContactViewQuota: contactViewQuotaResponse{Remaining: remaining, Unlimited: false},
	}, c)
}

func normalizedListPage(page int) int {
	if page <= 0 {
		return 1
	}
	return page
}

func normalizedListPageSize(pageSize int) int {
	if pageSize <= 0 {
		return 10
	}
	if pageSize > 100 {
		return 100
	}
	return pageSize
}

// FilterOptions
// @Tags     Center
// @Summary  获取房源筛选选项
// @Description 增加房东房源、返佣和团队房源相关筛选项。
// @Produce  application/json
// @Success  200   {object}  response.Response{data=map[string]interface{}}  "筛选项和团队房源权限"
// @Router   /center/options [get]
func (h *HouseResourceApi) FilterOptions(c *gin.Context) {

	options, err := ResourceService.FilterOptions()
	if err != nil {
		return
	}

	response.OkWithDetailed(map[string]interface{}{
		"houseType":        options,
		"price":            map[string]string{"1": "500以下", "2": "500-1000元", "3": "1000-1500元", "4": "1500-2000元", "5": "2000-2500元", "6": "2500-3000元", "7": "3000元以上"},
		"houseSource":      map[string]string{"2": "有返佣", "3": "房东房源", "4": "团队房源"},
		"canViewTeamHouse": userHasTeamPermission(utils.GetUserID(c)),
	}, "获取成功", c)

}

// FilterTypeOptions
// @Tags     Center
// @Summary  获取新版房型筛选选项
// @Description 增加房东房源类型，以及协助对接房东、可带看分佣等亮点选项。
// @Produce  application/json
// @Success  200   {object}  response.Response{data=map[string]interface{}}  "房型和筛选项"
// @Router   /center/type/options [get]
func (h *HouseResourceApi) FilterTypeOptions(c *gin.Context) {

	options, err := ResourceService.FilterOptions1()
	if err != nil {
		return
	}

	re := map[string]interface{}{
		"houseType":   options,
		"price":       map[string]string{"1": "500以下", "2": "500-1000元", "3": "1000-1500元", "4": "1500-2000元", "5": "2000-2500元", "6": "2500-3000元", "7": "3000元以上"},
		"houseSource": map[string]string{"2": "有返佣", "3": "房东房源"},
	}
	if userHasTeamPermission(utils.GetUserID(c)) {
		re["houseSource"] = map[string]string{"2": "有返佣", "3": "房东房源", "4": "团队房源"}
	}
	response.OkWithDetailed(re, "获取成功", c)

}

// @Tags      Center
// @Summary   favorite 添加房源
// @accept    application/json
// @Produce   application/json
// @Param id query string true "房源id"
// @Success   200   {object}  response.Response{msg=string}
// @Router    /center/favorite/add [get]
func (h *HouseResourceApi) FavoriteAdd(c *gin.Context) {
	var req request.GetById
	err := c.ShouldBindQuery(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	origin, err := ResourceService.GetInfo(uint(req.ID))
	if origin == nil && err != nil {
		return
	}

	userId := utils.GetUserID(c) // 获取登陆用户
	err = FavoriteService.CreateOrUpdate(&house.Favorite{ResourceId: uint(req.ID), UserId: userId})
	if err == nil {
		err = ResourceService.FollowViewClickAdd(uint(req.ID), "follow")
		if err != nil {
			global.GVA_LOG.Error("follow add failed !", zap.Error(err))
		}
	}
	StatisService.InsertRecord(uint(req.ID), "follow", utils.GetUserID(c))

	response.Ok(c)
	return
}

// @Tags      Center
// @Summary   favorite 取消房源
// @accept    application/json
// @Produce   application/json
// @Param id query string true "房源id"
// @Success   200   {object}  response.Response{msg=string}
// @Router    /center/favorite/del [get]
func (h *HouseResourceApi) FavoriteDel(c *gin.Context) {
	var req request.GetById
	err := c.ShouldBindQuery(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	origin, err := ResourceService.GetInfo(uint(req.ID))
	if origin == nil && err != nil {
		return
	}

	userId := utils.GetUserID(c) // 获取登陆用户
	err = FavoriteService.Delete(userId, uint(req.ID))
	if err == nil {
		err = ResourceService.FollowViewClickSub(uint(req.ID), "follow")
		if err != nil {
			global.GVA_LOG.Error("follow sub failed !", zap.Error(err))
		}
	}
	StatisService.InsertRecord(uint(req.ID), "follow", utils.GetUserID(c), -1)
	response.Ok(c)
	return
}

func userHasTeamPermission(userID uint) bool {
	if userID == 0 {
		return false
	}
	user, err := userService.FindUserById(int(userID))
	if err != nil || user == nil {
		return false
	}
	return user.IsFindHouseSupermarket
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// @Tags      Center
// @Summary   favorite 列表
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.FavoriteSearch   true  "分页获取API列表"
// @Success   200   {object}  response.Response{data=response.PageResult{list=[]house.Resource},msg=string}  "分页获取API列表,返回包括列表,总数,页码,每页数量"
// @Router    /center/favorite/list [post]
func (h *HouseResourceApi) FavoriteList(c *gin.Context) {
	var pageInfo request.FavoriteSearch
	err := c.ShouldBindJSON(&pageInfo)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	if pageInfo.PageInfo.Page == 0 {
		pageInfo.PageInfo.Page = 1
	}

	if pageInfo.PageInfo.PageSize == 0 {
		pageInfo.PageInfo.PageSize = 50
	}
	userId := utils.GetUserID(c) // 获取登陆用户
	list, total, err := FavoriteService.GetPage(userId, pageInfo.PageInfo, pageInfo.OrderKey, pageInfo.Desc)
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	var houseIds []uint
	for _, f := range list.([]house.Favorite) {
		houseIds = append(houseIds, f.ResourceId)
	}
	var resources []*house.Resource
	if len(houseIds) > 0 {
		resources, err = ResourceService.GetListByIds(houseIds)
		if err != nil {
			return
		}
	}

	response.OkWithDetailed(response.PageResult{
		List:     resources,
		Total:    total,
		Page:     pageInfo.Page,
		PageSize: pageInfo.PageSize,
	}, "获取成功", c)
	return
}

// @Tags     Center
// @Summary  房源分享回调接口
// @Produce  application/json
// @Param    data  query    string  true  "id"
// @Success  200   {object}  response.Response{}  "结果 ok"
// @Router   /center/house/shared [get]
func (h *HouseResourceApi) Shared(c *gin.Context) {
	var req request.GetById
	err := c.ShouldBindQuery(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	err = ResourceService.FollowViewClickSub(uint(req.ID), "shared")
	if err != nil {
		global.GVA_LOG.Error("shared failed!", zap.Error(err))
	}

	StatisService.InsertRecord(uint(req.ID), "shared", utils.GetUserID(c))

	response.Ok(c)
}
