package house

import "gorm.io/gorm"

// 本文件回答一个问题：一套房源属于经纪人还是业主，以及属于哪一个。
//
// 判断依据只有 SourceType 一个字段，不要用 Owner 或 LandlordUserID 是否为 0
// 来反推来源——那是靠数据约定兜底，漏填时不报错、只会静默算错。
//
// 两种来源的字段取值（详见 resource.go 上 LandlordUserID 的注释）：
//   agent            Owner=经纪人  LandlordUserID=0
//   landlord_direct  Owner=0        LandlordUserID=房东
//
// 经纪人邀约、房东授权产生的房源也是 landlord_direct，不单独区分来源。

// OwnerKind 房源归属类型。
type OwnerKind string

const (
	// OwnerKindAgent 属于经纪人。
	OwnerKindAgent OwnerKind = "agent"
	// OwnerKindLandlord 属于业主。
	OwnerKindLandlord OwnerKind = "landlord"
)

// IsAgentResource 是否为经纪人录入的房源。
//
// 注意空 SourceType 也算经纪人房源：存量数据在本期迁移前没有该字段，
// 回填脚本会统一写成 agent，但回填完成前读到的仍是空串。
func (r Resource) IsAgentResource() bool {
	return !IsLandlordSource(r.SourceType)
}

// IsLandlordResource 是否为业主发布的房源，含房东直租和邀约授权两种。
func (r Resource) IsLandlordResource() bool {
	return IsLandlordSource(r.SourceType)
}

// OwnerKind 返回这套房源归谁。
func (r Resource) OwnerKind() OwnerKind {
	if r.IsLandlordResource() {
		return OwnerKindLandlord
	}
	return OwnerKindAgent
}

// OwnerUserID 返回归属人的用户 ID，配合 OwnerKind 使用。
// 经纪人房源返回 Owner，房东直租房源返回 LandlordUserID。
//
// 返回 0 表示数据不完整（房东直租房源没有 LandlordUserID，或经纪人房源没有 Owner），
// 调用方应当把它当作异常处理，而不是当作"没有归属人"放过去。
func (r Resource) OwnerUserID() uint {
	if r.IsLandlordResource() {
		return r.LandlordUserID
	}
	return r.Owner
}

// BelongsToAgent 这套房源是否属于指定经纪人。
// 房东直租房源对任何经纪人都返回 false——包括发起邀约的那个经纪人，
// 房东提交的房源跟邀约人没有归属关系。
func (r Resource) BelongsToAgent(userID uint) bool {
	if userID == 0 || !r.IsAgentResource() {
		return false
	}
	return r.Owner == userID
}

// BelongsToLandlord 这套房源是否属于指定业主。
//
// userID 这里是 wx_users.id（房东在普通用户表里），不是 sys_users.id。
// 和 BelongsToAgent 的参数来自不同的表，调用方必须清楚手上的 ID 是哪一种——
// 传错了不会报错，只会静默返回 false 或者更糟：恰好撞上另一张表的同号 ID。
func (r Resource) BelongsToLandlord(userID uint) bool {
	if userID == 0 || !r.IsLandlordResource() {
		return false
	}
	return r.LandlordUserID == userID
}

// CanEditBy 指定用户能否编辑这套房源，不含后台运营（运营走单独的管理接口）。
//
// 经纪人房源只有归属经纪人能编辑；房东直租房源只有该房东能编辑，
// 发起邀约的经纪人也不能编辑房东提交的房源。
func (r Resource) CanEditBy(userID uint) bool {
	return r.BelongsToAgent(userID) || r.BelongsToLandlord(userID)
}

// RejectUnauthorizedIDs 在一批房源里挑出指定用户无权操作的 ID，按传入顺序返回。
//
// 用在批量接口上：请求体里的 ID 是客户端给的，必须逐个确认归属，
// 否则传别人的 ID 过来就能替别人上下架。
//
// found 是按这批 ID 从库里查出来的记录，顺序无所谓。
// 查不到的 ID 一律算无权操作，不单独报「不存在」——
// 否则这个接口就成了探测房源 ID 是否存在的工具。
func RejectUnauthorizedIDs(found []Resource, requested []uint, userID uint) []uint {
	editable := make(map[uint]bool, len(found))
	for _, item := range found {
		if item.CanEditBy(userID) {
			editable[item.ID] = true
		}
	}

	var rejected []uint
	for _, id := range requested {
		if !editable[id] {
			rejected = append(rejected, id)
		}
	}
	return rejected
}

// ===== 列表查询用的 SQL 条件 =====
//
// 上面那些方法要先把记录查出来才能判断，列表查询用不上。
// 下面是等价的 GORM Scope，语义必须和上面的方法保持一致——
// 改了一边务必同步另一边。

// ScopeAgentResources 只查经纪人房源。
// 存量数据 source_type 可能是空串或 NULL（回填完成前），一并算作经纪人房源。
func ScopeAgentResources(db *gorm.DB) *gorm.DB {
	return db.Where(
		"(source_type IS NULL OR source_type = '' OR source_type = ?)",
		ResourceSourceAgent,
	)
}

// ScopeLandlordResources 只查房东直租房源，含房东自己发布和经纪人邀约授权两种
// （两者共用 landlord_direct 一个取值，见 enums.go）。
func ScopeLandlordResources(db *gorm.DB) *gorm.DB {
	return db.Where("source_type = ?", ResourceSourceLandlordDirect)
}

// ScopeOwnedByAgent 查某个经纪人名下的房源。
//
// 必须同时限定 source_type：只写 owner = ? 的话，哪天有房东直租房源被误写了
// owner，就会混进经纪人的额度统计和"我的房源"列表里。
// 录入额度统计（CountOnShelfByUser）必须用这个 Scope。
func ScopeOwnedByAgent(userID uint) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return ScopeAgentResources(db).Where("owner = ?", userID)
	}
}

// ScopeOwnedByLandlord 查某个房东名下的直租房源，用于房东端"我的房源"。
func ScopeOwnedByLandlord(userID uint) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return ScopeLandlordResources(db).Where("landlord_user_id = ?", userID)
	}
}
