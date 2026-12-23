package house

import (
	"errors"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
)

// LandlordDirectItem contains only fields needed by the agent landlord-direct
// channel. Contact data, exact address, landlord IDs, and update timestamps are
// deliberately omitted.
type LandlordDirectItem struct {
	ID          uint                 `json:"id"`
	Xiaoqu      string               `json:"xiaoqu"`
	HouseType   string               `json:"houseType"`
	RentType    string               `json:"rentType"`
	Price       int                  `json:"price"`
	Feature     string               `json:"feature"`
	Attachments common.AttachmentMap `json:"attachments"`
	HasPic      bool                 `json:"hasPic"`
}

// ListLandlordDirect returns approved, on-shelf listings whose source is
// landlord_direct. It intentionally does not rely on rent_type text matching.
func (service *ResourceService) ListLandlordDirect(page, pageSize int, xiaoquIDs []int, xiaoquName, districts, houseType string) ([]LandlordDirectItem, int64, error) {
	if page < 0 || pageSize < 0 {
		return nil, 0, errors.New("分页参数不合法")
	}
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}
	query := global.GVA_DB.Model(&house.Resource{}).
		Where("source_type = ? AND status = ? AND approval_status = ?", house.ResourceSourceLandlordDirect, house.ResourceStatusOnShelf, house.ResourceApprovalPassed)
	if len(xiaoquIDs) > 0 {
		query = query.Where("xiaoqu_id IN ?", xiaoquIDs)
	}
	if value := strings.TrimSpace(xiaoquName); value != "" {
		query = query.Where("xiaoqu LIKE ?", "%"+value+"%")
	}
	if value := strings.TrimSpace(districts); value != "" {
		query = query.Where("districts LIKE ?", "%"+value+"%")
	}
	if value := strings.TrimSpace(houseType); value != "" {
		query = query.Where("house_type LIKE ?", "%"+value+"%")
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []house.Resource
	if err := query.Order("published_at DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	items := make([]LandlordDirectItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, LandlordDirectItem{
			ID: row.ID, Xiaoqu: row.Xiaoqu, HouseType: row.HouseType,
			RentType: row.RentType, Price: row.Price, Feature: row.Feature,
			Attachments: row.Attachments, HasPic: row.HasPic,
		})
	}
	return items, total, nil
}
