package human

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
)

// 实名记录的后台查询（规格 8.2 的 /identity/admin/list）。

// IdentityAdminQuery 后台实名查询条件。全部可选。
type IdentityAdminQuery struct {
	UserID       uint
	IdentityType string
	Result       string
	// Keyword 按脱敏姓名模糊匹配。
	//
	// 只能匹配脱敏值（"张*"），匹配不了全名——姓名是加密存的，
	// 密文没法做 LIKE。这是加密存储的必然代价，不是缺陷：
	// 要支持全名搜索就得把姓名明文存一份，那等于没加密。
	Keyword string

	// Start / End 创建时间区间，半开 [Start, End)。
	Start *time.Time
	End   *time.Time

	Page     int
	PageSize int
}

// AdminList 后台翻实名记录。
//
// 返回的是模型本身，而模型上的 RealNameCipher 带 json:"-"，
// 所以密文不会进响应体。脱敏姓名和脱敏证件号会返回——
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
	return list, total, err
}
