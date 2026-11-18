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

// paymentRegisterRequest 登记线下收款。
//
// 不复用 membershipService.GrantRequest 做 binding：那个结构体带 OperatorID，
// 挂上 json tag 后前端就能传，等于让调用方自己声明自己是谁。
// 操作人必须从 token 取。
type paymentRegisterRequest struct {
	UserID      uint   `json:"userId" binding:"required"`
	ProductType string `json:"productType" binding:"required"`
	ProductCode string `json:"productCode" binding:"required"`
	// Amount 收款金额，单位分。前端传分，不传元——
	// 传元会在前端做一次浮点乘法，1980 这种金额会变成 1979.9999999。
	Amount int `json:"amount"`
	// PaymentDate 实际收款日期，格式 2006-01-02。
	PaymentDate string `json:"paymentDate" binding:"required"`
	// StartsAt 权益生效时间，可空，空表示从收款日期起算。
	StartsAt string `json:"startsAt"`
	// DurationDays 覆盖商品默认天数，0 表示用商品配置。
	DurationDays int    `json:"durationDays"`
	Remark       string `json:"remark"`
	VoucherURL   string `json:"voucherUrl"`
	// IdempotencyKey 幂等键，必填（R-21）。
	// 前端用「用户ID+商品编码+收款日期」拼，重复提交返回原结果。
	IdempotencyKey string `json:"idempotencyKey" binding:"required"`
}

// PaymentRegister
// @Tags      MembershipAdmin
// @Summary   [新增] 登记线下收款并开通权益
// @Description [新增接口] 收款登记和权益发放在一个事务内完成，支持幂等（R-21）。重复幂等键返回原发放结果，不重复增加额度。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      object  true  "收款参数"
// @Success   200   {object}  response.Response{data=object}  "发放结果"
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
		UserID:       req.UserID,
		ProductType:  req.ProductType,
		ProductCode:  req.ProductCode,
		Amount:       req.Amount,
		PaymentDate:  paymentDate,
		StartsAt:     startsAt,
		DurationDays: req.DurationDays,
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
	PaymentID uint   `json:"paymentId" binding:"required"`
	Reason    string `json:"reason" binding:"required"`
}

// PaymentCancel
// @Tags      MembershipAdmin
// @Summary   [新增] 作废线下收款
// @Description [新增接口] 作废不删记录，生成反向权益流水。已被使用过的权益不允许作废，需转人工处理。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      object  true  "作废参数"
// @Success   200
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
// @Summary   [新增] 收款记录查询
// @Description [新增接口] R-26 的数据来源，按实际收款日期倒序。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      object  true  "查询参数"
// @Success   200   {object}  response.Response{data=response.PageResult}  "收款记录"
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

// ProductList
// @Tags      MembershipAdmin
// @Summary   [新增] 商品配置列表
// @Description [新增接口] 返回会员套餐和独立权益包的全部配置（含已下架），供后台编辑。
// @Produce   application/json
// @Success   200   {object}  response.Response{data=object}  "商品配置"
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
	response.OkWithDetailed(gin.H{
		"plans":    plans,
		"packages": packages,
	}, "获取成功", c)
}

// PlanSave
// @Tags      MembershipAdmin
// @Summary   [新增] 保存会员套餐配置
// @Description [新增接口] 按编码新增或更新。改配置只影响新购买实例，已购买的用户读自己的套餐快照。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      membership.MembershipPlan  true  "套餐配置"
// @Success   200
// @Router    /house/membership/plan/save [post]
func (a *MembershipAdminApi) PlanSave(c *gin.Context) {
	var plan membershipModel.MembershipPlan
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
// @Summary   [新增] 保存独立权益包配置
// @Description [新增接口] 按编码新增或更新。录房包和直租查看包都走这个接口，由 entitlementType 区分。
// @accept    application/json
// @Produce   application/json
// @Param     data  body      membership.EntitlementPackage  true  "权益包配置"
// @Success   200
// @Router    /house/membership/package/save [post]
func (a *MembershipAdminApi) PackageSave(c *gin.Context) {
	var pkg membershipModel.EntitlementPackage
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
// @Summary   [新增] 查看某个用户的权益明细
// @Description [新增接口] 返回该用户的会员实例、各权益汇总和批次明细，供客服排查「为什么我的额度不够」。
// @Produce   application/json
// @Param     userId  query     int  true  "用户ID"
// @Success   200   {object}  response.Response{data=object}  "权益明细"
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
