package center

import "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"

// 公司接口的请求结构体。
//
// 单独一个文件是为了让 company.go 里只有 handler——
// 那边已经有 8 个方法，请求体混在里面要翻很久才能找到某个字段。
//
// 这些结构体都不带 CompanyID：公司归属一律从登录用户的成员记录推导。
// 让前端传 CompanyID 的话，改一个数字就能审批别家公司的申请、
// 看别家的成员名单和电话。

// companyJoinListRequest 加入申请列表的查询参数。
type companyJoinListRequest struct {
	request.PageInfo
	// Status 可选，空表示全部。取值见 membership.Join*。
	Status string `json:"status"`
}

// companyReviewRequest 审批加入申请。
type companyReviewRequest struct {
	RequestID uint `json:"requestId" binding:"required"`
	// Approve true 通过，false 拒绝。
	//
	// 用一个布尔值而不是两个接口：通过和拒绝的前置校验完全一样
	//（申请存在、未处理过、操作人是管理员），分两个接口要把这些校验
	// 写两遍，迟早只改一边。
	Approve bool `json:"approve"`
	// Reason 拒绝原因，拒绝时填。通过时忽略。
	Reason string `json:"reason"`
}

// companyMemberRequest 添加或移除成员。
type companyMemberRequest struct {
	UserID uint `json:"userId" binding:"required"`
}
