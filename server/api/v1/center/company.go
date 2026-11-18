package center

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 公司与成员（原型 11 / 12，R-27）。
//
// 经纪人侧接口：查可选公司、申请加入、看自己的公司和成员。
// 审批和添加成员也在这里——公司管理员是经纪人，不是平台运营，
// 他在小程序里完成审批，不进管理后台。

type CompanyApi struct{}

// SelectableList
// @Tags      Company
// @Summary   [新增] 可选择的公司列表
// @Description [新增接口] 只返回启用中的公司（R-27：停用公司不能被选择）。支持按名称模糊搜索。
// @Produce   application/json
// @Param     keyword  query     string  false  "公司名称关键字"
// @Success   200   {object}  response.Response{data=object}  "公司列表"
// @Router    /center/company/list [get]
func (a *CompanyApi) SelectableList(c *gin.Context) {
	list, err := CompanyService.ListSelectable(c.Query("keyword"))
	if err != nil {
		global.GVA_LOG.Error("查询公司列表失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// companyApplyRequest 申请加入公司。
type companyApplyRequest struct {
	// CompanyID 选择已有公司时传。和 CompanyName 二选一。
	CompanyID uint `json:"companyId"`
	// CompanyName 填写公司名称时传。原型 12 允许填写还不存在的公司，
	// 这种申请由运营在后台建好公司后再处理。
	CompanyName string `json:"companyName"`
	Remark      string `json:"remark"`
}

// Apply
// @Tags      Company
// @Summary   [新增] 申请加入公司
// @Description [新增接口] 提交后状态为待审核。同时只能有一条待审核申请；已在其他公司的用户不能申请。拒绝后可以再次申请。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      object  true  "申请参数"
// @Success   200   {object}  response.Response{data=object}  "申请记录"
// @Router    /center/company/apply [post]
func (a *CompanyApi) Apply(c *gin.Context) {
	var req companyApplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	userID := utils.GetUserID(c)
	result, err := CompanyService.Apply(userID, req.CompanyID, req.CompanyName, req.Remark)
	if err != nil {
		global.GVA_LOG.Error("申请加入公司失败!", zap.Uint("userID", userID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(result, "已提交，等待审批", c)
}

// My
// @Tags      Company
// @Summary   [新增] 我的公司
// @Description [新增接口] 返回当前用户所属公司和自己的角色。没有公司时 company 为 null，前端据此展示申请入口。
// @Produce   application/json
// @Success   200   {object}  response.Response{data=object}  "我的公司"
// @Router    /center/company/my [get]
func (a *CompanyApi) My(c *gin.Context) {
	userID := utils.GetUserID(c)
	company, member, err := CompanyService.MyCompany(userID)
	if err != nil {
		global.GVA_LOG.Error("查询我的公司失败!", zap.Uint("userID", userID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}

	// company 为 nil 表示没加入任何公司，不是错误。
	isAdmin := false
	if member != nil {
		isAdmin = member.IsAdmin()
	}
	response.OkWithDetailed(gin.H{
		"company": company,
		"member":  member,
		"isAdmin": isAdmin,
	}, "获取成功", c)
}

// Members
// @Tags      Company
// @Summary   [新增] 公司成员列表
// @Description [新增接口] 返回当前用户所属公司的成员。只能看自己公司的成员——公司 ID 从用户归属推导，不从请求参数取。
// @Produce   application/json
// @Success   200   {object}  response.Response{data=object}  "成员列表"
// @Router    /center/company/members [get]
func (a *CompanyApi) Members(c *gin.Context) {
	userID := utils.GetUserID(c)

	// 公司 ID 从用户的成员记录推导，不让前端传。
	// 让前端传的话，改一个数字就能看别家公司的成员名单和电话。
	_, member, err := CompanyService.MyCompany(userID)
	if err != nil {
		global.GVA_LOG.Error("查询公司成员失败!", zap.Uint("userID", userID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	if member == nil {
		response.FailWithMessage("您还未加入任何公司", c)
		return
	}

	list, err := CompanyService.ListMembers(member.CompanyID)
	if err != nil {
		global.GVA_LOG.Error("查询公司成员失败!", zap.Uint("companyID", member.CompanyID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(list, "获取成功", c)
}

// JoinRequests
// @Tags      Company
// @Summary   [新增] 加入申请列表（管理员）
// @Description [新增接口] 公司管理员查看本公司的加入申请。可按状态过滤，默认全部。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      object  true  "分页和状态"
// @Success   200   {object}  response.Response{data=response.PageResult}  "申请列表"
// @Router    /center/company/joinRequests [post]
func (a *CompanyApi) JoinRequests(c *gin.Context) {
	var req companyJoinListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	userID := utils.GetUserID(c)
	_, member, err := CompanyService.MyCompany(userID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if member == nil || !member.IsAdmin() {
		response.FailWithMessage("只有公司管理员可以查看加入申请", c)
		return
	}

	list, total, err := CompanyService.ListJoinRequests(member.CompanyID, req.Status, req.PageInfo)
	if err != nil {
		global.GVA_LOG.Error("查询加入申请失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(response.PageResult{
		List:     list,
		Total:    total,
		Page:     req.Page,
		PageSize: req.PageSize,
	}, "获取成功", c)
}

// Review
// @Tags      Company
// @Summary   [新增] 审批加入申请（管理员）
// @Description [新增接口] approve=true 通过，成为普通成员；false 拒绝，申请人可再次申请。重复审批会被拒绝。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      object  true  "审批参数"
// @Success   200
// @Router    /center/company/review [post]
func (a *CompanyApi) Review(c *gin.Context) {
	var req companyReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	// 管理员身份由服务层校验（assertReviewerIsAdmin）：
	// 它在事务内按申请所属公司判，比这里先查一次更准——
	// 这里查到的公司和申请的公司可能不是同一家。
	operatorID := utils.GetUserID(c)
	var err error
	if req.Approve {
		err = CompanyService.Approve(req.RequestID, operatorID)
	} else {
		err = CompanyService.Reject(req.RequestID, operatorID, req.Reason)
	}
	if err != nil {
		global.GVA_LOG.Error("审批加入申请失败!",
			zap.Uint("requestID", req.RequestID),
			zap.Bool("approve", req.Approve),
			zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}

	if req.Approve {
		response.OkWithMessage("已通过", c)
		return
	}
	response.OkWithMessage("已拒绝", c)
}

// AddMember
// @Tags      Company
// @Summary   [新增] 直接添加经纪人（管理员）
// @Description [新增接口] 跳过申请流程直接加人。约束同审批通过：用户必须存在、不能已在其他公司、公司必须启用。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      object  true  "用户ID"
// @Success   200
// @Router    /center/company/addMember [post]
func (a *CompanyApi) AddMember(c *gin.Context) {
	var req companyMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	operatorID := utils.GetUserID(c)
	_, member, err := CompanyService.MyCompany(operatorID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if member == nil {
		response.FailWithMessage("您还未加入任何公司", c)
		return
	}

	if err := CompanyService.AddMember(member.CompanyID, req.UserID, operatorID); err != nil {
		global.GVA_LOG.Error("添加公司成员失败!",
			zap.Uint("companyID", member.CompanyID),
			zap.Uint("targetUserID", req.UserID),
			zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("已添加", c)
}

// RemoveMember
// @Tags      Company
// @Summary   [新增] 移除成员（管理员）
// @Description [新增接口] 不能移除公司管理员。移除后该用户可以申请加入其他公司。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      object  true  "用户ID"
// @Success   200
// @Router    /center/company/removeMember [post]
func (a *CompanyApi) RemoveMember(c *gin.Context) {
	var req companyMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	operatorID := utils.GetUserID(c)
	_, member, err := CompanyService.MyCompany(operatorID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if member == nil {
		response.FailWithMessage("您还未加入任何公司", c)
		return
	}

	if err := CompanyService.RemoveMember(member.CompanyID, req.UserID, operatorID); err != nil {
		global.GVA_LOG.Error("移除公司成员失败!",
			zap.Uint("companyID", member.CompanyID),
			zap.Uint("targetUserID", req.UserID),
			zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("已移除", c)
}
