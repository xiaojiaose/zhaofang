package house

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	humanModel "github.com/flipped-aurora/gin-vue-admin/server/model/human"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	systemModel "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"gorm.io/gorm"
)

// LandlordDirectReviewMeta contains the admin-only landlord and submitter data
// associated with a landlord-direct resource.
type LandlordDirectReviewMeta struct {
	LandlordName            string
	LandlordVerified        bool
	LandlordAuthorizedPhone string
	LandlordPublicPhone     string
	SubmitterUserID         uint
	SubmitterName           string
	SubmitterPhone          string
	SubmitterCompany        string
	SubmitterSource         string
	PromiseSnapshot         string
	WechatAdded             bool
}

// LoadLandlordDirectReviewMeta loads all review-side relations in batches.
func (service *ResourceService) LoadLandlordDirectReviewMeta(resourceIDs []uint) (map[uint]LandlordDirectReviewMeta, error) {
	result := make(map[uint]LandlordDirectReviewMeta, len(resourceIDs))
	if len(resourceIDs) == 0 {
		return result, nil
	}
	var resources []houseModel.Resource
	if err := global.GVA_DB.Where("id IN ?", resourceIDs).Find(&resources).Error; err != nil {
		return nil, err
	}
	landlordIDByResource := make(map[uint]uint, len(resources))
	for _, resource := range resources {
		landlordIDByResource[resource.ID] = resource.LandlordUserID
	}
	var invites []houseModel.LandlordInvite
	if err := global.GVA_DB.Where("resource_id IN ? AND status = ?", resourceIDs, houseModel.InviteStatusAuthorized).Find(&invites).Error; err != nil {
		return nil, err
	}
	landlordIDs := make([]uint, 0, len(invites))
	inviterIDs := make([]uint, 0, len(invites))
	inviteByResource := make(map[uint]houseModel.LandlordInvite, len(invites))
	for _, invite := range invites {
		inviteByResource[invite.ResourceID] = invite
		if invite.InviterUserID != 0 {
			inviterIDs = append(inviterIDs, invite.InviterUserID)
		}
	}
	for _, resourceID := range resourceIDs {
		if id := landlordIDByResource[resourceID]; id != 0 {
			landlordIDs = append(landlordIDs, id)
		}
	}
	landlordIDs = uniqueUint(landlordIDs)
	inviterIDs = uniqueUint(inviterIDs)

	var landlords []humanModel.WxUser
	if len(landlordIDs) > 0 {
		if err := global.GVA_DB.Where("id IN ?", landlordIDs).Find(&landlords).Error; err != nil {
			return nil, err
		}
	}
	landlordMap := make(map[uint]humanModel.WxUser, len(landlords))
	for _, user := range landlords {
		landlordMap[user.ID] = user
	}
	var profiles []humanModel.LandlordProfile
	if len(landlordIDs) > 0 {
		if err := global.GVA_DB.Where("wx_user_id IN ?", landlordIDs).Find(&profiles).Error; err != nil {
			return nil, err
		}
	}
	profileMap := make(map[uint]humanModel.LandlordProfile, len(profiles))
	for _, profile := range profiles {
		profileMap[profile.WxUserID] = profile
	}
	var identities []humanModel.IdentityVerification
	if len(landlordIDs) > 0 {
		if err := global.GVA_DB.Where("identity_type = ? AND result = ? AND user_id IN ?", humanModel.IdentityTypeLandlord, humanModel.IdentityVerified, landlordIDs).Find(&identities).Error; err != nil {
			return nil, err
		}
	}
	identityMap := make(map[uint]humanModel.IdentityVerification, len(identities))
	for _, identity := range identities {
		identityMap[identity.UserID] = identity
	}
	var contactActions []houseModel.LandlordContactAction
	if err := global.GVA_DB.Where("resource_id IN ? AND action = ? AND added = ?", resourceIDs, houseModel.LandlordContactActionAddWechat, true).Find(&contactActions).Error; err != nil {
		return nil, err
	}
	wechatAdded := make(map[uint]bool, len(contactActions))
	for _, action := range contactActions {
		wechatAdded[action.ResourceID] = true
	}

	var submitters []systemModel.SysUser
	if len(inviterIDs) > 0 {
		if err := global.GVA_DB.Where("id IN ?", inviterIDs).Find(&submitters).Error; err != nil {
			return nil, err
		}
	}
	submitterMap := make(map[uint]systemModel.SysUser, len(submitters))
	for _, user := range submitters {
		submitterMap[user.ID] = user
	}
	var members []membershipModel.CompanyMember
	if len(inviterIDs) > 0 {
		if err := global.GVA_DB.Where("user_id IN ?", inviterIDs).Find(&members).Error; err != nil {
			return nil, err
		}
	}
	companyIDs := make([]uint, 0, len(members))
	memberCompany := make(map[uint]uint, len(members))
	for _, member := range members {
		memberCompany[member.UserID] = member.CompanyID
		companyIDs = append(companyIDs, member.CompanyID)
	}
	companyIDs = uniqueUint(companyIDs)
	var companies []membershipModel.Company
	if len(companyIDs) > 0 {
		if err := global.GVA_DB.Where("id IN ?", companyIDs).Find(&companies).Error; err != nil {
			return nil, err
		}
	}
	companyMap := make(map[uint]membershipModel.Company, len(companies))
	for _, company := range companies {
		companyMap[company.ID] = company
	}

	for _, resourceID := range resourceIDs {
		meta := LandlordDirectReviewMeta{}
		meta.WechatAdded = wechatAdded[resourceID]
		invite, invited := inviteByResource[resourceID]
		if invited {
			meta.SubmitterUserID = invite.InviterUserID
			meta.SubmitterSource = "经纪人录入"
			meta.PromiseSnapshot = invite.PromiseSnapshot
			if user, ok := submitterMap[invite.InviterUserID]; ok {
				meta.SubmitterName = user.NickName
				if meta.SubmitterName == "" {
					meta.SubmitterName = user.WxNickName
				}
				if meta.SubmitterName == "" {
					meta.SubmitterName = user.Username
				}
				meta.SubmitterPhone = user.Phone
			}
			if companyID, ok := memberCompany[invite.InviterUserID]; ok {
				meta.SubmitterCompany = companyMap[companyID].Name
			}
		} else {
			meta.SubmitterSource = "房东自录"
		}
		landlordID := landlordIDByResource[resourceID]
		if landlord, ok := landlordMap[landlordID]; ok {
			meta.LandlordName = landlord.Nickname
			meta.LandlordAuthorizedPhone = landlord.Mobile
			if !invited {
				meta.SubmitterUserID = landlord.ID
				meta.SubmitterName = landlord.Nickname
				meta.SubmitterPhone = landlord.Mobile
			}
		}
		if profile, ok := profileMap[landlordID]; ok {
			if meta.LandlordAuthorizedPhone == "" {
				meta.LandlordAuthorizedPhone = profile.AuthorizedPhone
			}
			meta.LandlordPublicPhone = profile.PublicPhone
			if !invited && meta.SubmitterPhone == "" {
				meta.SubmitterPhone = profile.AuthorizedPhone
			}
		}
		if invited && meta.LandlordAuthorizedPhone == "" {
			meta.LandlordAuthorizedPhone = invite.AuthorizedPhone
		}
		if invited && meta.LandlordPublicPhone == "" {
			meta.LandlordPublicPhone = invite.PublicPhone
		}
		if identity, ok := identityMap[landlordID]; ok {
			meta.LandlordVerified = true
			if identity.RealName != "" {
				meta.LandlordName = identity.RealName
				if !invited {
					meta.SubmitterName = identity.RealName
				}
			}
		}
		result[resourceID] = meta
	}
	return result, nil
}

// SetLandlordDirectWechat records whether the backend operator has added the
// landlord on WeChat. The operation is idempotent per resource and action.
func (service *ResourceService) SetLandlordDirectWechat(resourceID, operatorID uint, added bool) error {
	if resourceID == 0 || operatorID == 0 {
		return errors.New("房源和操作人不能为空")
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var resource houseModel.Resource
		if err := tx.Where("id = ? AND source_type = ?", resourceID, houseModel.ResourceSourceLandlordDirect).First(&resource).Error; err != nil {
			return err
		}
		var action houseModel.LandlordContactAction
		err := tx.Where("resource_id = ? AND action = ?", resourceID, houseModel.LandlordContactActionAddWechat).First(&action).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			action = houseModel.LandlordContactAction{ResourceID: resourceID, Action: houseModel.LandlordContactActionAddWechat, Added: added, OperatorID: operatorID}
			if err := tx.Create(&action).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			if action.Added == added {
				return nil
			}
			if err := tx.Model(&action).Updates(map[string]interface{}{"added": added, "operator_id": operatorID}).Error; err != nil {
				return err
			}
		}
		return (&auditService.RecorderService{}).Record(tx, auditService.Event{
			EventType: auditModel.EventContactWechatMarked, ObjectType: auditModel.ObjectResource, ObjectID: resourceID,
			OperatorID: operatorID, OperatorType: auditModel.OperatorAdmin, Source: auditModel.SourceAdmin,
			BeforeState: "", AfterState: map[bool]string{true: "added", false: "not_added"}[added],
			Detail: map[string]interface{}{"added": added},
		})
	})
}

func uniqueUint(values []uint) []uint {
	seen := make(map[uint]struct{}, len(values))
	result := make([]uint, 0, len(values))
	for _, value := range values {
		if value != 0 {
			if _, ok := seen[value]; !ok {
				seen[value] = struct{}{}
				result = append(result, value)
			}
		}
	}
	return result
}
