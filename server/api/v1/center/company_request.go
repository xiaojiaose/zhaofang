package center

// companyMemberRequest 添加或移除成员。
type companyMemberRequest struct {
	UserID uint `json:"userId" binding:"required"`
}

type companyInvitationListRequest struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Status   string `json:"status"`
}
type companyInvitationReviewRequest struct {
	RequestID uint   `json:"requestId" binding:"required"`
	Approve   *bool  `json:"approve" binding:"required"`
	Reason    string `json:"reason"`
}
