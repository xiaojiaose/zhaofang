package house

// 本文件集中定义房源相关的业务枚举。
//
// 重要：ResourceStatus* 和 ResourceApproval* 的字面量与线上存量数据一一对应，
// 不能修改取值，否则历史数据读不出来。新增状态必须同时考虑存量迁移。

// 房源上架状态，对应 Resource.Status 字段。
const (
	// ResourceStatusOnShelf 在架可租。历史取值为“待出租”，含义是已上架、等待租客。
	ResourceStatusOnShelf = "待出租"
	// ResourceStatusOffShelf 已下架，不对经纪人公开、不进地图和搜索、不占推广位。
	ResourceStatusOffShelf = "已下架"
)

// 房源审批状态，对应 Resource.ApprovalStatus 字段。
// 空串表示尚未进入审核，历史数据中大量存在，判断时不能漏掉这种情况。
const (
	// ResourceApprovalNone 未审核。新建房源的默认状态（空串）。
	ResourceApprovalNone = ""
	// ResourceApprovalPassed 审核通过。
	ResourceApprovalPassed = "通过"
	// ResourceApprovalRejected 审核未通过。
	ResourceApprovalRejected = "未通过"
)

// 房源来源，对应本期新增的 Resource.SourceType 字段。
// 决定三件事：是否参与 15 天过期下架、是否占用经纪人额度、是否进房东直租频道。
const (
	// ResourceSourceAgent 经纪人自己录入的普通房源。参与 15 天过期，占用经纪人额度。
	ResourceSourceAgent = "agent"
	// ResourceSourceInviteDraft is private until the landlord authorizes it.
	ResourceSourceInviteDraft = "invite_draft"
	// ResourceSourceLandlordDirect 房东直租房源。不过期、不占经纪人任何额度。
	//
	// 经纪人邀约、房东授权产生的房源也用这个值，不单独区分。原因是两者在房源表上
	// 字段取值和行为完全一致（都是 Owner=0、不过期、不占额度、进直租频道），
	// 分两个值没有任何判断会用到，只会让人误写成 == 某一个值而漏掉另一半。
	//
	// 要查某套房源是不是邀约来的，查 house_landlord_invites 的 resource_id，
	// 那里才有邀约人、佣金快照和授权时间。
	ResourceSourceLandlordDirect = "landlord_direct"
)

// IsLandlordSource 判断房源是否为房东来源。
// 房东来源的房源跳过 15 天过期任务，也不计入经纪人的录入和推广额度。
func IsLandlordSource(sourceType string) bool {
	return sourceType == ResourceSourceLandlordDirect
}

// 下架原因，对应本期新增的 Resource.OffShelfReason 字段。
const (
	// OffShelfReasonRented 已出租下架。必须同时写入 RentalPeriod（R-09）。
	OffShelfReasonRented = "rented"
	// OffShelfReasonExpired 到期自动下架，由定时任务写入（R-01）。
	OffShelfReasonExpired = "expired"
	// OffShelfReasonManual 经纪人或房东主动下架。
	OffShelfReasonManual = "manual"
	// OffShelfReasonAdmin 后台运营下架，需记录操作人。
	OffShelfReasonAdmin = "admin"
	// OffShelfReasonMembershipExpired 会员到期导致下架，同时释放推广位。
	OffShelfReasonMembershipExpired = "membership_expired"
	// OffShelfReasonEntitlementExpired 权益批次到期且无法迁移到其他批次。
	OffShelfReasonEntitlementExpired = "entitlement_expired"
	// OffShelfReasonMembershipDisabled 后台立即停用会员/权益后，有效录房额度不足。
	OffShelfReasonMembershipDisabled = "membership_disabled"
)

// 签约周期，对应本期新增的 Resource.RentalPeriod 字段。
// 下架原因为 rented 时必填，只用于统计去化速度，不对外展示（R-09）。
const (
	RentalPeriodNone         = "not_rent"      // 不租了
	RentalPeriodOneMonth     = "one_month"     // 1 个月
	RentalPeriodTwoMonths    = "two_months"    // 2 个月
	RentalPeriodThreeMonths  = "three_months"  // 3 个月
	RentalPeriodFourMonths   = "four_months"   // 4 个月
	RentalPeriodFiveMonths   = "five_months"   // 5 个月
	RentalPeriodSixMonths    = "six_months"    // 6 个月
	RentalPeriodSevenMonths  = "seven_months"  // 7 个月
	RentalPeriodEightMonths  = "eight_months"  // 8 个月
	RentalPeriodNineMonths   = "nine_months"   // 9 个月
	RentalPeriodTenMonths    = "ten_months"    // 10 个月
	RentalPeriodElevenMonths = "eleven_months" // 11 个月
	RentalPeriodUnderYear    = "under_1_year"  // 旧版兼容值，表示 1~11 个月
	RentalPeriodOneYear      = "one_year"      // 1 年
	RentalPeriodOverYear     = "over_1_year"   // 1 年以上
)

// 审核驳回原因码，对应 house_review_records.reason_code（R-08）。
// 取值来自后台原型的固定选项，选 other 时必须填写说明文本。
const (
	RejectReasonBadImage      = "bad_image"      // 图片不清晰 / 非实拍
	RejectReasonPriceMismatch = "price_mismatch" // 价格与区域行情不符
	RejectReasonInfoMismatch  = "info_mismatch"  // 信息与提交内容不符
	RejectReasonDuplicate     = "duplicate"      // 重复房源
	RejectReasonAlreadyRented = "already_rented" // 房源已出租
	RejectReasonOther         = "other"          // 其他，必须填 reason_text
)

// IsValidRejectReason reports whether code is one of the fixed backend review reasons.
func IsValidRejectReason(code string) bool {
	switch code {
	case RejectReasonBadImage, RejectReasonPriceMismatch, RejectReasonInfoMismatch,
		RejectReasonDuplicate, RejectReasonAlreadyRented, RejectReasonOther:
		return true
	default:
		return false
	}
}

// RejectReasonLabel returns the user-facing label for a fixed review reason.
func RejectReasonLabel(code string) string {
	switch code {
	case RejectReasonBadImage:
		return "图片不清晰 / 非实拍"
	case RejectReasonPriceMismatch:
		return "价格与区域行情不符"
	case RejectReasonInfoMismatch:
		return "信息与提交内容不符"
	case RejectReasonDuplicate:
		return "重复房源"
	case RejectReasonAlreadyRented:
		return "房源已出租"
	case RejectReasonOther:
		return "其他"
	default:
		return ""
	}
}
