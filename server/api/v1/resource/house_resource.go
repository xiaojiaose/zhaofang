package resource

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	response2 "github.com/flipped-aurora/gin-vue-admin/server/model/house/response"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"strings"
)

type landlordDirectWechatRequest struct {
	ResourceID uint  `json:"resourceId" binding:"required"`
	Added      *bool `json:"added" binding:"required"`
}

// LandlordDirectWechat marks whether an operator has added a landlord on WeChat.
// @Tags Admin
// @Summary 标记房东直租房源是否已添加微信
// @Accept application/json
// @Produce application/json
// @Param data body landlordDirectWechatRequest true "房源和添加微信状态"
// @Success 200 {object} response.Response
// @Router /house/landlordDirect/addWechat [post]
func (h *HouseResourceApi) LandlordDirectWechat(c *gin.Context) {
	var req landlordDirectWechatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := ResourceService.SetLandlordDirectWechat(req.ResourceID, utils.GetUserID(c), *req.Added); err != nil {
		global.GVA_LOG.Error("标记房东微信状态失败", zap.Error(err))
		response.FailWithMessage("操作失败", c)
		return
	}
	response.Ok(c)
}

type HouseResourceApi struct {
}

// View
// @Tags     Admin
// @Summary   房源详情
// @Produce  application/json
// @Param    data  query    string  true  "id"
// @Success  200   {object}  response.Response{data=house.Resource}  "结果"
// @Router   /api/house/view [get]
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

	response.OkWithDetailed(info, "获取成功", c)
}

// @Tags      Admin
// @Summary   [本期变更] 房源上下架 可批量
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.HouseStateReq   true  "分页获取API列表"
// @Success   200
// @Router    /house/state [post]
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
	err = ResourceService.SetState(req.Ids, status)
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
	return
}

// @Tags      Admin
// @Summary   [本期变更] 批量审核房源
// @Description state=2 时必须提供 rejectReasonCode；选择 other 时必须填写 rejectReasonText。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.HouseStateReq   true  "分页获取API列表"
// @Success   200
// @Router    /house/approvalState [post]
func (h *HouseResourceApi) ApprovalStatus(c *gin.Context) {
	var req request.HouseStateReq
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if req.State == 2 {
		if !house.IsValidRejectReason(req.RejectReasonCode) || (req.RejectReasonCode == house.RejectReasonOther && strings.TrimSpace(req.RejectReasonText) == "") {
			response.FailWithMessage("请选择驳回原因；选择其他时请填写补充说明", c)
			return
		}
	}

	approvalStatus := house.ResourceApprovalRejected
	status := ""
	if req.State == 1 {
		approvalStatus = house.ResourceApprovalPassed
		status = house.ResourceStatusOnShelf // 上架
	} else if req.State == 2 {
		status = house.ResourceStatusOffShelf // 下架
	}
	err = ResourceService.SetApprovalStatusWithReason(req.Ids, approvalStatus, status, req.RejectReasonCode, req.RejectReasonText)
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}

// @Tags      Admin
// @Summary   后台房源审核列表
// @Description 列表新增发布人微信资料和返佣、团队房源相关数据。approvalStatus 可传“待审核”“通过”或“未通过”；不传时不按审核状态筛选。“待审核”会匹配空值及 NULL 的历史记录。isPromoted 和 hasPic 可分别传字符串 true/false 筛选是否推广及是否有图。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.SearchNameResource   true  "分页获取API列表"
// @Success   200   {object}  response.Response{data=response.PageResult{list=[]house.Resource},msg=string}  "分页获取API列表,返回包括列表,总数,页码,每页数量"
// @Router    /api/house/list [post]
func (h *HouseResourceApi) List(c *gin.Context) {
	h.listResources(c, "", false)
}

// LandlordDirectReviewList returns only pending landlord-direct resources for
// the admin review page.
// @Tags Admin
// @Summary [本期新增] 后台房东直租房源审核列表
// @Description 服务端固定筛选 source_type=landlord_direct 和待审核状态后再分页，支持上架状态和编辑时间筛选。
// @Accept application/json
// @Produce application/json
// @Param data body request.SearchNameResource true "分页和筛选条件"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response2.LandlordDirectReviewResponse}}
// @Router /house/landlordDirect/list [post]
func (h *HouseResourceApi) LandlordDirectReviewList(c *gin.Context) {
	h.listResources(c, house.ResourceSourceLandlordDirect, true)
}

// LandlordDirectAllList returns all landlord-direct resources for the separate
// admin landlord-direct inventory page.
// @Tags Admin
// @Summary [本期新增] 后台房东直租房源全部列表
// @Description 服务端固定筛选 source_type=landlord_direct 后再分页，支持审核状态、上架状态和编辑时间筛选。
// @Accept application/json
// @Produce application/json
// @Param data body request.SearchNameResource true "分页和筛选条件"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response2.LandlordDirectReviewResponse}}
// @Router /house/landlordDirect/all [post]
func (h *HouseResourceApi) LandlordDirectAllList(c *gin.Context) {
	h.listResources(c, house.ResourceSourceLandlordDirect, false)
}

func (h *HouseResourceApi) listResources(c *gin.Context, forcedSourceType string, pendingOnly bool) {
	var pageInfo request.SearchNameResource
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
	if pendingOnly {
		// The review page is intentionally limited to resources awaiting a
		// decision. Ignore a client supplied approvalStatus so it cannot turn
		// this endpoint into an all-status landlord-direct list.
		pageInfo.ApprovalStatus = "待审核"
	}
	var (
		list  interface{}
		total int64
		uId   uint
	)

	//if len(pageInfo.Phone) > 0 {
	//	u := UserService.FindUserByMobile(pageInfo.Phone)
	//	if u != nil {
	//		uId = u.ID
	//	} else {
	//		response.FailWithMessage("经纪人手机号不存在", c)
	//		return
	//	}
	//}

	sourceType := pageInfo.SourceType
	if forcedSourceType != "" {
		sourceType = forcedSourceType
	}
	list, total, err = ResourceService.GetPage(pageInfo.XiaoquId, uId, pageInfo.ApprovalStatus, "", pageInfo.PageInfo, pageInfo.OrderKey, pageInfo.Desc, request.SearchOther{
		Phone:          pageInfo.Phone,
		SourceType:     sourceType,
		Status:         pageInfo.Status,
		IsPromoted:     pageInfo.IsPromoted,
		HasPic:         pageInfo.HasPic,
		UpdatedAtStart: pageInfo.UpdatedAtStart,
		UpdatedAtLast:  pageInfo.UpdatedAtLast,
	})
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}

	resourceList := list.([]house.Resource)
	var userIds []uint
	for _, item := range resourceList {
		userIds = append(userIds, item.Owner)
	}
	userMap := make(map[uint]system.SysUser)
	if len(userIds) > 0 {
		users, _ := UserService.GetUsersByIds(userIds)
		for _, user := range users {
			userMap[user.ID] = user
		}
	}
	var landlordReviewMeta map[uint]houseService.LandlordDirectReviewMeta
	if forcedSourceType == house.ResourceSourceLandlordDirect {
		resourceIDs := make([]uint, 0, len(resourceList))
		for _, item := range resourceList {
			resourceIDs = append(resourceIDs, item.ID)
		}
		landlordReviewMeta, err = ResourceService.LoadLandlordDirectReviewMeta(resourceIDs)
		if err != nil {
			global.GVA_LOG.Error("获取房东直租审核信息失败!", zap.Error(err))
			response.FailWithMessage("获取失败", c)
			return
		}
	}
	if forcedSourceType == house.ResourceSourceLandlordDirect {
		result := make([]response2.LandlordDirectReviewResponse, 0, len(resourceList))
		for _, item := range resourceList {
			item.Status = landlordDirectReviewStatus(item.Status, item.ApprovalStatus)
			row := response2.LandlordDirectReviewResponse{ResourceVisitResponse: response2.ResourceVisitResponse{Resource: item}}
			if user, ok := userMap[item.Owner]; ok {
				row.WxNo = user.WxNo
				row.WxNickName = user.WxNickName
				row.HeaderImg = user.HeaderImg
				row.Phone = user.Phone
			}
			if meta, ok := landlordReviewMeta[item.ID]; ok {
				row.LandlordName = meta.LandlordName
				row.LandlordVerified = meta.LandlordVerified
				row.LandlordAuthorizedPhone = meta.LandlordAuthorizedPhone
				row.LandlordPublicPhone = meta.LandlordPublicPhone
				row.SubmitterUserID = meta.SubmitterUserID
				row.SubmitterName = meta.SubmitterName
				row.SubmitterPhone = meta.SubmitterPhone
				row.SubmitterCompany = meta.SubmitterCompany
				row.SubmitterSource = meta.SubmitterSource
				row.PromiseSnapshot = meta.PromiseSnapshot
				row.WechatAdded = meta.WechatAdded
			}
			result = append(result, row)
		}
		response.OkWithDetailed(response.PageResult{
			List: result, Total: total, Page: pageInfo.Page, PageSize: pageInfo.PageSize,
		}, "获取成功", c)
		return
	}

	var result []response2.ResourceVisitResponse
	for _, item := range resourceList {
		row := response2.ResourceVisitResponse{Resource: item}
		if user, ok := userMap[item.Owner]; ok {
			row.WxNo = user.WxNo
			row.WxNickName = user.WxNickName
			row.HeaderImg = user.HeaderImg
			row.Phone = user.Phone
		}
		result = append(result, row)
	}
	response.OkWithDetailed(response.PageResult{
		List:     result,
		Total:    total,
		Page:     pageInfo.Page,
		PageSize: pageInfo.PageSize,
	}, "获取成功", c)

	return
}

// landlordDirectReviewStatus exposes the business status expected by the
// landlord-direct review page. A newly authorized or resubmitted listing is
// stored as off-shelf with an empty approval status until an admin reviews it;
// that combination must be shown as pending review instead of off-shelf.
func landlordDirectReviewStatus(status, approvalStatus string) string {
	if approvalStatus == house.ResourceApprovalNone {
		return "待审核"
	}
	return status
}

// @Tags      Admin
// @Summary   删除房源
// @accept    application/json
// @Produce   application/json
// @Param    data  query    string  true  "id"
// @Success   200   {object}  response.Response{data=string}  "结果"
// @Router    /api/house/del [post]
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

// @Tags      Admin
// @Summary   [本期变更] 后台我的房源列表
// @Description 返回微信资料、返佣金额、已上架数量和剩余可上架数量。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.MySearchResource   true  "分页获取API列表"
// @Success   200   {object}  response.Response{data=response.PageResult{list=[]house.Resource},msg=string}  "分页获取API列表,返回包括列表,总数,页码,每页数量"
// @Router    /api/house/my [post]
func (h *HouseResourceApi) ListByUserId(c *gin.Context) {
	var pageInfo request.MySearchResource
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
	pageInfo.PageInfo.Keyword = pageInfo.DoorNo
	list, total, err := ResourceService.GetPage(pageInfo.XiaoquId, userId, "", pageInfo.Status, pageInfo.PageInfo, pageInfo.OrderKey, pageInfo.Desc, request.SearchOther{})
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	user, _ := UserService.FindUserById(int(userId))
	resourceList := list.([]house.Resource)
	count, _ := ResourceService.CountOnShelfByUser(userId)
	// 上架总数取自权益批次，和 ensurePublishQuota 的判断同一个来源。
	publishTotal, err := MembershipEntitlementService.TotalCapacity(userId, membershipModel.EntitlementPublishSlot)
	if err != nil {
		global.GVA_LOG.Error("读取上架额度失败", zap.Uint("userID", userId), zap.Error(err))
	}
	var result []response2.MyResourceResponse
	for _, item := range resourceList {
		result = append(result, response2.MyResourceResponse{
			Resource:           item,
			WxNo:               user.WxNo,
			WxNickName:         user.WxNickName,
			HeaderImg:          user.HeaderImg,
			PublishQuotaTotal:  publishTotal,
			PublishQuotaUsed:   int(count),
			PublishQuotaRemain: maxInt(publishTotal-int(count), 0),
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
// @Tags     Admin
// @Summary  [本期变更] 后台创建房源
// @Description 支持房东房源类型、返佣金额，并自动联动团队房源标识和发布人手机号。
// @Produce  application/json
// @Param    data  body      house.Resource  true  "初始化内容"
// @Success  200   {object}  response.Response{data=string}  "结果"
// @Router   /api/house/create [post]
func (h *HouseResourceApi) Create(c *gin.Context) {
	var req house.Resource
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	req.Owner = utils.GetUserID(c) // 获取登陆用户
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
	req.Area = xiaoqu.Area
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
	response.Ok(c)
}

// Edit
// @Tags     Admin
// @Summary  [本期变更] 后台编辑房源
// @Description 支持修改房东房源类型、返佣金额和房源补充字段。
// @Produce  application/json
// @Param    data  body      house.Resource  true  "初始化内容"
// @Success  200   {object}  response.Response{data=string}  "结果"
// @Router   /api/house/edit [post]
func (h *HouseResourceApi) Edit(c *gin.Context) {
	var req house.Resource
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

	origin.Feature = req.Feature
	origin.Price = req.Price
	origin.CommissionPrice = req.CommissionPrice
	origin.Attachments = req.Attachments
	origin.HouseType = req.HouseType
	origin.RentType = req.RentType
	origin.Remarks = req.Remarks
	origin.DoorNo = req.DoorNo
	origin.RoomCode = req.RoomCode
	origin.Phone = req.Phone

	err = ResourceService.CreateOrUpdate(origin)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}

// BatchUpload
// @Tags     Admin
// @Summary  Excel批量上传房源
// @Description 按“本次 Excel 为准”同步当前用户房源：先下架旧上架房源，再把本次导入结果置为上架。支持上传时附带备注信息。示例文件见 server/docs/house-batch-upload-example.xlsx，字段说明见 server/docs/batch-upload-example.md。
// @Accept   multipart/form-data
// @Produce  application/json
// @Param    file  formData  file  true  "excel文件"
// @Param    remark  formData  string  false  "批量上传备注"
// @Success  200   {object}  response.Response{data=house.BatchUploadRecord}  "结果"
// @Router   /api/house/batchUpload [post]
func (h *HouseResourceApi) BatchUpload(c *gin.Context) {
	header, err := c.FormFile("file")
	if err != nil {
		response.FailWithMessage("请上传excel文件", c)
		return
	}

	userID := utils.GetUserID(c)
	record, err := ResourceService.BatchUpload(userID, header, c.PostForm("remark"))
	if err != nil {
		global.GVA_LOG.Error("批量上传房源失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}

	response.OkWithDetailed(record, "导入成功", c)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// FilterArea
// @Tags     Admin
// @Summary  获取区域列表（丰台区、朝阳区）
// @Produce  application/json
// @Param    data  query    string  true  "cityId"
// @Success  200   {object}  response.Response{data=map[string]response.Area}  "结果"
// @Router   /api/house/area [get]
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
				Name: district.Name,
				Id:   district.ID,
			})
		}

	}
	response.OkWithDetailed(list, "获取成功", c)

	return
}

// FilterOptions
// @Tags     Admin
// @Summary  后台获取房源筛选选项
// @Description 增加房东房源、返佣和团队房源相关筛选项。
// @Produce  application/json
// @Success  200   {object}  response.Response{data=map[string]map[string]string}  "结果"
// @Router   /api/house/options [get]
func (h *HouseResourceApi) FilterOptions(c *gin.Context) {

	options, err := ResourceService.FilterOptions()
	if err != nil {
		return
	}

	response.OkWithDetailed(options, "获取成功", c)

}

// FilterTypeOptions
// @Tags     Admin
// @Summary  后台获取新版房型筛选选项
// @Description 增加房东房源类型，以及协助对接房东、可带看分佣等亮点选项。
// @Produce  application/json
// @Success  200   {object}  response.Response{data=map[string]interface{}}  "结果"
// @Router   /api/house/type/options [get]
func (h *HouseResourceApi) FilterTypeOptions(c *gin.Context) {
	options, err := ResourceService.FilterOptions1()
	if err != nil {
		return
	}

	response.OkWithDetailed(map[string]interface{}{
		"houseType": options,
		"price":     map[string]string{"1": "500以下", "2": "500-1000元", "3": "1000-1500元", "4": "1500-2000元", "5": "2000-2500元", "6": "2500-3000元", "7": "3000元以上"},
	}, "获取成功", c)

}
