package house

import (
	"encoding/json"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
)

type InviteAdminItem struct {
	house.LandlordInvite
	Xiaoqu          string `json:"xiaoqu"`
	DoorNo          string `json:"doorNo"`
	RentType        string `json:"rentType"`
	LandlordName    string `json:"landlordName"`
	AuthorizedPhone string `json:"authorizedPhone"`
	InviterName     string `json:"inviterName"`
	InviterPhone    string `json:"inviterPhone"`
}

func (service *LandlordInviteService) BuildAdminItems(invites []house.LandlordInvite) ([]InviteAdminItem, error) {
	if len(invites) == 0 {
		return []InviteAdminItem{}, nil
	}
	resourceIDs, landlordIDs, inviterIDs := make([]uint, 0), make([]uint, 0), make([]uint, 0)
	for _, invite := range invites {
		if invite.ResourceID != 0 {
			resourceIDs = append(resourceIDs, invite.ResourceID)
		}
		if invite.LandlordUserID != 0 {
			landlordIDs = append(landlordIDs, invite.LandlordUserID)
		}
		if invite.InviterUserID != 0 {
			inviterIDs = append(inviterIDs, invite.InviterUserID)
		}
	}
	resources := map[uint]house.Resource{}
	if len(resourceIDs) > 0 {
		var rows []house.Resource
		if err := global.GVA_DB.Where("id IN ?", resourceIDs).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			resources[row.ID] = row
		}
	}
	landlords := map[uint]human.WxUser{}
	if len(landlordIDs) > 0 {
		var rows []human.WxUser
		if err := global.GVA_DB.Where("id IN ?", landlordIDs).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			landlords[row.ID] = row
		}
	}
	identities := map[uint]human.IdentityVerification{}
	if len(landlordIDs) > 0 {
		var rows []human.IdentityVerification
		if err := global.GVA_DB.Where("identity_type = ? AND result = ? AND user_id IN ?", human.IdentityTypeLandlord, human.IdentityVerified, landlordIDs).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			identities[row.UserID] = row
		}
	}
	inviters := map[uint]system.SysUser{}
	if len(inviterIDs) > 0 {
		var rows []system.SysUser
		if err := global.GVA_DB.Where("id IN ?", inviterIDs).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			inviters[row.ID] = row
		}
	}
	items := make([]InviteAdminItem, 0, len(invites))
	for _, invite := range invites {
		resource := resources[invite.ResourceID]
		if resource.ID == 0 && invite.DraftResource != "" {
			_ = json.Unmarshal([]byte(invite.DraftResource), &resource)
		}
		landlordName := ""
		if landlord, ok := landlords[invite.LandlordUserID]; ok {
			landlordName = landlord.Nickname
		}
		if identity, ok := identities[invite.LandlordUserID]; ok && identity.RealName != "" {
			landlordName = identity.RealName
		}
		inviterName, inviterPhone := "", ""
		if inviter, ok := inviters[invite.InviterUserID]; ok {
			inviterName, inviterPhone = preferredUserName(inviter), inviter.Phone
		}
		items = append(items, InviteAdminItem{LandlordInvite: invite, Xiaoqu: resource.Xiaoqu, DoorNo: resource.DoorNo, RentType: resource.RentType, LandlordName: landlordName, AuthorizedPhone: invite.AuthorizedPhone, InviterName: inviterName, InviterPhone: inviterPhone})
	}
	return items, nil
}
