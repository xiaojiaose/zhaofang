package membership

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const CompanyInvitationSource = "admin_invite"
const CompanyApplicationSource = "agent_apply"

var companyApplicationPhonePattern = regexp.MustCompile(`^1[0-9]{10}$`)

// ApplyToCompany creates a request for an existing, enabled company.
func (service *CompanyService) ApplyToCompany(companyID, userID uint, name, phone, remark string) (*model.CompanyJoinRequest, error) {
	if companyID == 0 || userID == 0 {
		return nil, errors.New("请选择公司并登录")
	}
	name, phone, remark = strings.TrimSpace(name), strings.TrimSpace(phone), strings.TrimSpace(remark)
	if name == "" || len([]rune(name)) > 32 {
		return nil, errors.New("请填写真实姓名，最多32字")
	}
	if !companyApplicationPhonePattern.MatchString(phone) {
		return nil, errors.New("请输入11位手机号")
	}
	if len([]rune(remark)) > 255 {
		return nil, errors.New("备注不能超过255字")
	}
	var application model.CompanyJoinRequest
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var company model.Company
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&company, companyID).Error; err != nil {
			return err
		}
		if !company.IsSelectable() {
			return ErrCompanyDisabled
		}
		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.CompanyMember{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrAlreadyJoined
		}
		if err := tx.Model(&model.CompanyJoinRequest{}).Where("company_id = ? AND user_id = ? AND status = ? AND source IN ?", companyID, userID, model.JoinPending, []string{CompanyInvitationSource, CompanyApplicationSource}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("该公司已有待审核申请或邀请")
		}
		application = model.CompanyJoinRequest{CompanyID: company.ID, UserID: user.ID, CompanyName: company.Name, ApplicantName: name, ApplicantPhone: phone, Source: CompanyApplicationSource, Status: model.JoinPending, Remark: remark}
		return tx.Create(&application).Error
	})
	if err != nil {
		return nil, err
	}
	return &application, nil
}

type CompanyInvitationView struct {
	model.CompanyJoinRequest
	NickName   string `json:"nickName"`
	Phone      string `json:"phone"`
	IsVerified bool   `json:"isVerified"`
}

// PendingCompanyApplication returns the latest pending application or
// operations invitation for a user. It is used by the agent's "my company"
// page so a pending request is distinguishable from a user who never applied.
func (service *CompanyService) PendingCompanyApplication(userID uint) (*CompanyInvitationView, *model.Company, error) {
	if userID == 0 {
		return nil, nil, errors.New("请先登录")
	}
	var row model.CompanyJoinRequest
	err := global.GVA_DB.Where("user_id = ? AND status = ? AND source IN ?", userID, model.JoinPending, []string{CompanyInvitationSource, CompanyApplicationSource}).Order("id desc").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var company model.Company
	if err := global.GVA_DB.First(&company, row.CompanyID).Error; err != nil {
		return nil, nil, err
	}
	var user system.SysUser
	if err := global.GVA_DB.First(&user, userID).Error; err != nil {
		return nil, nil, err
	}
	name := user.NickName
	if name == "" {
		name = user.WxNickName
	}
	if name == "" {
		name = user.Username
	}
	verifiedMap, err := agentVerifiedMap(global.GVA_DB, []uint{userID})
	if err != nil {
		return nil, nil, err
	}
	return &CompanyInvitationView{CompanyJoinRequest: row, NickName: name, Phone: user.Phone, IsVerified: verifiedMap[userID]}, &company, nil
}

// CreateCompanyInvitation records an operations-initiated request. The user
// is not a member until the target company's administrator approves it.
func (service *CompanyService) CreateCompanyInvitation(companyID, userID, operatorID uint) (*model.CompanyJoinRequest, error) {
	if companyID == 0 || userID == 0 || operatorID == 0 {
		return nil, errors.New("参数不完整")
	}
	var invitation model.CompanyJoinRequest
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var company model.Company
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&company, companyID).Error; err != nil {
			return err
		}
		if !company.IsSelectable() {
			return ErrCompanyDisabled
		}
		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.CompanyMember{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrAlreadyJoined
		}
		if err := tx.Model(&model.CompanyJoinRequest{}).Where("company_id = ? AND user_id = ? AND source IN ? AND status = ?", companyID, userID, []string{CompanyInvitationSource, CompanyApplicationSource}, model.JoinPending).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("该用户已有待审批邀请")
		}
		invitation = model.CompanyJoinRequest{CompanyID: companyID, UserID: userID, CompanyName: company.Name, Source: CompanyInvitationSource, InviterID: operatorID, Status: model.JoinPending}
		return tx.Create(&invitation).Error
	})
	if err != nil {
		return nil, err
	}
	return &invitation, nil
}

func (service *CompanyService) CompanyInvitations(companyID uint, status string, page, pageSize int) ([]CompanyInvitationView, int64, error) {
	if companyID == 0 {
		return nil, 0, errors.New("请指定公司")
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}
	q := global.GVA_DB.Model(&model.CompanyJoinRequest{}).Where("company_id = ? AND source IN ?", companyID, []string{CompanyInvitationSource, CompanyApplicationSource})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.CompanyJoinRequest
	if err := q.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UserID)
	}
	users := []system.SysUser{}
	if len(ids) > 0 {
		if err := global.GVA_DB.Where("id IN ?", ids).Find(&users).Error; err != nil {
			return nil, 0, err
		}
	}
	userMap := make(map[uint]system.SysUser, len(users))
	for _, user := range users {
		userMap[user.ID] = user
	}
	verifiedMap, err := agentVerifiedMap(global.GVA_DB, ids)
	if err != nil {
		return nil, 0, err
	}
	result := make([]CompanyInvitationView, 0, len(rows))
	for _, row := range rows {
		user := userMap[row.UserID]
		name := user.NickName
		if name == "" {
			name = user.WxNickName
		}
		if name == "" {
			name = user.Username
		}
		result = append(result, CompanyInvitationView{CompanyJoinRequest: row, NickName: name, Phone: user.Phone, IsVerified: verifiedMap[row.UserID]})
	}
	return result, total, nil
}

func (service *CompanyService) ReviewCompanyInvitation(requestID, reviewerID uint, approve bool, reason string) error {
	if requestID == 0 || reviewerID == 0 {
		return errors.New("参数不完整")
	}
	// Read identifiers before locking; recheck them under lock in the transaction.
	var initial model.CompanyJoinRequest
	if err := global.GVA_DB.Where("id = ? AND source IN ?", requestID, []string{CompanyInvitationSource, CompanyApplicationSource}).First(&initial).Error; err != nil {
		return errors.New("邀请不存在")
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var company model.Company
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&company, initial.CompanyID).Error; err != nil {
			return err
		}
		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, initial.UserID).Error; err != nil {
			return err
		}
		var invitation model.CompanyJoinRequest
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ? AND user_id = ? AND source IN ?", requestID, company.ID, user.ID, []string{CompanyInvitationSource, CompanyApplicationSource}).First(&invitation).Error; err != nil {
			return err
		}
		if err := service.assertReviewerIsAdmin(tx, reviewerID, company.ID); err != nil {
			return err
		}
		if invitation.Status != model.JoinPending {
			return errors.New("该邀请已处理")
		}
		now := time.Now()
		updates := map[string]interface{}{"reviewer_id": reviewerID, "reviewed_at": now}
		if approve {
			if !company.IsSelectable() {
				return ErrCompanyDisabled
			}
			var count int64
			if err := tx.Model(&model.CompanyMember{}).Where("user_id = ?", user.ID).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return ErrAlreadyJoined
			}
			if err := tx.Create(&model.CompanyMember{CompanyID: company.ID, UserID: user.ID, Role: model.CompanyRoleMember, JoinedAt: &now}).Error; err != nil {
				return err
			}
			updates["status"] = model.JoinApproved
		} else {
			updates["status"] = model.JoinRejected
			updates["reject_reason"] = reason
		}
		return tx.Model(&model.CompanyJoinRequest{}).Where("id = ? AND status = ?", invitation.ID, model.JoinPending).Updates(updates).Error
	})
}
