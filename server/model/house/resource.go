package house

import (
	"github.com/flipped-aurora/gin-vue-admin/server/model/common"
	"gorm.io/gorm"
	"time"
)

type Resource struct {
	ID              uint                 `gorm:"primarykey" json:"ID"` // 主键ID
	CreatedAt       time.Time            // 创建时间
	UpdatedAt       time.Time            // 更新时间
	DeletedAt       gorm.DeletedAt       `gorm:"index" json:"-"`                                                                                                                                                                        // 删除时间
	City            string               `json:"city"`                                                                                                                                                                                  // 所属城市
	Region          string               `json:"region"`                                                                                                                                                                                // 行政区
	Districts       string               `json:"districts"`                                                                                                                                                                             // 所属商圈
	DistrictIds     string               `json:"district_ids"`                                                                                                                                                                          // 所属商圈ID串
	XiaoquId        uint                 `json:"xiaoqu_id" gorm:"index:idx_owner_xq_building_unit_house_room,priority:2;index:idx_owner_xq_building_unit_house,priority:2;index:idx_owner_xq,priority:2"`                               // 所属小区ID
	Xiaoqu          string               `json:"xiaoqu"`                                                                                                                                                                                // 所属小区名称
	HouseType       string               `json:"house_type,omitempty"`                                                                                                                                                                  // 房屋类型
	RentType        string               `json:"rent_type,omitempty"`                                                                                                                                                                   // 出租类型
	RoomCode        string               `json:"room_code" gorm:"index:idx_owner_xq_building_unit_house_room,priority:6"`                                                                                                               // 房间号
	BuildingId      string               `json:"building_id,omitempty" gorm:"index:idx_owner_xq_building_unit_house_room,priority:3;index:idx_owner_xq_building_unit_house,priority:3"`                                                 // 楼栋ID
	UnitId          string               `json:"unit_id,omitempty" gorm:"index:idx_owner_xq_building_unit_house_room,priority:4;index:idx_owner_xq_building_unit_house,priority:4"`                                                     // 单元ID
	HouseId         string               `json:"house_id,omitempty" gorm:"index:idx_owner_xq_building_unit_house_room,priority:5;index:idx_owner_xq_building_unit_house,priority:5"`                                                    // 房号ID
	DoorNo          string               `json:"door_no,omitempty"`                                                                                                                                                                     // 门牌号
	Floor           string               `json:"floor"`                                                                                                                                                                                 // 楼层
	RoomNumber      int                  `json:"room_number"`                                                                                                                                                                           // 房间数量
	Area            string               `json:"area"`                                                                                                                                                                                  // 房源面积
	Price           int                  `json:"price"`                                                                                                                                                                                 // 房源价格
	CommissionPrice int                  `json:"commission_price"`                                                                                                                                                                      // 返佣金额
	Feature         string               `json:"feature"`                                                                                                                                                                               // 房源特色
	Remarks         string               `json:"remarks"`                                                                                                                                                                               // 备注信息
	Attachments     common.AttachmentMap `json:"attachments" gorm:"TYPE:json"`                                                                                                                                                          // 房源图片
	HasPic          bool                 `json:"hasPic"`                                                                                                                                                                                // 是否有照片
	IsTeamHouse     bool                 `json:"is_team_house" gorm:"default:0;comment:当前状态"`                                                                                                                                           // 是否团队房源
	Owner           uint                 `json:"owner" gorm:"index:idx_owner_xq_building_unit_house_room,priority:1;index:idx_owner_xq_building_unit_house,priority:1;index:idx_owner_xq,priority:1;index:idx_owner_status,priority:1"` // 房源归属用户ID
	Status          string               `json:"status" gorm:"index:idx_owner_status,priority:2;index:idx_source_status_expires,priority:2"`                                                                                            // 状态
	ApprovalStatus  string               `json:"approval_status"`                                                                                                                                                                       // 审批状态
	Phone           string               `json:"phone"`                                                                                                                                                                                 // 联系手机号
	UpdatedLastAt   time.Time            `json:"updated_last_at"`                                                                                                                                                                       // 最后编辑时间
	Follow          int                  `json:"follow"`                                                                                                                                                                                // 关注次数
	View            int                  `json:"view"`                                                                                                                                                                                  // 浏览次数
	Shared          int                  `json:"shared"`                                                                                                                                                                                // 分享次数
	Click           int                  `json:"click"`                                                                                                                                                                                 // 电话获取次数

	// ===== 以下为本期新增字段 =====

	// 房源来源，取值见 enums.go 的 ResourceSource*。
	// 决定三件事：是否参与 15 天过期下架、是否占用经纪人额度、是否进房东直租频道。
	// 存量数据为空串，迁移时统一回填为 agent。
	SourceType string `json:"source_type" gorm:"size:32;default:agent;index:idx_source_status_expires,priority:1;comment:房源来源"`
	// 房东用户 ID，指向 sys_users。只有房东来源的房源才有值，经纪人普通房源为 0。
	//
	// 与 Owner 的分工（重要，不要搞反）：
	//   Owner          永远是经纪人，含义不变。全仓库 45 处 owner 查询都按这个语义，
	//                  包括录入额度统计（CountOnShelfByUser）、我的房源列表、
	//                  团队房源标记、批量导入查重。改它会连带出错。
	//   LandlordUserID 只表示房东是谁，不参与上面那些经纪人维度的查询。
	//
	// 两个字段指向不同的表，这点最容易搞错：
	//   Owner          → sys_users.id   （系统用户表，经纪人能登管理后台）
	//   LandlordUserID → wx_users.id    （普通用户表，房东不能登后台）
	// 两张表各自自增，所以 Owner=5 和 LandlordUserID=5 毫无关系。
	// 不要把这两个值放进同一个变量传递，也不要拿一个去查另一张表。
	//
	// 两种来源下两个字段的取值：
	//   agent            Owner=经纪人  LandlordUserID=0
	//   landlord_direct  Owner=0        LandlordUserID=房东
	//
	// 经纪人邀约、房东授权产生的房源也是 landlord_direct：经纪人只是发起了
	// 邀约，房东提交的房源跟这个经纪人没有归属关系——不占他的额度、不进他的
	// 房源列表、他也不能编辑，所以在房源表上和房东自己发布的房源没有区别。
	// 邀约关系记在 house_landlord_invites 的 inviter_user_id 上，那里才是
	// 「谁邀约的」的唯一来源，用于邀请记录页的统计和佣金归属（R-13）。
	//
	// 额度统计必须同时按 source_type 过滤，不能只靠 owner=0 兜底：
	// 漏了过滤条件时 owner=0 不会报错，只会静默算错。
	LandlordUserID uint `json:"landlord_user_id" gorm:"index;comment:房东用户ID"`

	// 长租价格和返佣。长租必填，是对外展示的主价格。
	// 存量数据从 Price / CommissionPrice 迁移填充。
	LongPrice      int `json:"long_price" gorm:"comment:长租价格，元/月"`
	LongCommission int `json:"long_commission" gorm:"comment:长租返佣，元/年"`
	// 短租价格和返佣，可空。为 0 时接口不返回短租字段（R-02）。
	ShortPrice      int `json:"short_price" gorm:"comment:短租价格，元/月，可空"`
	ShortCommission int `json:"short_commission" gorm:"comment:短租返佣，元/年，可空"`

	// 最近一次上架时间。重新上架会刷新。
	PublishedAt *time.Time `json:"published_at" gorm:"comment:最近一次上架时间"`
	// 最近一次刷新时间。经纪人点"刷新"续 15 天时更新。
	LastRefreshAt *time.Time `json:"last_refresh_at" gorm:"comment:最近刷新时间"`
	// 到期时间，由上架/编辑/刷新三者中最新的时间 + 窗口天数算出（R-01）。
	// 房东来源房源不参与过期，该字段为空。
	ExpiresAt *time.Time `json:"expires_at" gorm:"index:idx_source_status_expires,priority:3;comment:到期时间"`

	// 是否占用推广位。产品已确认"置顶"和"推广"是同一件事，不要再加 is_top。
	// 地图和列表排序依赖它，ZincSearch 也必须同步这个字段（R-04）。
	IsPromoted bool `json:"is_promoted" gorm:"default:0;index;comment:是否推广"`
	// 推广开始时间。取消推广时不清空，保留用于追溯。
	PromotedAt *time.Time `json:"promoted_at" gorm:"comment:推广开始时间"`

	// 下架原因，取值见 enums.go 的 OffShelfReason*。
	OffShelfReason string `json:"off_shelf_reason" gorm:"size:32;comment:下架原因"`
	// 签约周期，取值见 enums.go 的 RentalPeriod*。
	// 下架原因为 rented 时必填，只用于统计去化速度，不对外展示（R-09）。
	RentalPeriod string `json:"rental_period" gorm:"size:32;comment:签约周期"`
	// 下架操作来源：landlord_self（业主自助）或 support（客服代办）。
	// 原型 17 要求保存来源——客服代办的下架出纠纷时要能查到是谁操作的。
	// 取值见 service/house/landlord_resource.go 的 OffShelfSource*。
	OffShelfSource string `json:"off_shelf_source" gorm:"size:32;comment:下架操作来源"`

	//Saler        string `json:"saler"`        // 销售
	//Designer     string `json:"designer"`     // 设计师
	//LeaseEndDate string `json:"leaseEndDate"` // 截止日期
}

func (land Resource) TableName() string {
	return "house_resources"
}
