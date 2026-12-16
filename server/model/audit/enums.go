package audit

// 审计事件的枚举取值。
//
// 这些值会长期留在库里，上线后不能改——改了历史记录就读不出来了。
// 所以全部用自解释的英文短名，不用数字编码。

// 对象类型。
const (
	ObjectResource    = "resource"    // 房源
	ObjectIdentity    = "identity"    // 实名记录
	ObjectEntitlement = "entitlement" // 权益批次
	ObjectPayment     = "payment"     // 线下收款
	ObjectInvite      = "invite"      // 房东邀约
	ObjectCompany     = "company"     // 公司
	ObjectPopup       = "popup"       // 弹窗配置
	ObjectFeature     = "feature"     // 功能开关
	ObjectContact     = "contact"     // 联系方式授权
)

// 事件类型。
//
// 命名统一用「对象.动作」：查询时能按前缀筛出某个对象的所有事件，
// 而且新增事件不用担心和别的对象撞名。
const (
	// 房源
	EventResourceOffShelf = "resource.off_shelf" // 下架
	EventResourceOnShelf  = "resource.on_shelf"  // 上架
	EventResourceApproved = "resource.approved"  // 审核通过
	EventResourceRejected = "resource.rejected"  // 审核驳回
	EventResourceDeleted  = "resource.deleted"   // 删除
	EventResourceEdited   = "resource.edited"    // 编辑

	// 联系方式（§10.3 明确要求授权必须有审计）
	EventContactRevealed     = "contact.revealed"      // 查看联系方式并扣次
	EventContactDedupe       = "contact.dedupe"        // 命中 24 小时去重，未扣次
	EventContactWechatMarked = "contact.wechat_marked" // 后台标记是否已添加微信

	// 权益
	EventEntitlementExpired  = "entitlement.expired"  // 批次到期
	EventEntitlementMigrated = "entitlement.migrated" // 占用迁移到其他批次
	EventEntitlementGranted  = "entitlement.granted"  // 发放
	EventEntitlementDisabled = "entitlement.disabled" // 后台停用权益

	// 收款
	EventPaymentRegistered = "payment.registered" // 登记
	EventPaymentCancelled  = "payment.cancelled"  // 作废

	// 实名
	EventIdentityVerified = "identity.verified" // 核验通过
	EventIdentityDeleted  = "identity.deleted"  // 后台删除

	// 配置类
	EventPopupSaved     = "popup.saved"     // 保存弹窗版本
	EventFeatureToggled = "feature.toggled" // 功能开关变更
)

// 操作人类型。
//
// 必须和 OperatorID 一起读：经纪人 ID 来自 sys_users，房东 ID 来自 wx_users，
// 两张表 ID 会撞，只看 ID 分不出是谁。
const (
	OperatorSystem   = "system"   // 定时任务或系统内部动作，OperatorID 为 0
	OperatorAgent    = "agent"    // 经纪人（sys_users）
	OperatorLandlord = "landlord" // 房东（wx_users）
	OperatorAdmin    = "admin"    // 后台运营（sys_users，但走后台路由）
)

// 触发来源。
const (
	SourceAPI     = "api"     // 小程序或前端接口
	SourceAdmin   = "admin"   // 后台运营接口
	SourceTimer   = "timer"   // 定时任务
	SourceMigrate = "migrate" // 启动迁移脚本
)
