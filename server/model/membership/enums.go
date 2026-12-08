package membership

// 会员、权益包和线下收款的业务枚举（规格 3.4.1 / 7.6）。
//
// 这个包是新建的，没有存量数据，所以取值可以自解释。
// 一旦上线就不能改了——权益批次会长期留存，改取值会让历史批次读不出来。

// EntitlementType 权益类型。
//
// 每种类型的消费语义完全不同，不能用同一套处理（规格「权益批次到期与关联房源下架」）：
//   - publish_slot      占槽位，释放时归还。到期要把关联房源下架。
//   - promotion_slot    占槽位，释放时归还。到期只取消推广，不一定下架房源。
//   - landlord_contact  按次永久消耗，下架不返还。到期只影响后续查看。
//   - invite_qual       只做资格校验，不扣减任何数量。
const (
	// EntitlementPublishSlot 录入/上架槽位。限制的是"同时在架房源数"，
	// 不是"累计发布数"——下架后槽位归还（原型 04e）。
	EntitlementPublishSlot = "publish_slot"
	// EntitlementPromotionSlot 推广位。同样是并发占用，不是永久购买。
	EntitlementPromotionSlot = "promotion_slot"
	// EntitlementLandlordContact 房东直租联系方式查看次数。
	// 这个是真消耗：用掉就没了，房源下架也不返还（规格「直租查看包叠加」）。
	EntitlementLandlordContact = "landlord_contact"
	// EntitlementInviteQualification 邀约资格。只校验有没有，不扣次数。
	EntitlementInviteQualification = "invite_qual"
)

// IsSlotEntitlement 是否为"槽位型"权益。
//
// 槽位型和消耗型的区别决定了释放逻辑：槽位型释放时要把额度还回批次，
// 消耗型释放时什么都不做。混淆的后果是用户的查看次数会在房源下架时
// 凭空变多，或者槽位永远还不回来。
func IsSlotEntitlement(entitlementType string) bool {
	return entitlementType == EntitlementPublishSlot ||
		entitlementType == EntitlementPromotionSlot
}

// IsValidEntitlementType 权益类型是否合法。
func IsValidEntitlementType(entitlementType string) bool {
	switch entitlementType {
	case EntitlementPublishSlot, EntitlementPromotionSlot,
		EntitlementLandlordContact, EntitlementInviteQualification:
		return true
	default:
		return false
	}
}

// SourceKind 批次来源种类。决定消费优先级。
//
// 产品已确认的口径是「会员额度优先，用完再用独立包」（规格「批次消费顺序」），
// 所以必须能区分一个批次是会员带的还是单独买的。
//
// 注意这个口径和"独立包优先、避免用户付费包闲置"相反，是产品明确选的。
// 副作用是用户买的独立包可能闲置到过期，所以接口要把两种剩余量分开返回，
// 让用户自己判断什么时候买包。
const (
	// SourceKindMembership 会员套餐附带的额度。优先消费。
	SourceKindMembership = "membership"
	// SourceKindPackage 单独购买的权益包（录房包、直租查看包）。后消费。
	SourceKindPackage = "package"
	// SourceKindLegacy 切到批次模型之前，直接记在 sys_users 上的旧额度。
	//
	// 由启动时的迁移生成（initialize/migrate_membership_quota.go），
	// 不会过期。单独一种来源而不是混进 package：
	// 会员中心把「会员额度剩余」和「独立包剩余」分开展示，
	// 把旧额度算进独立包会让用户看到一个自己从没买过的"包"。
	SourceKindLegacy = "legacy"
)

// consumePriority 消费优先级，数字小的先消费。
//
// 不把优先级存成批次上的一个可编辑数字，而是从 source_kind 算出来：
// 存数字的话，后台改一次配置就能让历史批次的消费顺序变掉，
// 而消费顺序是已经写进流水的事实，不该被追溯修改。
//
// 三级顺序的理由：
//  1. 会员额度先用——它会随会员到期清零，不先用就浪费了（产品已确认的口径）。
//  2. 独立包次之——有自己的到期时间，也会浪费。
//  3. 存量旧额度最后——它永不过期，放到最后不会有任何损失。
//
// 这个函数必须和 service/membership 里那段排序 SQL 完全一致。
// 两边不一致的后果是：SQL 按一个顺序选批次，Go 代码按另一个顺序判断，
// 排查时会看到"明明该扣会员额度，却扣了独立包"。
// TestConsumePriorityMatchesSQLOrder 守着这个对应关系。
func consumePriority(sourceKind string) int {
	switch sourceKind {
	case SourceKindMembership:
		return 0
	case SourceKindLegacy:
		return 2
	default:
		// 独立包，以及任何未知来源。未知来源不能排到会员前面——
		// 脏数据不该抢占用户会先浪费掉的那部分额度。
		return 1
	}
}

// ConsumePriority 导出版本，给迁移脚本和排序 SQL 的一致性测试用。
func ConsumePriority(sourceKind string) int {
	return consumePriority(sourceKind)
}

// 批次状态。
const (
	LotStatusActive    = "active"    // 生效中，可消费
	LotStatusExpired   = "expired"   // 已到期，不参与新消费
	LotStatusCancelled = "cancelled" // 已作废（反向批次产生）
	LotStatusRefunding = "refunding" // 退款处理中，暂停消费
)

// IsLotConsumable 批次是否可消费。
// 只有 active 可消费——其余三种状态都不能，包括 refunding：
// 退款处理中还允许消费的话，退款金额算不清。
func IsLotConsumable(status string) bool {
	return status == LotStatusActive
}

// 会员状态（membership_user_level_packages.status）。
const (
	MembershipPending   = "pending"
	MembershipActive    = "active"
	MembershipExpired   = "expired"
	MembershipCancelled = "cancelled"
)

// 商品类型（membership_level_packages.plan_type / membership_benefit_packages.package_type）。
const (
	PlanTypeFree     = "free"      // 注册会员，永久，无任何额度
	PlanTypePaid     = "paid"      // 付费会员套餐
	PackagePublish   = "publish"   // 录房包
	PackageContact   = "contact"   // 直租查看包
	PackagePromotion = "promotion" // 房源推广包
)

// 线下收款状态（offline_payments.status）。
const (
	PaymentActive    = "active"    // 有效，已开通权益
	PaymentCancelled = "cancelled" // 已作废，须有反向流水
)

// 收款对应的商品类型（offline_payments.product_type）。
const (
	ProductTypeMembership = "membership" // 买的是会员套餐
	ProductTypePackage    = "package"    // 买的是独立权益包
)
