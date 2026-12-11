package membership

import (
	"errors"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	humanModel "github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/service/accountidentity"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 公司与成员服务（原型 11 / 12，R-27）。
//
// 核心约束：一个用户只能同时属于一家公司。原型明确要求由数据库唯一索引
// 和事务同时保证，所以这里每个写入点都在事务内先查后写，
// 并且依赖 company_members.user_id 的唯一索引兜底——
// 只靠服务层的"先查再写"挡不住并发：两个请求同时查到"不在任何公司"，
// 然后都写，用户会出现在两家公司里。

type CompanyService struct{}

// ErrAlreadyJoined 用户已在某家公司。可判定，让上层映射成
// COMPANY_ALREADY_JOINED 错误码，而不是让前端匹配中文文本。
var ErrAlreadyJoined = errors.New("该用户已加入其他公司")

// ErrCompanyDisabled 公司已停用（R-27）。
var ErrCompanyDisabled = errors.New("该公司已停用，无法加入")

// ListSelectable 可选择的公司列表（R-27：停用的不出现）。
//
// 仅返回启用中的公司，支持名称模糊搜索。
func (service *CompanyService) ListSelectable(keyword string) ([]membership.Company, error) {
	db := global.GVA_DB.Model(&membership.Company{}).
		Where("status = ?", membership.CompanyActive)
	if keyword != "" {
		db = db.Where("name LIKE ?", "%"+keyword+"%")
	}
	var list []membership.Company
	err := db.Order("id asc").Limit(50).Find(&list).Error
	return list, err
}

// RemoveMember 移除成员。
//
// 硬删除（见 model 里 CompanyMember 的说明）：软删除会和
// 「一个用户只属于一家公司」的唯一索引冲突。
// 移除操作由 OperationRecord 中间件留痕。
func (service *CompanyService) RemoveMember(companyID, userID, operatorID uint) error {
	if companyID == 0 || userID == 0 {
		return errors.New("请指定公司和用户")
	}
	if operatorID == 0 {
		return errors.New("缺少操作人")
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := service.assertReviewerIsAdmin(tx, operatorID, companyID); err != nil {
			return err
		}

		var member membership.CompanyMember
		if err := tx.Where("company_id = ? AND user_id = ?", companyID, userID).
			First(&member).Error; err != nil {
			return errors.New("该用户不是本公司成员")
		}
		// 管理员不能被移除：移掉之后公司没有管理员，
		// 避免公司失去管理员。
		if member.IsAdmin() {
			return errors.New("不能移除公司管理员，请先转移管理员身份")
		}

		return tx.Where("company_id = ? AND user_id = ?", companyID, userID).
			Delete(&membership.CompanyMember{}).Error
	})
}

// DirectAddMember adds an existing agent to the operator's company immediately.
// This is the mini-program company-admin flow; it does not create a pending
// CompanyJoinRequest. The database unique index on company_members.user_id is
// the final guard against joining two companies concurrently.
func (service *CompanyService) DirectAddMember(companyID, userID, operatorID uint) error {
	if companyID == 0 || userID == 0 || operatorID == 0 {
		return errors.New("参数不完整")
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var company membership.Company
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&company, companyID).Error; err != nil {
			return err
		}
		if !company.IsSelectable() {
			return ErrCompanyDisabled
		}
		if err := service.assertReviewerIsAdmin(tx, operatorID, companyID); err != nil {
			return err
		}

		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("经纪人账号不存在")
			}
			return err
		}
		if user.AuthorityId != 555 || user.Enable != 1 {
			return errors.New("该手机号不是经纪人账号")
		}

		var existing membership.CompanyMember
		err := tx.Where("user_id = ?", userID).First(&existing).Error
		switch {
		case err == nil && existing.CompanyID == companyID:
			return errors.New("该经纪人已经是本公司成员")
		case err == nil:
			return ErrAlreadyJoined
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}

		now := time.Now()
		if err := tx.Create(&membership.CompanyMember{
			CompanyID: companyID,
			UserID:    userID,
			Role:      membership.CompanyRoleMember,
			JoinedAt:  &now,
		}).Error; err != nil {
			return err
		}
		// If the same agent had already applied to this company, close that
		// request as approved so the admin list cannot keep showing a stale
		// pending row after direct addition.
		return tx.Model(&membership.CompanyJoinRequest{}).
			Where("company_id = ? AND user_id = ? AND status = ?", companyID, userID, membership.JoinPending).
			Updates(map[string]interface{}{
				"status": membership.JoinApproved, "reviewer_id": operatorID, "reviewed_at": now,
			}).Error
	})
}

// MemberView 成员列表项。
type MemberView struct {
	UserID     uint       `json:"userId"`
	NickName   string     `json:"nickName"`
	Phone      string     `json:"phone"`
	Role       string     `json:"role"`
	IsVerified bool       `json:"isVerified"`
	JoinedAt   *time.Time `json:"joinedAt"`
}

// ListMembers 公司成员列表（原型 11）。
func (service *CompanyService) ListMembers(companyID uint) ([]MemberView, error) {
	if companyID == 0 {
		return nil, errors.New("请指定公司")
	}

	var members []membership.CompanyMember
	if err := global.GVA_DB.Where("company_id = ?", companyID).
		Order("role asc, id asc").Find(&members).Error; err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return []MemberView{}, nil
	}

	// 一次查出所有用户，避免 N+1。
	ids := make([]uint, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserID)
	}
	var users []system.SysUser
	if err := global.GVA_DB.Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	userMap := make(map[uint]system.SysUser, len(users))
	for _, u := range users {
		userMap[u.ID] = u
	}
	verifiedMap, err := agentVerifiedMap(global.GVA_DB, ids)
	if err != nil {
		return nil, err
	}

	list := make([]MemberView, 0, len(members))
	for _, m := range members {
		item := MemberView{
			UserID:     m.UserID,
			Role:       m.Role,
			IsVerified: verifiedMap[m.UserID],
			JoinedAt:   m.JoinedAt,
		}
		if u, ok := userMap[m.UserID]; ok {
			item.NickName = u.NickName
			item.Phone = u.Phone
		}
		list = append(list, item)
	}
	return list, nil
}

// agentVerifiedMap returns the current verified state for a batch of agents.
// The identity table is the source of truth; this keeps member and application
// lists to one additional query instead of an N+1 query per row.
func agentVerifiedMap(db *gorm.DB, userIDs []uint) (map[uint]bool, error) {
	result := make(map[uint]bool, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	var verifiedIDs []uint
	if err := db.Model(&humanModel.IdentityVerification{}).
		Where("identity_type = ? AND result = ? AND user_id IN ?", humanModel.IdentityTypeAgent, humanModel.IdentityVerified, userIDs).
		Pluck("user_id", &verifiedIDs).Error; err != nil {
		return nil, err
	}
	for _, id := range verifiedIDs {
		result[id] = true
	}
	return result, nil
}

// MyCompany 用户当前所属公司。
//
// 没有公司时返回 nil 而不是报错，便于区分未加入和查询失败。
func (service *CompanyService) MyCompany(userID uint) (*membership.Company, *membership.CompanyMember, error) {
	if userID == 0 {
		return nil, nil, errors.New("请先登录")
	}

	var member membership.CompanyMember
	err := global.GVA_DB.Where("user_id = ?", userID).First(&member).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	var company membership.Company
	if err := global.GVA_DB.Where("id = ?", member.CompanyID).First(&company).Error; err != nil {
		return nil, &member, err
	}
	return &company, &member, nil
}

// SaveCompany 新增或更新公司（后台）。
//
// 建公司必须指定管理员。
func (service *CompanyService) SaveCompany(company *membership.Company) error {
	company.Name = strings.TrimSpace(company.Name)
	if company.Name == "" {
		return errors.New("公司名称不能为空")
	}
	if company.OwnerUserID == 0 {
		return errors.New("请指定公司管理员")
	}
	if company.Status == "" {
		company.Status = membership.CompanyActive
	}
	if company.Status != membership.CompanyActive && company.Status != membership.CompanyDisabled {
		return errors.New("公司状态不合法")
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if company.ID == 0 {
			if err := accountidentity.LockCompanyName(tx, company.Name); err != nil {
				return err
			}
		}
		var owner system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", company.OwnerUserID).First(&owner).Error; err != nil {
			return errors.New("指定的管理员用户不存在")
		}

		if company.ID != 0 {
			return tx.Model(&membership.Company{}).
				Where("id = ?", company.ID).
				Updates(company).Error
		}
		var duplicate int64
		if err := tx.Model(&membership.Company{}).Where("name = ?", company.Name).Count(&duplicate).Error; err != nil {
			return err
		}
		if duplicate > 0 {
			return errors.New("公司名称已存在")
		}

		if err := tx.Create(company).Error; err != nil {
			// 唯一索引冲突是最常见的失败原因，直接说清楚。
			return errors.New("公司创建失败，可能已存在同名公司")
		}

		// 管理员本人成为公司成员。
		//
		// 不建这条记录的话，管理员自己不在成员列表里，
		// 而且他还能再加入别家公司，破坏一人一公司的约束。
		var existing membership.CompanyMember
		err := tx.Where("user_id = ?", company.OwnerUserID).First(&existing).Error
		if err == nil {
			// 管理员已在别家公司。公司已经建出来了，但没有管理员成员记录。
			// 报错回滚整个事务，而不是留一个没有管理员的公司。
			return ErrAlreadyJoined
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		now := time.Now()
		member := membership.CompanyMember{
			CompanyID: company.ID,
			UserID:    company.OwnerUserID,
			Role:      membership.CompanyRoleAdmin,
			JoinedAt:  &now,
		}
		return tx.Create(&member).Error
	})
}

// SetCompanyStatus 停用或启用公司（R-27）。
//
// 停用后不能被选择或新增成员，但已有成员不受影响——
// 这是 R-27 的明确要求，所以这里只改公司状态，不动 company_members。
func (service *CompanyService) SetCompanyStatus(companyID uint, status string) error {
	if companyID == 0 {
		return errors.New("请指定公司")
	}
	if status != membership.CompanyActive && status != membership.CompanyDisabled {
		return errors.New("公司状态不合法")
	}
	result := global.GVA_DB.Model(&membership.Company{}).
		Where("id = ?", companyID).
		Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		var count int64
		if err := global.GVA_DB.Model(&membership.Company{}).Where("id = ?", companyID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return errors.New("公司不存在")
		}
	}
	return nil
}

// assertReviewerIsAdmin 校验操作人是该公司的管理员。
//
// 每个写入点都调它，而不是只在 API 层判一次：
// 服务层的方法会被后台、小程序和定时任务多处调用，
// 只在一处判的话，新增调用方时很容易漏掉。
func (service *CompanyService) assertReviewerIsAdmin(tx *gorm.DB, operatorID, companyID uint) error {
	var member membership.CompanyMember
	err := tx.Where("user_id = ? AND company_id = ?", operatorID, companyID).
		First(&member).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("只有公司管理员可以执行该操作")
	}
	if err != nil {
		return err
	}
	if !member.IsAdmin() {
		return errors.New("只有公司管理员可以执行该操作")
	}
	return nil
}
