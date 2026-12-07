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
// 经纪人侧接口：查看公司和成员，公司管理员审批后台发起的邀请。

type CompanyApi struct{}

type companyApplyRequest struct {
	CompanyID uint   `json:"companyId" binding:"required"`
	Name      string `json:"name" binding:"required"`
	Phone     string `json:"phone" binding:"required"`
	Remark    string `json:"remark" binding:"max=255"`
}

// Apply
// @Tags Company
// @Summary [本期新增] 经纪人申请加入公司
// @Description 选择启用中的公司提交申请，公司管理员审核通过后加入。
// @Accept json
// @Produce json
// @Param data body companyApplyRequest true "公司ID和申请备注"
// @Success 200 {object} response.Response{data=object}
// @Router /center/company/apply [post]
func (a *CompanyApi) Apply(c *gin.Context) {
	var req companyApplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请选择公司，备注不能超过255字", c)
		return
	}
	application, err := CompanyService.ApplyToCompany(req.CompanyID, utils.GetAgentUserID(c), req.Name, req.Phone, req.Remark)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"requestId": application.ID, "status": application.Status}, "申请已提交", c)
}

// JoinRequests
// @Tags Company
// @Summary [本期变更] 公司管理员查看加入申请和后台邀请
// @Description 只返回本公司的经纪人申请和后台邀请。
// @Accept json
// @Produce json
// @Param data body companyInvitationListRequest true "分页和状态"
// @Success 200 {object} response.Response
// @Router /center/company/joinRequests [post]
func (a *CompanyApi) JoinRequests(c *gin.Context) {
	var req companyInvitationListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 100 {
		req.PageSize = 10
	}
	_, member, err := CompanyService.MyCompany(utils.GetUserID(c))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if member == nil || !member.IsAdmin() {
		response.FailWithMessage("只有公司管理员可以查看邀请", c)
		return
	}
	list, total, err := CompanyService.CompanyInvitations(member.CompanyID, req.Status, req.Page, req.PageSize)
	if err != nil {
		response.FailWithMessage("查询失败", c)
		return
	}
	response.OkWithDetailed(response.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, "获取成功", c)
}

// Review
// @Tags Company
// @Summary [本期变更] 公司管理员审批加入申请和后台邀请
// @Description approve 为 true 时加入公司，false 时拒绝。
// @Accept json
// @Produce json
// @Param data body companyInvitationReviewRequest true "邀请审批"
// @Success 200 {object} response.Response
// @Router /center/company/review [post]
func (a *CompanyApi) Review(c *gin.Context) {
	var req companyInvitationReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	if err := CompanyService.ReviewCompanyInvitation(req.RequestID, utils.GetUserID(c), *req.Approve, req.Reason); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}

// SelectableList
// @Tags      Company
// @Summary   [本期新增] 可选择的公司列表
// @Description 只返回启用中的公司（R-27：停用公司不能被选择）。支持按名称模糊搜索。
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

// My
// @Tags      Company
// @Summary   [本期新增] 我的公司
// @Description 返回当前用户所属公司、加入状态和自己的角色。joinStatus 为 approved（已加入）、pending（申请或邀请待审核）或 none（未申请）；待审核时 application 返回申请详情。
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
	pendingApplication, pendingCompany, err := CompanyService.PendingCompanyApplication(userID)
	if err != nil {
		global.GVA_LOG.Error("查询公司申请状态失败", zap.Uint("userID", userID), zap.Error(err))
		response.FailWithMessage("查询公司申请状态失败", c)
		return
	}

	isAdmin := false
	joinStatus := "none"
	if member != nil {
		isAdmin = member.IsAdmin()
		joinStatus = "approved"
	} else if pendingApplication != nil {
		joinStatus = "pending"
		// 返回申请目标公司，避免旧版小程序仅按 company == null
		// 判断“未申请”而反复展示申请框。member 仍为 null，不能视为已加入。
		company = pendingCompany
	}
	response.OkWithDetailed(gin.H{
		"company":     company,
		"member":      member,
		"isAdmin":     isAdmin,
		"joinStatus":  joinStatus,
		"application": pendingApplication,
	}, "获取成功", c)
}

// Members
// @Tags      Company
// @Summary   [本期新增] 公司成员列表
// @Description 返回当前用户所属公司的成员。只能看自己公司的成员——公司 ID 从用户归属推导，不从请求参数取。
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

// RemoveMember
// @Tags      Company
// @Summary   [本期新增] 移除成员（管理员）
// @Description 不能移除公司管理员。移除后该用户可由后台加入其他公司。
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
