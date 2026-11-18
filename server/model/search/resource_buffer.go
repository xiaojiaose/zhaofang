package search

import (
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"strconv"
	"time"
)

type ResourceBuffer struct {
	ID              string
	HouseId         string `json:"house_id"`
	Owner           string `json:"owner"`
	City            string `json:"city" `                // 所属城市
	Districts       string `json:"districts" `           // 所属商圈s
	DistrictIds     string `json:"district_ids" `        // 所属商圈s
	XiaoquId        uint   `json:"xiaoqu_id"  `          // 所属小区id
	Xiaoqu          string `json:"xiaoqu"`               // 所属小区名字
	HouseType       string `json:"house_type,omitempty"` // 户型
	RentType        string `json:"rent_type,omitempty"`  // 出租类型
	Price           int    `json:"price"`                // 房源价格
	CommissionPrice int    `json:"commission_price"`     // 房源返佣
	Feature         string `json:"feature" `             // 房源特色
	IsTeamHouse     string `json:"is_team_house"`        // 是否团队房源
	Status          string `json:"status" `              // 房源状态
	LastUpdate      string `json:"last_update"`          // 最后更新

	// ===== 本期新增，与 house.Resource 同名字段一一对应 =====

	SourceType     string `json:"source_type"`     // 房源来源 agent/landlord_direct
	ApprovalStatus string `json:"approval_status"` // 审批状态，公开查询要按它过滤
	// 长短租价格。Price/CommissionPrice 保留兼容旧索引，新查询用这四个字段。
	LongPrice       int `json:"long_price"`
	LongCommission  int `json:"long_commission"`
	ShortPrice      int `json:"short_price"`
	ShortCommission int `json:"short_commission"`
	// 是否推广。地图和列表排序依赖它（R-04），用 "1"/"0" 与 IsTeamHouse 保持一致。
	IsPromoted    string `json:"is_promoted"`
	LastRefreshAt string `json:"last_refresh_at"` // 最近刷新时间，推广房源同小区内按它降序
}

func FromDeviceDB(entity *house.Resource) *ResourceBuffer {
	return &ResourceBuffer{
		ID:              strconv.Itoa(int(entity.ID)),
		HouseId:         strconv.Itoa(int(entity.ID)),
		Owner:           strconv.Itoa(int(entity.Owner)),
		City:            entity.City,
		Districts:       entity.Districts,
		DistrictIds:     entity.DistrictIds,
		XiaoquId:        entity.XiaoquId,
		Xiaoqu:          entity.Xiaoqu,
		HouseType:       entity.HouseType,
		RentType:        entity.RentType,
		Price:           entity.Price,
		CommissionPrice: entity.CommissionPrice,
		Feature:         entity.Feature,
		IsTeamHouse:     boolToSearchValue(entity.IsTeamHouse),
		Status:          entity.Status,
		LastUpdate:      entity.UpdatedLastAt.Format(time.RFC3339),

		SourceType:      entity.SourceType,
		ApprovalStatus:  entity.ApprovalStatus,
		LongPrice:       entity.LongPrice,
		LongCommission:  entity.LongCommission,
		ShortPrice:      entity.ShortPrice,
		ShortCommission: entity.ShortCommission,
		IsPromoted:      boolToSearchValue(entity.IsPromoted),
		LastRefreshAt:   formatSearchTime(entity.LastRefreshAt),
	}
}

// formatSearchTime 把可空时间格式化成索引里的字符串，空值返回空串。
func formatSearchTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func FromDeviceES(data map[string]interface{}) *ResourceBuffer {
	result := &ResourceBuffer{}

	for key, value := range data {
		switch key {
		case "city":
			result.City = value.(string)
		case "districts":
			result.Districts = value.(string)
		case "district_ids":
			result.DistrictIds = value.(string)
		case "xiaoqu_id":
			result.XiaoquId = uint(value.(float64))
		case "xiaoqu":
			result.Xiaoqu = value.(string)
		case "house_type":
			result.HouseType = value.(string)
		case "rent_type":
			result.RentType = value.(string)
		case "price":
			switch v := value.(type) {
			case int:
				result.Price = v
			case float64:
				result.Price = int(v)
			}
		case "commission_price":
			switch v := value.(type) {
			case int:
				result.CommissionPrice = v
			case float64:
				result.CommissionPrice = int(v)
			}
		case "feature":
			result.Feature = value.(string)
		case "is_team_house":
			result.IsTeamHouse = value.(string)
		case "status":
			result.Status = value.(string)
		case "source_type":
			result.SourceType = toSearchString(value)
		case "approval_status":
			result.ApprovalStatus = toSearchString(value)
		case "is_promoted":
			result.IsPromoted = toSearchString(value)
		case "last_refresh_at":
			result.LastRefreshAt = toSearchString(value)
		case "long_price":
			result.LongPrice = toSearchInt(value)
		case "long_commission":
			result.LongCommission = toSearchInt(value)
		case "short_price":
			result.ShortPrice = toSearchInt(value)
		case "short_commission":
			result.ShortCommission = toSearchInt(value)
		case "house_id":
			result.HouseId = value.(string)
		case "owner":
			switch v := value.(type) {
			case string:
				result.Owner = v
			case float64:
				result.Owner = strconv.Itoa(int(v))
			case int:
				result.Owner = strconv.Itoa(v)
			}
		}
	}

	return result
}

func (d *ResourceBuffer) ToData() map[string]interface{} {
	return map[string]interface{}{
		"house_id":         d.HouseId,
		"owner":            d.Owner,
		"city":             d.City,
		"districts":        d.Districts,
		"district_ids":     d.DistrictIds,
		"xiaoqu_id":        d.XiaoquId,
		"xiaoqu":           d.Xiaoqu,
		"house_type":       d.HouseType,
		"rent_type":        d.RentType,
		"price":            d.Price,
		"commission_price": d.CommissionPrice,
		"feature":          d.Feature,
		"is_team_house":    d.IsTeamHouse,
		"status":           d.Status,
		"last_update":      d.LastUpdate,

		"source_type":      d.SourceType,
		"approval_status":  d.ApprovalStatus,
		"long_price":       d.LongPrice,
		"long_commission":  d.LongCommission,
		"short_price":      d.ShortPrice,
		"short_commission": d.ShortCommission,
		"is_promoted":      d.IsPromoted,
		"last_refresh_at":  d.LastRefreshAt,
	}
}

// toSearchString 兼容索引里同一字段可能是字符串或数字的情况。
// 老索引写入过不带类型约束的数据，直接断言会 panic。
func toSearchString(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		return strconv.Itoa(int(v))
	case int:
		return strconv.Itoa(v)
	case bool:
		return boolToSearchValue(v)
	}
	return ""
}

// toSearchInt 同上，数值字段可能以字符串形式存在索引里。
func toSearchInt(value interface{}) int {
	switch v := value.(type) {
	case int:
		return v
	case float64:
		return int(v)
	case string:
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0
		}
		return n
	}
	return 0
}

func boolToSearchValue(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
