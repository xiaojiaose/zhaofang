package house

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/house"
)

// InviteRecordQuery is the agent-facing invitation history query.
type InviteRecordQuery struct {
	InviterUserID uint
	Status        string
	Page          int
	PageSize      int
}

// InviteRecordSummary contains aggregate counts for the invitation page.
type InviteRecordSummary struct {
	ViewedCount        int64 `json:"viewedCount"`
	ContactViewedCount int64 `json:"contactViewedCount"`
	ContactedCount     int64 `json:"contactedCount"`
}

// InviteRecordView is the safe, agent-facing representation of an invitation.
// It intentionally does not include viewer or caller identity.
type InviteRecordView struct {
	InviteID           uint       `json:"inviteId"`
	InviteNo           string     `json:"inviteNo"`
	ResourceID         uint       `json:"resourceId"`
	Xiaoqu             string     `json:"xiaoqu"`
	HouseType          string     `json:"houseType"`
	DoorNo             string     `json:"doorNo"`
	Price              int        `json:"price"`
	Status             string     `json:"status"`
	StatusLabel        string     `json:"statusLabel"`
	RejectReason       string     `json:"rejectReason"`
	RejectReasonText   string     `json:"rejectReasonText"`
	ExpiresAt          time.Time  `json:"expiresAt"`
	AuthorizedAt       *time.Time `json:"authorizedAt"`
	ViewedCount        int64      `json:"viewedCount"`
	ContactViewedCount int64      `json:"contactViewedCount"`
	ContactedCount     int64      `json:"contactedCount"`
}

// InviteRecords returns an agent's own invitations and aggregate counts.
func (service *LandlordInviteService) InviteRecords(q InviteRecordQuery) ([]InviteRecordView, int64, *InviteRecordSummary, error) {
	if q.InviterUserID == 0 {
		return nil, 0, nil, errors.New("请先登录")
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 100 {
		q.PageSize = 20
	}

	db := global.GVA_DB.Model(&model.LandlordInvite{}).Where("inviter_user_id = ?", q.InviterUserID)
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, nil, err
	}
	var invites []model.LandlordInvite
	if err := db.Order("id desc").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&invites).Error; err != nil {
		return nil, 0, nil, err
	}

	// Summary follows the same inviter and status filters as the list. This
	// keeps the page internally consistent when the user filters by status.
	summary, err := service.inviteRecordSummary(q.InviterUserID, q.Status)
	if err != nil {
		return nil, 0, nil, err
	}
	views, err := service.buildInviteRecordViews(invites)
	if err != nil {
		return nil, 0, nil, err
	}
	return views, total, summary, nil
}

type inviteResourceCounts struct {
	Viewed        int64
	ContactViewed int64
	Contacted     int64
}

func (service *LandlordInviteService) inviteRecordSummary(inviterID uint, status string) (*InviteRecordSummary, error) {
	var inviteIDs []uint
	q := global.GVA_DB.Model(&model.LandlordInvite{}).Where("inviter_user_id = ? AND resource_id > 0", inviterID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Pluck("resource_id", &inviteIDs).Error; err != nil {
		return nil, err
	}
	if len(inviteIDs) == 0 {
		return &InviteRecordSummary{}, nil
	}
	return service.countResourceEvents(inviteIDs)
}

func (service *LandlordInviteService) buildInviteRecordViews(invites []model.LandlordInvite) ([]InviteRecordView, error) {
	if len(invites) == 0 {
		return []InviteRecordView{}, nil
	}
	resourceIDs := make([]uint, 0, len(invites))
	for _, invite := range invites {
		if invite.ResourceID > 0 {
			resourceIDs = append(resourceIDs, invite.ResourceID)
		}
	}
	resources := make(map[uint]model.Resource, len(resourceIDs))
	if len(resourceIDs) > 0 {
		var rows []model.Resource
		if err := global.GVA_DB.Where("id IN ?", resourceIDs).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			resources[row.ID] = row
		}
	}
	counts, err := service.resourceEventCounts(resourceIDs)
	if err != nil {
		return nil, err
	}
	result := make([]InviteRecordView, 0, len(invites))
	for _, invite := range invites {
		resource, exists := resources[invite.ResourceID]
		if !exists && invite.DraftResource != "" {
			// Pending invitations have no house_resources row yet. The draft is
			// safe to decode because it was written by the invitation service.
			_ = json.Unmarshal([]byte(invite.DraftResource), &resource)
		}
		item := InviteRecordView{
			InviteID: invite.ID, InviteNo: invite.InviteNo, ResourceID: invite.ResourceID,
			Xiaoqu: resource.Xiaoqu, HouseType: resource.HouseType, DoorNo: resource.DoorNo,
			Price: resource.Price, ExpiresAt: invite.ExpiresAt, AuthorizedAt: invite.AuthorizedAt,
		}
		item.Status = inviteRecordStatus(invite, resource, exists, time.Now())
		item.StatusLabel = inviteRecordStatusLabel(item.Status)
		if exists && resource.ApprovalStatus == model.ResourceApprovalRejected {
			item.RejectReason = model.RejectReasonLabel(resource.ApprovalRejectReasonCode)
			item.RejectReasonText = resource.ApprovalRejectReasonText
		}
		if c, ok := counts[invite.ResourceID]; ok {
			item.ViewedCount, item.ContactViewedCount, item.ContactedCount = c.Viewed, c.ContactViewed, c.Contacted
		}
		result = append(result, item)
	}
	return result, nil
}

func (service *LandlordInviteService) resourceEventCounts(resourceIDs []uint) (map[uint]inviteResourceCounts, error) {
	counts := make(map[uint]inviteResourceCounts, len(resourceIDs))
	if len(resourceIDs) == 0 {
		return counts, nil
	}
	var resources []model.Resource
	if err := global.GVA_DB.Where("id IN ?", resourceIDs).Find(&resources).Error; err != nil {
		return nil, err
	}
	for _, resource := range resources {
		counts[resource.ID] = inviteResourceCounts{Viewed: int64(resource.View)}
	}
	var rows []struct {
		ResourceID uint
		Total      int64
	}
	if err := global.GVA_DB.Model(&model.ContactEvent{}).Select("resource_id, COUNT(*) AS total").Where("resource_id IN ? AND event_type = ?", resourceIDs, model.ContactEventReveal).Group("resource_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		c := counts[row.ResourceID]
		c.ContactViewed = row.Total
		counts[row.ResourceID] = c
	}
	rows = nil
	if err := global.GVA_DB.Model(&model.CallRecord{}).Select("resource_id, COUNT(*) AS total").Where("resource_id IN ? AND status IN ?", resourceIDs, []string{model.CallStatusCalling, model.CallStatusFinished}).Group("resource_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		c := counts[row.ResourceID]
		c.Contacted = row.Total
		counts[row.ResourceID] = c
	}
	return counts, nil
}

func (service *LandlordInviteService) countResourceEvents(resourceIDs []uint) (*InviteRecordSummary, error) {
	counts, err := service.resourceEventCounts(resourceIDs)
	if err != nil {
		return nil, err
	}
	summary := &InviteRecordSummary{}
	for _, c := range counts {
		summary.ViewedCount += c.Viewed
		summary.ContactViewedCount += c.ContactViewed
		summary.ContactedCount += c.Contacted
	}
	return summary, nil
}

func inviteRecordStatus(invite model.LandlordInvite, resource model.Resource, resourceExists bool, now time.Time) string {
	if invite.Status == model.InviteStatusPendingAuth && !now.Before(invite.ExpiresAt) {
		return InviteRecordStatusExpired
	}
	if invite.Status == model.InviteStatusPendingAuth {
		return InviteRecordStatusPendingAuth
	}
	if invite.Status == model.InviteStatusExpired {
		return InviteRecordStatusExpired
	}
	if invite.Status == model.InviteStatusAuthorized && resourceExists {
		if resource.ApprovalStatus == model.ResourceApprovalRejected {
			return InviteRecordStatusRejected
		}
		if resource.Status == model.ResourceStatusOnShelf && resource.ApprovalStatus == model.ResourceApprovalPassed {
			return InviteRecordStatusOnShelf
		}
		// 房东授权后新建的房源初始为「已下架 + 未审核」；
		// 未审核状态优先于房源 status，否则会误显示为「已下架」。
		if resource.ApprovalStatus == model.ResourceApprovalNone {
			return InviteRecordStatusPendingReview
		}
		if resource.Status == model.ResourceStatusOffShelf {
			return InviteRecordStatusOffShelf
		}
		return InviteRecordStatusPendingReview
	}
	return invite.Status
}

const (
	InviteRecordStatusPendingAuth   = "pending_owner_auth"
	InviteRecordStatusPendingReview = "pending_review"
	InviteRecordStatusOnShelf       = "on_shelf"
	InviteRecordStatusExpired       = "expired"
	InviteRecordStatusOffShelf      = "off_shelf"
	InviteRecordStatusRejected      = "rejected"
)

func inviteRecordStatusLabel(status string) string {
	switch status {
	case InviteRecordStatusPendingAuth:
		return "待业主授权"
	case InviteRecordStatusPendingReview:
		return "待审核"
	case InviteRecordStatusOnShelf:
		return "已上架"
	case InviteRecordStatusExpired:
		return "已过期"
	case InviteRecordStatusOffShelf:
		return "已下架"
	case InviteRecordStatusRejected:
		return "未通过"
	case model.InviteStatusCancelled:
		return "已取消"
	case model.InviteStatusFailed:
		return "授权失败"
	default:
		return status
	}
}
