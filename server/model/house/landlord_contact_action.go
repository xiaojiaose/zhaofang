package house

import "time"

// LandlordContactAction records an admin's offline contact action for a
// landlord-direct resource. The real WeChat ID is deliberately not stored.
type LandlordContactAction struct {
	ID         uint      `gorm:"primarykey" json:"ID"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	ResourceID uint      `json:"resourceId" gorm:"uniqueIndex:idx_landlord_contact_action,priority:1;comment:房源ID"`
	Action     string    `json:"action" gorm:"size:32;uniqueIndex:idx_landlord_contact_action,priority:2;comment:动作类型"`
	Added      bool      `json:"added" gorm:"comment:是否已添加微信"`
	OperatorID uint      `json:"operatorId" gorm:"comment:最后操作人ID"`
}

const LandlordContactActionAddWechat = "add_wechat"

func (LandlordContactAction) TableName() string {
	return "house_landlord_contact_actions"
}
