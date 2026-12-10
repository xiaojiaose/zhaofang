package resource

import (
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 后台会员和权益管理（R-19 / R-21，规格 8.2）。
//
// R-19：收款是微信线下收款，后台登记金额、套餐、时长、日期和操作人。
// 所以这组接口是权益开通的唯一入口——小程序侧没有任何下单动作。

type MembershipAdminApi struct{}

type membershipAdminListRequest struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Phone    string `json:"phone"`
	Status   string `json:"status"`
}

type membershipDisableRequest struct {
	PaymentID uint   `json:"paymentId" binding:"required"`
	Reason    string `json:"reason" binding:"required"`
}

// paymentRegisterRequest 登记线下收款。
//
// 不复用 membershipService.GrantRequest 做 binding：那个结构体带 OperatorID，
// 挂上 json tag 后前端就能传，等于让调用方自己声明自己是谁。
// 操作人必须从 token 取。
type paymentRegisterRequest struct {
	// UserID 经纪人 sys_users.id；不是手机号，也不是房东 wx_users.id。
	UserID uint `json:"userId" binding:"required"`
	// ProductType 商品类型：membership 会员套餐，package 独立权益包。
	ProductType string `json:"productType" binding:"required"`
	// ProductCode 后台商品配置编码。默认会员套餐：free、basic、premium；默认独立权益包：publish_pack_10、landlord_contact_5、promotion_pack_10。实际可用编码以商品配置列表为准。
	ProductCode string `json:"productCode" binding:"required"`
	// Amount 收款金额，单位分。前端传分，不传元——
	// 传元会在前端做一次浮点乘法，1980 这种金额会变成 1979.9999999。
	Amount int `json:"amount"`
	// PaymentDate 实际收款日期，格式 2006-01-02。
	PaymentDate string `json:"paymentDate" binding:"required"`
	// StartsAt 权益生效时间，可空，空表示从收款日期起算。
	StartsAt string `json:"startsAt"`
	// DurationDays 覆盖商品默认天数，0 表示用商品配置。
	DurationDays int `json:"durationDays"`
	// RentContactQuota 本次会员直租查看次数；不传使用套餐默认值，可传 0。
	RentContactQuota *int `json:"rentContactQuota"`
	// PublishQuota 本次会员可上架房源额度；不传使用套餐默认值，可传 0。
	PublishQuota *int `json:"publishQuota"`
	// PromotionQuota 本次会员推广额度；不传使用套餐默认值，可传 0。
	PromotionQuota *int `json:"promotionQuota"`
	// Quantity 本次独立权益包数量；不传使用商品默认值，传入时必须大于 0。
	Quantity *int `json:"quantity"`
	// Remark 收款或开通备注。
	Remark string `json:"remark"`
	// VoucherURL 收款凭证图片地址。
	VoucherURL string `json:"voucherUrl"`
	// IdempotencyKey 幂等键，必填（R-21）。
	// 前端用「用户ID+商品编码+收款日期」拼，重复提交返回原结果。
	IdempotencyKey string `json:"idempotencyKey" binding:"required"`
}

// PaymentRegister
// @Tags      MembershipAdmin
// @Summary   [本期新增] 开通会员权益
// @Description 后台登记线下收款并发放权益。productType 为 membership（会员套餐）或 package（独立权益包）。默认 productCode：membership 可用 free、basic、premium；package 可用 publish_pack_10、landlord_contact_5、promotion_pack_10，实际商品以 /house/membership/product/list 返回为准。会员套餐可通过 rentContactQuota、publishQuota、promotionQuota 覆盖本次发放额度，不传沿用商品配置，0 表示不发放该项。独立权益包可通过 quantity 覆盖本次数量，必须大于 0；不传沿用商品配置。amount 单位为分；paymentDate 和 startsAt 格式为 YYYY-MM-DD，startsAt 可省略；durationDays 为 0 时采用商品配置时长。相同 idempotencyKey 重试返回原结果。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      paymentRegisterRequest  true  "收款和权益发放参数"
// @Success   200   {object}  response.Response{data=membershipService.GrantResult}  "收款单、会员实例或权益批次及幂等状态"
// @Router    /house/membership/payment [post]
func (a *MembershipAdminApi) PaymentRegister(c *gin.Context) {
	var req paymentRegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	paymentDate, err := time.ParseInLocation(time.DateOnly, req.PaymentDate, time.Local)
	if err != nil {
		// 不用 time.Parse：那个按 UTC 解析，收款日期会偏一天，
		// 按日期统计营收时边界日的数据会落到前一天（R-26）。
		response.FailWithMessage("收款日期格式应为 2006-01-02", c)
		return
	}
	var startsAt time.Time
	if req.StartsAt != "" {
		startsAt, err = time.ParseInLocation(time.DateOnly, req.StartsAt, time.Local)
		if err != nil {
			response.FailWithMessage("生效日期格式应为 2006-01-02", c)
			return
		}
	}

	result, err := MembershipGrantService.Grant(membershipService.GrantRequest{
		UserID:           req.UserID,
		ProductType:      req.ProductType,
		ProductCode:      req.ProductCode,
		Amount:           req.Amount,
		PaymentDate:      paymentDate,
		StartsAt:         startsAt,
		DurationDays:     req.DurationDays,
		RentContactQuota: req.RentContactQuota,
		PublishQuota:     req.PublishQuota,
		PromotionQuota:   req.PromotionQuota,
		Quantity:         req.Quantity,
		// 操作人从 token 取，不信任请求体。
		OperatorID:     utils.GetUserID(c),
		Remark:         req.Remark,
		VoucherURL:     req.VoucherURL,
		IdempotencyKey: req.IdempotencyKey,
	})
	if err != nil {
		global.GVA_LOG.Error("登记线下收款失败!",
			zap.Uint("targetUserID", req.UserID),
			zap.String("productCode", req.ProductCode),
			zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}

	// 区分首次发放和幂等重放：不区分的话，运营重复点一次
	// 会看到同样的成功提示，以为又开通了一份。
	message := "开通成功"
	if result.Replayed {
		message = "该收款已登记过，返回原发放结果"
	}
	response.OkWithDetailed(result, message, c)
}

// paymentCancelRequest 作废收款。
type paymentCancelRequest struct {
	// PaymentID 要作废的线下收款记录 ID。
	PaymentID uint `json:"paymentId" binding:"required"`
	// Reason 作废原因。
	Reason string `json:"reason" binding:"required"`
}

// membershipProductList is the backend product configuration response.
type membershipProductList struct {
	Plans    []membershipModel.MembershipLevelPackage   `json:"plans"`
	Packages []membershipModel.MembershipBenefitPackage `json:"packages"`
}

// PaymentCancel
// @Tags      MembershipAdmin
// @Summary   [本期新增] 作废线下收款
// @Description 作废不删记录，生成反向权益流水。已被使用过的权益不允许作废，需转人工处理。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      paymentCancelRequest  true  "作废收款参数"
// @Success   200   {object}  response.Response  "作废结果"
// @Router    /house/membership/payment/cancel [post]
func (a *MembershipAdminApi) PaymentCancel(c *gin.Context) {
	var req paymentCancelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	if err := MembershipGrantService.CancelPayment(req.PaymentID, utils.GetUserID(c), req.Reason); err != nil {
		global.GVA_LOG.Error("作废收款失败!", zap.Uint("paymentID", req.PaymentID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("已作废", c)
}

// paymentListRequest 收款记录查询。
type paymentListRequest struct {
	request.PageInfo
	// UserID 可选，0 表示查全部。
	UserID uint `json:"userId"`
}

// PaymentList
// @Tags      MembershipAdmin
// @Summary   [本期新增] 收款记录查询
// @Description R-26 的数据来源，按实际收款日期倒序。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      paymentListRequest  true  "收款查询参数"
// @Success   200   {object}  response.Response{data=response.PageResult{list=[]membershipModel.OfflinePayment}}  "收款记录"
// @Router    /house/membership/payment/list [post]
func (a *MembershipAdminApi) PaymentList(c *gin.Context) {
	var req paymentListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	list, total, err := MembershipProductService.PaymentPage(req.UserID, req.PageInfo)
	if err != nil {
		global.GVA_LOG.Error("查询收款记录失败!", zap.Error(err))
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

// MemberList returns one paginated row per membership or benefit-package grant.
// @Tags MembershipAdmin
// @Summary [本期新增] 会员及权益开通列表
// @Description 按手机号和状态分页返回每笔会员/独立权益包开通，权益数量使用开通时实际发放快照，不读取当前商品默认配置。
// @Accept json
// @Produce json
// @Param data body membershipAdminListRequest true "手机号、状态和分页参数"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]membershipService.AdminGrantListItem}}
// @Router /house/membership/list [post]
func (a *MembershipAdminApi) MemberList(c *gin.Context) {
	var req membershipAdminListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("查询参数不合法", c)
		return
	}
	list, total, page, pageSize, err := MembershipAdminListService.List(membershipService.AdminGrantListQuery{
		Phone: req.Phone, Status: req.Status, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(response.PageResult{List: list, Total: total, Page: page, PageSize: pageSize}, "获取成功", c)
}

// DisableGrant immediately revokes a membership/package grant but keeps the
// original offline payment active for revenue reporting.
// @Tags MembershipAdmin
// @Summary [本期新增] 立即停用会员权益
// @Description 停用指定收款对应的会员/权益包；保留收款记录。已用权益不返还，额度不足时按最近上架/推广优先下架或取消推广。必须填写原因。
// @Accept json
// @Produce json
// @Param data body membershipDisableRequest true "收款ID和停用原因"
// @Success 200 {object} response.Response
// @Router /house/membership/disable [post]
func (a *MembershipAdminApi) DisableGrant(c *gin.Context) {
	var req membershipDisableRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请填写收款记录和停用原因", c)
		return
	}
	if err := ResourceService.DisableMembershipPayment(req.PaymentID, utils.GetUserID(c), req.Reason); err != nil {
		global.GVA_LOG.Error("立即停用会员权益失败", zap.Uint("paymentID", req.PaymentID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("权益已停用", c)
}

// ProductList
// @Tags      MembershipAdmin
// @Summary   [本期新增] 商品配置列表
// @Description 返回会员套餐和独立权益包的全部配置（含已下架），供后台编辑。
// @Produce   application/json
// @Success   200   {object}  response.Response{data=membershipProductList}  "会员套餐和权益包配置"
// @Router    /house/membership/product/list [get]
func (a *MembershipAdminApi) ProductList(c *gin.Context) {
	// 后台传 false 取全部：已下架的套餐仍然要能看到和编辑，
	// 否则下架之后就再也改不回来了。
	plans, err := MembershipProductService.ListPlans(false)
	if err != nil {
		global.GVA_LOG.Error("查询套餐配置失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	packages, err := MembershipProductService.ListPackages(false)
	if err != nil {
		global.GVA_LOG.Error("查询权益包配置失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(membershipProductList{
		Plans:    plans,
		Packages: packages,
	}, "获取成功", c)
}

// PlanSave
// @Tags      MembershipAdmin
// @Summary   [本期新增] 保存会员套餐配置
// @Description 按编码新增或更新。改配置只影响新购买实例，已购买的用户读自己的套餐快照。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      membership.MembershipLevelPackage  true  "套餐配置"
// @Success   200
// @Router    /house/membership/plan/save [post]
func (a *MembershipAdminApi) PlanSave(c *gin.Context) {
	var plan membershipModel.MembershipLevelPackage
	if err := c.ShouldBindJSON(&plan); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := MembershipProductService.SavePlan(&plan); err != nil {
		global.GVA_LOG.Error("保存套餐配置失败!", zap.String("code", plan.Code), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("保存成功", c)
}

// PackageSave
// @Tags      MembershipAdmin
// @Summary   [本期新增] 保存独立权益包配置
// @Description 按编码新增或更新。录房包和直租查看包都走这个接口，由 entitlementType 区分。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      membership.MembershipBenefitPackage  true  "权益包配置"
// @Success   200
// @Router    /house/membership/package/save [post]
func (a *MembershipAdminApi) PackageSave(c *gin.Context) {
	var pkg membershipModel.MembershipBenefitPackage
	if err := c.ShouldBindJSON(&pkg); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := MembershipProductService.SavePackage(&pkg); err != nil {
		global.GVA_LOG.Error("保存权益包配置失败!", zap.String("code", pkg.Code), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("保存成功", c)
}

// UserEntitlement
// @Tags      MembershipAdmin
// @Summary   [本期新增] 查看某个用户的权益明细
// @Description 返回该用户的会员实例、各权益汇总和批次明细，供客服排查「为什么我的额度不够」。
// @Produce   application/json
// @Param     userId  query     int  true  "用户ID"
// @Success   200   {object}  response.Response{data=membershipService.CenterView}  "会员、权益汇总和权益批次明细"
// @Router    /house/membership/user [get]
func (a *MembershipAdminApi) UserEntitlement(c *gin.Context) {
	parsed, _ := strconv.ParseUint(c.Query("userId"), 10, 64)
	userID := uint(parsed)
	if userID == 0 {
		response.FailWithMessage("请指定用户", c)
		return
	}

	view, err := MembershipEntitlementService.GetCenterView(userID)
	if err != nil {
		global.GVA_LOG.Error("查询用户权益失败!", zap.Uint("userID", userID), zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(view, "获取成功", c)
}
