package center

// companyMemberRequest 添加或移除成员。
type companyMemberRequest struct {
	// UserID 经纪人用户 ID。
	UserID uint `json:"userId" binding:"required"`
}

type companyDirectAddRequest struct {
	// Phone 已存在的经纪人账号手机号。
	Phone string `json:"phone" binding:"required"`
}

type companyInvitationListRequest struct {
	// Page 页码，从 1 开始。
	Page int `json:"page"`
	// PageSize 每页条数。
	PageSize int `json:"pageSize"`
	// Status 申请状态筛选；为空时查询全部状态。
	Status string `json:"status"`
}
type companyInvitationReviewRequest struct {
	// RequestID 待审核的申请或邀请 ID。
	RequestID uint `json:"requestId" binding:"required"`
	// Approve 是否批准加入公司。
	Approve *bool `json:"approve" binding:"required"`
	// Reason 拒绝原因；批准时可为空。
	Reason string `json:"reason"`
}
