package resource

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 公司的后台查询（规格 §8.2 的 /company/admin/list）。

type CompanyAdminApi struct{}

type companyAdminJoinListRequest struct {
	// Page 页码，从 1 开始；小于等于 0 时按第 1 页处理。
	Page int `json:"page"`
	// PageSize 每页条数；无效值按默认值处理。
	PageSize int `json:"pageSize"`
	// Status 申请状态筛选，为空时查询全部状态。
	Status string `json:"status"`
}

// CompanyJoinRequests
// @Tags CompanyAdmin
// @Summary [本期新增] 公司管理员查看加入申请和邀请
// @Description 仅查看当前公司管理员所属公司的申请和邀请。
// @Accept json
// @Produce json
// @Param data body companyAdminJoinListRequest true "分页和状态"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]membershipService.CompanyInvitationView}}
// @Router /house/company/admin/joinRequests [post]
func (a *CompanyAdminApi) CompanyJoinRequests(c *gin.Context) {
	var req companyAdminJoinListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	_, member, err := CompanyService.MyCompany(utils.GetUserID(c))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if member == nil || !member.IsAdmin() {
		response.FailWithMessage("只有公司管理员可以查看申请", c)
		return
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 100 {
		req.PageSize = 10
	}
	list, total, err := CompanyService.CompanyInvitations(member.CompanyID, req.Status, req.Page, req.PageSize)
	if err != nil {
		response.FailWithMessage("查询失败", c)
		return
	}
	response.OkWithDetailed(response.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, "获取成功", c)
}

type companyAdminReviewRequest struct {
	// RequestID 待审核的加入申请或邀请 ID。
	RequestID uint `json:"requestId" binding:"required"`
	// Approve 是否通过申请。
	Approve *bool `json:"approve" binding:"required"`
	// Reason 拒绝原因；通过时可为空。
	Reason string `json:"reason"`
}

// CompanyReviewRequest
// @Tags CompanyAdmin
// @Summary [本期新增] 公司管理员审核加入申请和邀请
// @Description 仅公司管理员可审核本公司的申请；通过后加入公司。
// @Accept json
// @Produce json
// @Param data body companyAdminReviewRequest true "申请ID和审核结果"
// @Success 200 {object} response.Response
// @Router /house/company/admin/review [post]
func (a *CompanyAdminApi) CompanyReviewRequest(c *gin.Context) {
	var req companyAdminReviewRequest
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

// CompanyList
// @Tags      CompanyAdmin
// @Summary   [本期新增] 公司列表（后台）
// @Description 按公司名和状态翻公司列表，带各公司成员数。status 为空时返回全部状态（含停用）——后台必须能找到停用的公司，不然停用之后就没法重新启用。这一点和经纪人侧的可选公司列表不同，那里只返回启用中的（R-27）。
// @Produce   application/json
// @Param     keyword   query  string  false  "公司名模糊匹配"
// @Param     status    query  string  false  "状态，空=全部"
// @Param     page      query  int     false  "页码"
// @Param     pageSize  query  int     false  "每页条数，上限 100"
// @Success   200  {object}  response.Response{data=response.PageResult{list=[]membershipService.CompanyAdminView}}  "公司列表"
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

type companyAdminCreateRequest struct {
	// Name 公司名称。
	Name string `json:"name" binding:"required"`
	// OwnerUserID 公司管理员经纪人用户 ID；与 ownerPhone 二选一。
	OwnerUserID uint `json:"ownerUserId"`
	// OwnerPhone 公司管理员手机号；与 ownerUserId 二选一。
	OwnerPhone string `json:"ownerPhone"`
}

type companyAdminCreateResponse struct {
	// CompanyID 新建公司的 ID。
	CompanyID uint `json:"companyId"`
}

type companyAdminInviteResponse struct {
	// InvitationID 新建的公司成员邀请 ID。
	InvitationID uint `json:"invitationId"`
	// Status 邀请状态，创建后为 pending。
	Status string `json:"status"`
}

// CompanyCreate
// @Tags CompanyAdmin
// @Summary [本期新增] 后台新增公司
// @Description 指定已存在的管理员用户 ID 或手机号；管理员自动成为公司成员。
// @Accept json
// @Produce json
// @Param data body companyAdminCreateRequest true "公司名称和管理员"
// @Success 200 {object} response.Response{data=companyAdminCreateResponse}
// @Router /house/company/admin/create [post]
func (a *CompanyAdminApi) CompanyCreate(c *gin.Context) {
	var req companyAdminCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请填写公司名称和管理员", c)
		return
	}
	ownerID, err := CompanyService.ResolveCompanyUser(req.OwnerUserID, req.OwnerPhone)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	company := membershipModel.Company{Name: req.Name, OwnerUserID: ownerID, Status: membershipModel.CompanyActive}
	if err := CompanyService.SaveCompany(&company); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(companyAdminCreateResponse{CompanyID: company.ID}, "创建成功", c)
}

type companyAdminStatusRequest struct {
	// CompanyID 要启用或停用的公司 ID。
	CompanyID uint `json:"companyId" binding:"required"`
	// Status 公司状态：active 启用，disabled 停用。
	Status string `json:"status" binding:"required"`
}

// CompanyStatus
// @Tags CompanyAdmin
// @Summary [本期新增] 后台启用或停用公司
// @Description 状态为 active 或 disabled；停用不影响已有成员。
// @Accept json
// @Produce json
// @Param data body companyAdminStatusRequest true "公司和状态"
// @Success 200 {object} response.Response{msg=string}
// @Router /house/company/admin/status [post]
func (a *CompanyAdminApi) CompanyStatus(c *gin.Context) {
	var req companyAdminStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	if err := CompanyService.SetCompanyStatus(req.CompanyID, req.Status); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}

// CompanyMembers
// @Tags CompanyAdmin
// @Summary [本期新增] 后台查看公司成员
// @Produce json
// @Param companyId query int true "公司 ID"
// @Success 200 {object} response.Response{data=[]membershipService.MemberView}
// @Router /house/company/admin/members [get]
func (a *CompanyAdminApi) CompanyMembers(c *gin.Context) {
	companyID := uintQuery(c, "companyId")
	if companyID == 0 {
		response.FailWithMessage("请指定公司", c)
		return
	}
	list, err := CompanyService.AdminMembers(companyID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithData(list, c)
}

type companyAdminMemberRequest struct {
	// CompanyID 公司 ID。
	CompanyID uint `json:"companyId" binding:"required"`
	// UserID 经纪人用户 ID；可与 phone 二选一。
	UserID uint `json:"userId"`
	// Phone 经纪人手机号；可与 userId 二选一。
	Phone string `json:"phone"`
}

// CompanyInviteMember
// @Tags CompanyAdmin
// @Summary [本期新增] 后台发起公司成员邀请
// @Description 创建待审批邀请，公司管理员审批通过后加入公司。
// @Accept json
// @Produce json
// @Param data body companyAdminMemberRequest true "公司和用户"
// @Success 200 {object} response.Response{data=companyAdminInviteResponse}
// @Router /house/company/admin/member/invite [post]
func (a *CompanyAdminApi) CompanyInviteMember(c *gin.Context) {
	var req companyAdminMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	userID, err := CompanyService.ResolveCompanyUser(req.UserID, req.Phone)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	invitation, err := CompanyService.CreateCompanyInvitation(req.CompanyID, userID, utils.GetUserID(c))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(companyAdminInviteResponse{InvitationID: invitation.ID, Status: invitation.Status}, "邀请已提交，等待公司管理员审批", c)
}

// CompanyRemoveMember
// @Tags CompanyAdmin
// @Summary [本期新增] 后台移除公司成员
// @Description 指定公司和用户，不能移除公司管理员。
// @Accept json
// @Produce json
// @Param data body companyAdminMemberRequest true "公司和用户"
// @Success 200 {object} response.Response
// @Router /house/company/admin/member/remove [post]
func (a *CompanyAdminApi) CompanyRemoveMember(c *gin.Context) {
	var req companyAdminMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	userID, err := CompanyService.ResolveCompanyUser(req.UserID, req.Phone)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := CompanyService.AdminRemoveMember(req.CompanyID, userID); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.Ok(c)
}
