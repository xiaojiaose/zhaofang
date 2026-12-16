package human

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
)

// 实名记录的后台查询（规格 8.2 的 /identity/admin/list）。

// IdentityAdminQuery 后台实名查询条件。全部可选。
type IdentityAdminQuery struct {
	UserID       uint
	IdentityType string
	Result       string
	// Keyword 按脱敏姓名模糊匹配。
	//
	// 只能匹配脱敏值（"张*"），列表按脱敏姓名查询。
	// 真实姓名按明文保存，但不直接返回给前端。
	Keyword string

	// Start / End 创建时间区间，半开 [Start, End)。
	Start *time.Time
	End   *time.Time

	Page     int
	PageSize int
}

// AdminList 后台翻实名记录。
//
// 返回的是模型本身，而模型上的 RealName 带 json:"-"，
// 所以真实姓名不会进响应体。脱敏姓名和脱敏证件号会返回——
// 运营要靠它们核对身份，而脱敏值本身不构成泄露。
func (service *IdentityService) AdminList(q IdentityAdminQuery) ([]human.IdentityVerification, int64, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 100 {
		q.PageSize = 20
	}

	db := global.GVA_DB.Model(&human.IdentityVerification{})
	if q.UserID != 0 {
		db = db.Where("user_id = ?", q.UserID)
	}
	if q.IdentityType != "" {
		db = db.Where("identity_type = ?", q.IdentityType)
	}
	if q.Result != "" {
		db = db.Where("result = ?", q.Result)
	}
	if q.Keyword != "" {
		// 前缀匹配而不是两端通配：脱敏姓名是"张*"这种形式，
		// 有意义的搜索只可能是按姓氏开头。两端通配走不了索引，
		// 而且会匹配到脱敏星号后面的内容，结果没有意义。
		db = db.Where("real_name_masked LIKE ?", q.Keyword+"%")
	}
	if q.Start != nil {
		db = db.Where("created_at >= ?", *q.Start)
	}
	if q.End != nil {
		db = db.Where("created_at < ?", *q.End)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []human.IdentityVerification
	err := db.Order("id desc").
		Offset((q.Page - 1) * q.PageSize).
		Limit(q.PageSize).
		Find(&list).Error
	if err != nil || len(list) == 0 {
		return list, total, err
	}
	agentIDs := make([]uint, 0)
	landlordIDs := make([]uint, 0)
	for _, item := range list {
		if item.IdentityType == human.IdentityTypeLandlord {
			landlordIDs = append(landlordIDs, item.UserID)
		} else if item.IdentityType == human.IdentityTypeAgent {
			agentIDs = append(agentIDs, item.UserID)
		}
	}
	agentPhones := map[uint]string{}
	if len(agentIDs) > 0 {
		var users []system.SysUser
		if err := global.GVA_DB.Where("id IN ?", agentIDs).Find(&users).Error; err != nil {
			return nil, 0, err
		}
		for _, user := range users {
			agentPhones[user.ID] = user.Phone
		}
	}
	landlordPhones := map[uint]string{}
	if len(landlordIDs) > 0 {
		var profiles []human.LandlordProfile
		if err := global.GVA_DB.Where("wx_user_id IN ?", landlordIDs).Find(&profiles).Error; err != nil {
			return nil, 0, err
		}
		for _, profile := range profiles {
			landlordPhones[profile.WxUserID] = profile.AuthorizedPhone
		}
		var users []human.WxUser
		if err := global.GVA_DB.Where("id IN ?", landlordIDs).Find(&users).Error; err != nil {
			return nil, 0, err
		}
		for _, user := range users {
			if landlordPhones[user.ID] == "" {
				landlordPhones[user.ID] = user.Mobile
			}
		}
	}
	for index := range list {
		if list[index].IdentityType == human.IdentityTypeLandlord {
			list[index].Phone = landlordPhones[list[index].UserID]
		} else {
			list[index].Phone = agentPhones[list[index].UserID]
		}
	}
	return list, total, nil
}
