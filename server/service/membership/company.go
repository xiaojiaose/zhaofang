package membership

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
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
// 给原型 12 的"选择公司"下拉用。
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

// Apply 申请加入公司（原型 12）。
//
// companyID 为 0 时按 companyName 处理：原型允许"填写公司名称或选择公司"，
// 填的名称可能还不存在（新公司），这时留给运营在后台处理。
func (service *CompanyService) Apply(userID, companyID uint, companyName, remark string) (*membership.CompanyJoinRequest, error) {
	if userID == 0 {
		return nil, errors.New("请先登录")
	}
	if companyID == 0 && companyName == "" {
		return nil, errors.New("请选择或填写公司")
	}

	var result *membership.CompanyJoinRequest
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 已在公司里的不能再申请。
		var member membership.CompanyMember
		err := tx.Where("user_id = ?", userID).First(&member).Error
		if err == nil {
			return ErrAlreadyJoined
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 同时只能有一条待审核申请。
		// 不限制的话用户连点几次会产生多条，管理员审批第一条之后
		// 剩下的还挂在列表里，审批第二条时会重复建成员记录。
		var pending int64
		if err := tx.Model(&membership.CompanyJoinRequest{}).
			Where("user_id = ? AND status = ?", userID, membership.JoinPending).
			Count(&pending).Error; err != nil {
			return err
		}
		if pending > 0 {
			return errors.New("已有待审核的加入申请，请等待审批")
		}

		name := companyName
		if companyID != 0 {
			var company membership.Company
			if err := tx.Where("id = ?", companyID).First(&company).Error; err != nil {
				return errors.New("公司不存在")
			}
			// R-27：停用公司不接受新申请。
			if !company.IsSelectable() {
				return ErrCompanyDisabled
			}
			name = company.Name
		}

		req := membership.CompanyJoinRequest{
			CompanyID:   companyID,
			UserID:      userID,
			CompanyName: name,
			Status:      membership.JoinPending,
			Remark:      remark,
		}
		if err := tx.Create(&req).Error; err != nil {
			return err
		}
		result = &req
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Approve 审批通过加入申请（原型 11）。
//
// 通过后成为普通成员。整个过程在一个事务里：
// 建成员记录和改申请状态必须同时成功，否则会出现
// "申请显示已通过但人没进公司"或者反过来。
func (service *CompanyService) Approve(requestID, reviewerID uint) error {
	if requestID == 0 {
		return errors.New("请指定申请")
	}
	if reviewerID == 0 {
		return errors.New("缺少审批人")
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var req membership.CompanyJoinRequest
		if err := tx.Where("id = ?", requestID).First(&req).Error; err != nil {
			return err
		}
		// 已处理过的不能再审批——重复审批会建两条成员记录。
		if membership.IsJoinRequestFinal(req.Status) {
			return errors.New("该申请已处理")
		}
		if req.CompanyID == 0 {
			// 申请时只填了公司名、公司还不存在。
			// 不在这里自动建公司：建公司要定管理员，而申请人显然不该
			// 自动成为自己申请加入的那家公司的管理员。
			return errors.New("该申请未关联具体公司，请先在后台创建公司并指定管理员")
		}

		if err := service.assertReviewerIsAdmin(tx, reviewerID, req.CompanyID); err != nil {
			return err
		}

		var company membership.Company
		if err := tx.Where("id = ?", req.CompanyID).First(&company).Error; err != nil {
			return errors.New("公司不存在")
		}
		if !company.IsSelectable() {
			return ErrCompanyDisabled
		}

		// 再查一次归属：从申请到审批之间用户可能已经加入别家。
		var existing membership.CompanyMember
		err := tx.Where("user_id = ?", req.UserID).First(&existing).Error
		if err == nil {
			return ErrAlreadyJoined
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		now := time.Now()
		member := membership.CompanyMember{
			CompanyID: req.CompanyID,
			UserID:    req.UserID,
			Role:      membership.CompanyRoleMember,
			JoinedAt:  &now,
		}
		// 唯一索引是最后一道防线：并发下两个审批请求都走到这里，
		// 其中一个会在这里拿到唯一键冲突而不是双写成功。
		if err := tx.Create(&member).Error; err != nil {
			return ErrAlreadyJoined
		}

		// 条件更新：status 带进 WHERE，并发审批里只有一个生效。
		res := tx.Model(&membership.CompanyJoinRequest{}).
			Where("id = ? AND status = ?", requestID, membership.JoinPending).
			Updates(map[string]interface{}{
				"status":      membership.JoinApproved,
				"reviewer_id": reviewerID,
				"reviewed_at": now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("该申请已被处理，请刷新后重试")
		}
		return nil
	})
}

// Reject 拒绝加入申请。拒绝后用户可以再次申请（原型 12）。
func (service *CompanyService) Reject(requestID, reviewerID uint, reason string) error {
	if requestID == 0 {
		return errors.New("请指定申请")
	}
	if reviewerID == 0 {
		return errors.New("缺少审批人")
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var req membership.CompanyJoinRequest
		if err := tx.Where("id = ?", requestID).First(&req).Error; err != nil {
			return err
		}
		if membership.IsJoinRequestFinal(req.Status) {
			return errors.New("该申请已处理")
		}
		if req.CompanyID != 0 {
			if err := service.assertReviewerIsAdmin(tx, reviewerID, req.CompanyID); err != nil {
				return err
			}
		}

		res := tx.Model(&membership.CompanyJoinRequest{}).
			Where("id = ? AND status = ?", requestID, membership.JoinPending).
			Updates(map[string]interface{}{
				"status":        membership.JoinRejected,
				"reviewer_id":   reviewerID,
				"reviewed_at":   time.Now(),
				"reject_reason": reason,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("该申请已被处理，请刷新后重试")
		}
		return nil
	})
}

// AddMember 管理员直接添加经纪人（原型 11）。
//
// 和审批通过的区别只是没有申请记录。约束完全一样：
// 用户必须存在、必须不在其他公司、公司必须可用。
func (service *CompanyService) AddMember(companyID, userID, operatorID uint) error {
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

		var company membership.Company
		if err := tx.Where("id = ?", companyID).First(&company).Error; err != nil {
			return errors.New("公司不存在")
		}
		if !company.IsSelectable() {
			return ErrCompanyDisabled
		}

		// 用户必须存在。不校验的话，管理员填错一位 ID
		// 会把一个不存在的用户加进公司，而且不报错。
		var user system.SysUser
		if err := tx.Where("id = ?", userID).First(&user).Error; err != nil {
			return errors.New("用户不存在")
		}

		var existing membership.CompanyMember
		err := tx.Where("user_id = ?", userID).First(&existing).Error
		if err == nil {
			return ErrAlreadyJoined
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		now := time.Now()
		member := membership.CompanyMember{
			CompanyID: companyID,
			UserID:    userID,
			Role:      membership.CompanyRoleMember,
			JoinedAt:  &now,
		}
		if err := tx.Create(&member).Error; err != nil {
			return ErrAlreadyJoined
		}
		return nil
	})
}

// RemoveMember 移除成员。
//
// 硬删除（见 model 里 CompanyMember 的说明）：软删除会和
// 「一个用户只属于一家公司」的唯一索引冲突。
// 审计由 OperationRecord 中间件留，申请轨迹在 company_join_requests 里。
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
		// 剩下的成员谁也审批不了，只能靠运营从后台改。
		if member.IsAdmin() {
			return errors.New("不能移除公司管理员，请先转移管理员身份")
		}

		return tx.Where("company_id = ? AND user_id = ?", companyID, userID).
			Delete(&membership.CompanyMember{}).Error
	})
}

// MemberView 成员列表项。
type MemberView struct {
	UserID   uint       `json:"userId"`
	NickName string     `json:"nickName"`
	Phone    string     `json:"phone"`
	Role     string     `json:"role"`
	JoinedAt *time.Time `json:"joinedAt"`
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

	list := make([]MemberView, 0, len(members))
	for _, m := range members {
		item := MemberView{
			UserID:   m.UserID,
			Role:     m.Role,
			JoinedAt: m.JoinedAt,
		}
		if u, ok := userMap[m.UserID]; ok {
			item.NickName = u.NickName
			item.Phone = u.Phone
		}
		list = append(list, item)
	}
	return list, nil
}

// ListJoinRequests 加入申请列表（原型 11 的审批列表）。
func (service *CompanyService) ListJoinRequests(companyID uint, status string, info request.PageInfo) ([]membership.CompanyJoinRequest, int64, error) {
	page := info.Page
	if page <= 0 {
		page = 1
	}
	pageSize := info.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}

	db := global.GVA_DB.Model(&membership.CompanyJoinRequest{})
	if companyID != 0 {
		db = db.Where("company_id = ?", companyID)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []membership.CompanyJoinRequest
	err := db.Order("id desc").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error
	return list, total, err
}

// MyCompany 用户当前所属公司。
//
// 没有公司时返回 nil 而不是报错：前端要据此展示"申请加入公司"入口，
// 报错会让它没法区分"没公司"和"查询失败"。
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
// 建公司必须指定管理员：没有管理员的公司谁也审批不了加入申请。
func (service *CompanyService) SaveCompany(company *membership.Company) error {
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
		var owner system.SysUser
		if err := tx.Where("id = ?", company.OwnerUserID).First(&owner).Error; err != nil {
			return errors.New("指定的管理员用户不存在")
		}

		if company.ID != 0 {
			return tx.Model(&membership.Company{}).
				Where("id = ?", company.ID).
				Updates(company).Error
		}

		if err := tx.Create(company).Error; err != nil {
			// 唯一索引冲突是最常见的失败原因，直接说清楚。
			return errors.New("公司创建失败，可能已存在同名公司")
		}

		// 管理员本人成为公司成员。
		//
		// 不建这条记录的话，管理员自己不在成员列表里，
		// 而且他还能再申请加入别家公司——"一人一公司"的约束就破了。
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
// 停用后不能被选择、不接受新申请，但已有成员不受影响——
// 这是 R-27 的明确要求，所以这里只改公司状态，不动 company_members。
func (service *CompanyService) SetCompanyStatus(companyID uint, status string) error {
	if companyID == 0 {
		return errors.New("请指定公司")
	}
	if status != membership.CompanyActive && status != membership.CompanyDisabled {
		return errors.New("公司状态不合法")
	}
	return global.GVA_DB.Model(&membership.Company{}).
		Where("id = ?", companyID).
		Update("status", status).Error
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
