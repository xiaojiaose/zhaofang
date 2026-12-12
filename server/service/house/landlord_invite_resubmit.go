package house

import (
	"errors"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// InviteRejectedResubmitRequest contains edits made by the agent who submitted
// the invitation. Empty fields keep the current value; attachments nil keeps images.
type InviteRejectedResubmitRequest struct {
	ResourceID  uint                 `json:"resourceId" binding:"required"`
	XiaoquID    uint                 `json:"xiaoquId"`
	DoorNo      string               `json:"doorNo"`
	HouseType   string               `json:"houseType"`
	RentType    string               `json:"rentType"`
	Price       int                  `json:"price"`
	Attachments common.AttachmentMap `json:"attachments"`
}

// ResubmitRejectedInviteResource lets only the invitation submitter correct a
// rejected landlord listing and send it back to pending review.
func (service *LandlordInviteService) ResubmitRejectedInviteResource(inviterID uint, req InviteRejectedResubmitRequest) error {
	if inviterID == 0 || req.ResourceID == 0 {
		return errors.New("请先登录并指定房源")
	}
	if req.Price < 0 {
		return errors.New("租金不合法")
	}
	attachmentCount := 0
	for _, group := range req.Attachments {
		attachmentCount += len(group)
	}
	if attachmentCount > 9 {
		return errors.New("房源图片最多 9 张")
	}

	now := time.Now()
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var invite house.LandlordInvite
		if err := tx.Where("resource_id = ? AND inviter_user_id = ? AND status = ?", req.ResourceID, inviterID, house.InviteStatusAuthorized).First(&invite).Error; err != nil {
			return errors.New("没有权限修改该邀约房源")
		}
		var resource house.Resource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&resource, req.ResourceID).Error; err != nil {
			return err
		}
		if resource.SourceType != house.ResourceSourceLandlordDirect || resource.ApprovalStatus != house.ResourceApprovalRejected {
			return errors.New("只有审核未通过的房东房源可以修改并重新提交")
		}
		updates := map[string]interface{}{"updated_last_at": now}
		if req.XiaoquID != 0 {
			var xiaoqu system.XiaoQu
			if err := tx.First(&xiaoqu, req.XiaoquID).Error; err != nil {
				return errors.New("小区不存在")
			}
			updates["xiaoqu_id"] = xiaoqu.ID
			updates["xiaoqu"] = xiaoqu.Name
			updates["city"] = xiaoqu.City
			updates["region"] = xiaoqu.Area
			updates["districts"] = xiaoqu.Districts
			updates["district_ids"] = xiaoqu.DistrictIds
		}
		if value := strings.TrimSpace(req.DoorNo); value != "" {
			updates["door_no"] = value
		}
		if value := strings.TrimSpace(req.HouseType); value != "" {
			updates["house_type"] = value
		}
		if value := strings.TrimSpace(req.RentType); value != "" {
			updates["rent_type"] = value
		}
		if req.Price > 0 {
			updates["price"] = req.Price
		}
		if req.Attachments != nil {
			updates["attachments"] = req.Attachments
			updates["has_pic"] = attachmentCount > 0
		}
		updates["approval_status"] = house.ResourceApprovalNone
		updates["approval_reject_reason_code"] = ""
		updates["approval_reject_reason_text"] = ""
		if err := tx.Model(&house.Resource{}).Where("id = ?", resource.ID).Updates(updates).Error; err != nil {
			return err
		}
		return (&auditService.RecorderService{}).Record(tx, auditService.Event{
			EventType: auditModel.EventResourceEdited, ObjectType: auditModel.ObjectResource, ObjectID: resource.ID,
			OperatorID: inviterID, OperatorType: auditModel.OperatorAgent, Source: auditModel.SourceAPI,
			BeforeState: house.ResourceApprovalRejected, AfterState: house.ResourceApprovalNone,
			ReasonText: "经纪人修改被驳回的邀约房源并重新提交审核", Detail: map[string]interface{}{"updates": updates, "inviteId": invite.ID},
		})
	})
	if err != nil {
		return err
	}
	return nil
}
