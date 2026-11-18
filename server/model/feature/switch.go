package feature

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 功能开关（R-22：全局开关关闭时拒绝新操作，历史记录保留）。
//
// 为什么不用 sys_params：那张表是通用键值配置，值是字符串，
// 没有"这个键是开关"这个语义。实际后果有两个：
//
//  1. 运营在后台看到的是一堆混在一起的配置项，分不出哪些是开关、
//     哪些改了会直接关停功能。
//  2. 取值没有约束。开关的值被填成 "开启"、"TRUE"、"y" 都有可能，
//     而判断代码只认其中几种，剩下的会静默当成关闭——
//     运营以为开了，功能其实没开，而且没有任何报错。
//
// 这张表用 bool 列存状态，取值由数据库类型保证，不需要解析。
type FeatureSwitch struct {
	global.GVA_MODEL

	// Key 开关键，取值见 Key* 常量。唯一索引。
	//
	// 不用自增 ID 作为业务标识：判断点写的是 IsEnabled(KeyInviteEnabled)，
	// 用 ID 的话每个判断点都得先查一次"这个功能对应哪个 ID"。
	Key string `json:"key" gorm:"size:64;uniqueIndex;comment:开关键"`

	// Name 展示名，给后台列表用。
	Name string `json:"name" gorm:"size:64;comment:展示名"`

	Enabled bool `json:"enabled" gorm:"comment:是否开启"`

	// Description 说明。关掉之后会发生什么，写给运营看。
	//
	// 这个字段不是装饰：开关的影响面往往不直观（关掉"邀约"
	// 不只是隐藏入口，已发出的邀约还能不能授权是另一回事）。
	// 没有说明的话运营只能靠猜，或者关掉之后观察用户投诉。
	Description string `json:"description" gorm:"size:255;comment:说明"`

	OperatorID uint      `json:"operatorId" gorm:"comment:最后修改人"`
	ChangedAt  time.Time `json:"changedAt" gorm:"comment:最后修改时间"`
}

func (FeatureSwitch) TableName() string {
	return "feature_switches"
}

// 开关键。
//
// 这些值会被写进数据库，上线后不能改——改了之后旧行还在，
// 新代码读不到，功能会按默认值行为，而运营看到的还是旧行的状态。
const (
	// KeyInviteEnabled 房东邀约功能（R-22 列举的入口之一）。
	KeyInviteEnabled = "invite_enabled"
	// KeyLandlordDirectEnabled 房东直租频道。
	KeyLandlordDirectEnabled = "landlord_direct_enabled"
	// KeyPromotionEnabled 房源推广。
	KeyPromotionEnabled = "promotion_enabled"
	// KeyVirtualNumberEnabled 虚拟号。
	//
	// 默认关闭——供应商还没到位，VirtualCallProvider 是空实现。
	// 默认开启的话，用户点拨打会拿到一个"供应商未配置"的错误，
	// 而他看到的是功能坏了，不是功能没上线。
	KeyVirtualNumberEnabled = "virtual_number_enabled"
	// KeyPublishRequireIdentity 录入房源前必须实名（原型 04e 第 1 条）。
	//
	// 默认关闭。第三方核验通道还没接，直接强制会让所有存量经纪人
	// 下次上架就被拦住，而他们没有自助通过的途径。
	KeyPublishRequireIdentity = "publish_require_identity"
)

// switchDefault 开关的默认值和说明。
//
// 为什么要有默认值注册表，而不是在每个判断点传一个默认值：
// 同一个开关会在多处判断（邀约功能至少在创建邀约、分享页、
// 授权页三处）。默认值写在调用点的话，几处写得不一样，
// 开关行只要缺失就会出现"创建邀约被拒，但授权页能打开"这种
// 自相矛盾的状态，而且很难想到去怀疑默认值。
type switchDefault struct {
	name        string
	enabled     bool
	description string
}

// defaults 全部开关的默认配置。
//
// 默认值的总原则：已经上线的功能默认开启，没上线的默认关闭。
//
// 这条原则是为了让"开关表是空的"这件事不造成故障。
// AutoMigrate 只建表不插数据，所以发版那一刻表里一行都没有——
// 如果默认是关闭，邀约、直租、推广会在升级的瞬间全部停止工作，
// 而运营并不知道自己需要去插几行数据。
var defaults = map[string]switchDefault{
	KeyInviteEnabled: {
		name:        "房东邀约",
		enabled:     true,
		description: "关闭后不能创建新邀约，已发出的邀约仍可授权",
	},
	KeyLandlordDirectEnabled: {
		name:        "房东直租频道",
		enabled:     true,
		description: "关闭后直租频道不返回房源，已有房源不下架",
	},
	KeyPromotionEnabled: {
		name:        "房源推广",
		enabled:     true,
		description: "关闭后不能开通新推广，已推广房源保持推广状态",
	},
	KeyVirtualNumberEnabled: {
		name:        "虚拟号",
		enabled:     false,
		description: "供应商未接入前保持关闭。开启后拨打走虚拟号中转",
	},
	KeyPublishRequireIdentity: {
		name:        "录入前实名校验",
		enabled:     false,
		description: "开启后未实名的经纪人不能录入和上架房源",
	},
}

// DefaultEnabled 某个开关在没有数据库记录时的默认状态。
//
// 未注册的键返回 false：那说明代码里用了一个没声明的开关键，
// 大概率是拼写错误。返回 true 会让一个本不存在的功能"默认开启"，
// 而返回 false 至少会让人发现功能没生效然后去查。
func DefaultEnabled(key string) bool {
	if def, ok := defaults[key]; ok {
		return def.enabled
	}
	return false
}

// AllDefaults 返回全部开关的默认配置，用于启动时写入种子数据。
func AllDefaults() []FeatureSwitch {
	list := make([]FeatureSwitch, 0, len(defaults))
	for key, def := range defaults {
		list = append(list, FeatureSwitch{
			Key:         key,
			Name:        def.name,
			Enabled:     def.enabled,
			Description: def.description,
		})
	}
	return list
}

// IsKnownKey 是否为已声明的开关键。
func IsKnownKey(key string) bool {
	_, ok := defaults[key]
	return ok
}
