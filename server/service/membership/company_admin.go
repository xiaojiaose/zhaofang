package membership

import (
	"errors"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

// 公司的后台查询（规格 8.2 的 /company/admin/list）。

// CompanyAdminQuery 后台公司查询条件。全部可选。
type CompanyAdminQuery struct {
	// Keyword 按公司名模糊匹配。
	Keyword string
	// Status 为空时返回全部状态。
	//
	// 这一点和 ListSelectable 不同：那个方法只返回 active 的公司
	//（R-27：停用公司不可被选择）。后台必须能看到停用的——
	// 不然运营停用一家公司之后就再也找不到它，没法重新启用。
	Status string

	Page     int
	PageSize int
}

// CompanyAdminView 公司及其成员数。
//
// 带成员数是因为后台列表第一个要回答的问题就是"这家公司有多少人"。
// 不带的话运营得逐个点进详情页去数。
type CompanyAdminView struct {
	membership.Company
	MemberCount int64  `json:"memberCount"`
	OwnerName   string `json:"ownerName"`
	OwnerPhone  string `json:"ownerPhone"`
}

// AdminList 后台翻公司列表。
func (service *CompanyService) AdminList(q CompanyAdminQuery) ([]CompanyAdminView, int64, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 100 {
		q.PageSize = 20
	}

	db := global.GVA_DB.Model(&membership.Company{})
	if q.Keyword != "" {
		db = db.Where("name LIKE ?", "%"+q.Keyword+"%")
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var companies []membership.Company
	err := db.Order("id desc").
		Offset((q.Page - 1) * q.PageSize).
		Limit(q.PageSize).
		Find(&companies).Error
	if err != nil {
		return nil, 0, err
	}
	if len(companies) == 0 {
		return nil, total, nil
	}

	// 成员数一次查完，不在循环里逐个查。
	// 逐个查是 N+1：一页 20 家公司就是 21 次查询。
	ids := make([]uint, 0, len(companies))
	for _, c := range companies {
		ids = append(ids, c.ID)
	}

	type countRow struct {
		CompanyID uint
		Total     int64
	}
	var rows []countRow
	err = global.GVA_DB.Model(&membership.CompanyMember{}).
		Select("company_id, COUNT(*) AS total").
		Where("company_id IN ?", ids).
		Group("company_id").
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	counts := make(map[uint]int64, len(rows))
	for _, r := range rows {
		counts[r.CompanyID] = r.Total
	}
	ownerIDs := make([]uint, 0, len(companies))
	for _, company := range companies {
		ownerIDs = append(ownerIDs, company.OwnerUserID)
	}
	var owners []system.SysUser
	if err := global.GVA_DB.Where("id IN ?", ownerIDs).Find(&owners).Error; err != nil {
		return nil, 0, err
	}
	ownerMap := make(map[uint]system.SysUser, len(owners))
	for _, owner := range owners {
		ownerMap[owner.ID] = owner
	}

	result := make([]CompanyAdminView, 0, len(companies))
	for _, c := range companies {
		owner := ownerMap[c.OwnerUserID]
		ownerName := owner.NickName
		if ownerName == "" {
			ownerName = owner.WxNickName
		}
		if ownerName == "" {
			ownerName = owner.Username
		}
		result = append(result, CompanyAdminView{
			Company:     c,
			MemberCount: counts[c.ID],
			OwnerName:   ownerName,
			OwnerPhone:  owner.Phone,
		})
	}
	return result, total, nil
}

// ResolveCompanyUser looks up an existing account by ID or phone.
func (service *CompanyService) ResolveCompanyUser(userID uint, phone string) (uint, error) {
	phone = strings.TrimSpace(phone)
	if (userID == 0) == (phone == "") {
		return 0, errors.New("请指定用户ID或手机号")
	}
	var users []system.SysUser
	q := global.GVA_DB
	if userID != 0 {
		q = q.Where("id = ?", userID)
	} else {
		q = q.Where("phone = ?", phone)
	}
	if err := q.Limit(2).Find(&users).Error; err != nil {
		return 0, err
	}
	if len(users) == 0 {
		return 0, errors.New("用户不存在")
	}
	if len(users) > 1 {
		return 0, errors.New("手机号对应多个用户，请使用用户ID")
	}
	return users[0].ID, nil
}

// AdminMembers fetches members for an explicitly selected company.
func (service *CompanyService) AdminMembers(companyID uint) ([]MemberView, error) {
	var company membership.Company
	if err := global.GVA_DB.First(&company, companyID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("公司不存在")
		}
		return nil, err
	}
	return service.ListMembers(companyID)
}

func (service *CompanyService) AdminRemoveMember(companyID, userID uint) error {
	if companyID == 0 || userID == 0 {
		return errors.New("请指定公司和用户")
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var company membership.Company
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&company, companyID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("公司不存在")
			}
			return err
		}
		var member membership.CompanyMember
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("company_id = ? AND user_id = ?", companyID, userID).First(&member).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("该用户不是本公司成员")
			}
			return err
		}
		if member.IsAdmin() || company.OwnerUserID == userID {
			return errors.New("不能移除公司管理员")
		}
		return tx.Delete(&member).Error
	})
}
