package house

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
)

// 邀约的后台查询（规格 8.2 的 /invite/admin/list）。

// InviteAdminQuery 后台邀约查询条件。全部可选。
type InviteAdminQuery struct {
	Status          string
	InviterUserID   uint
	ResourceID      uint
	Xiaoqu          string
	DoorNo          string
	AuthorizedPhone string
	InviterPhone    string
	// Start / End 创建时间区间，半开 [Start, End)。
	// 和数据中心统计同一个口径，避免两处对"一天"的理解不一致。
	Start *time.Time
	End   *time.Time

	Page     int
	PageSize int
}

// InviteStatusSummary 各状态的邀约数量。
//
// 和列表一起返回而不是单独一个接口：后台页面顶部要显示状态分布，
// 分两个接口会让页面出现"列表显示 10 条待授权，统计显示 11 条"
// 这种时间差导致的不一致。
type InviteStatusSummary struct {
	PendingAuth int64 `json:"pendingAuth"`
	Authorized  int64 `json:"authorized"`
	Expired     int64 `json:"expired"`
	// Failed 和 Expired 必须分开（R-25）。
	// 合并之后数据中心的"邀约已过期"就永久算不对了。
	Failed    int64 `json:"failed"`
	Cancelled int64 `json:"cancelled"`
}

// AdminList 后台翻邀约列表。
func (service *LandlordInviteService) AdminList(q InviteAdminQuery) ([]house.LandlordInvite, int64, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 100 {
		q.PageSize = 20
	}

	db := inviteAdminQueryDB(q, true)

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []house.LandlordInvite
	err := db.Order("id desc").
		Offset((q.Page - 1) * q.PageSize).
		Limit(q.PageSize).
		Find(&list).Error
	return list, total, err
}

// StatusSummary 按状态统计邀约数量。
//
// 一条 GROUP BY 而不是五条 COUNT：五条查询会扫同一个索引五遍，
// 而且中间有新邀约进来时各状态的数字对不上总数。
func (service *LandlordInviteService) StatusSummary(q InviteAdminQuery) (*InviteStatusSummary, error) {
	db := inviteAdminQueryDB(q, false)

	type row struct {
		Status string
		Total  int64
	}
	var rows []row
	err := db.Select("status, COUNT(*) AS total").
		Group("status").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	summary := &InviteStatusSummary{}
	for _, r := range rows {
		switch r.Status {
		case house.InviteStatusPendingAuth:
			summary.PendingAuth = r.Total
		case house.InviteStatusAuthorized:
			summary.Authorized = r.Total
		case house.InviteStatusExpired:
			summary.Expired = r.Total
		case house.InviteStatusFailed:
			summary.Failed = r.Total
		case house.InviteStatusCancelled:
			summary.Cancelled = r.Total
		}
	}
	return summary, nil
}

// inviteAdminQueryDB applies shared filters to the list and state summary.
// Status and resource ID are list-only so the summary can show every state.
func inviteAdminQueryDB(q InviteAdminQuery, includeStatus bool) *gorm.DB {
	db := global.GVA_DB.Model(&house.LandlordInvite{})
	if includeStatus && q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if q.InviterUserID != 0 {
		db = db.Where("inviter_user_id = ?", q.InviterUserID)
	}
	if includeStatus && q.ResourceID != 0 {
		db = db.Where("resource_id = ?", q.ResourceID)
	}
	if q.Start != nil {
		db = db.Where("created_at >= ?", *q.Start)
	}
	if q.End != nil {
		db = db.Where("created_at < ?", *q.End)
	}
	if q.AuthorizedPhone != "" {
		db = db.Where("authorized_phone LIKE ?", "%"+q.AuthorizedPhone+"%")
	}
	if q.InviterPhone != "" {
		users := global.GVA_DB.Model(&system.SysUser{}).Select("id").Where("phone LIKE ?", "%"+q.InviterPhone+"%")
		db = db.Where("inviter_user_id IN (?)", users)
	}
	if q.Xiaoqu != "" {
		resources := global.GVA_DB.Model(&house.Resource{}).Select("id").Where("xiaoqu LIKE ?", "%"+q.Xiaoqu+"%")
		db = db.Where("(resource_id IN (?) OR draft_resource LIKE ?)", resources, "%\"xiaoqu\":\"%"+q.Xiaoqu+"%\"%")
	}
	if q.DoorNo != "" {
		resources := global.GVA_DB.Model(&house.Resource{}).Select("id").Where("door_no LIKE ?", "%"+q.DoorNo+"%")
		db = db.Where("(resource_id IN (?) OR draft_resource LIKE ?)", resources, "%\"door_no\":\"%"+q.DoorNo+"%\"%")
	}
	return db
}
