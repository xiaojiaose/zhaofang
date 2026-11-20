package statistics

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
)

// 数据中心统计（规格 §10.2，R-25 / R-26）。
//
// 这个包只读，不写任何表。单独成包是因为它要跨 house、membership、
// system 三个域取数——放进任何一个 service 包都会让那个包
// 依赖另外两个域的模型，而统计是唯一需要这种跨域读取的场景。

type DashboardService struct{}

// DashboardRange 统计的时间区间。
//
// 半开区间 [Start, End)，R-25 明确要求。
//
// 为什么必须是半开：闭区间统计「11月1日到11月1日」时，
// 边界那一刻的记录会同时落进 11月1日 和 11月2日 两个区间，
// 按天拉一个月的数据再求和，总数会比实际多。
type DashboardRange struct {
	Start time.Time
	End   time.Time
}

// Dashboard 数据中心的全部指标（§10.2 的统计口径）。
type Dashboard struct {
	// 区间回显，让前端确认服务端理解的区间和它传的一致。
	Start string `json:"start"`
	End   string `json:"end"`

	// NewAgents 新增经纪人：sys_users.created_at 在区间内。
	NewAgents int64 `json:"newAgents"`
	// ActiveAgents 活跃经纪人：区间内有有效业务事件的去重用户数。
	//
	// 口径见 activeAgents 的注释。规格要求"口径必须固定"，
	// 所以这个定义写在代码注释里而不是靠口头约定。
	ActiveAgents int64 `json:"activeAgents"`

	// NewResources 新增房源：区间内创建的房源数（去重房源，不是事件数）。
	NewResources int64 `json:"newResources"`
	// Views 浏览次数：按访问事件统计。
	Views int64 `json:"views"`
	// ContactClicks 联系方式点击：按联系方式事件统计。
	//
	// 24 小时内重复查看不重复计数——这一点由数据本身保证，
	// 不需要在查询里去重，见 contactClicks 的注释。
	ContactClicks int64 `json:"contactClicks"`

	// InvitesSent 邀约发出：created_at 在区间内。
	InvitesSent int64 `json:"invitesSent"`
	// InvitesAuthorized 邀约已授权：authorized_at 在区间内。
	InvitesAuthorized int64 `json:"invitesAuthorized"`
	// InvitesExpired 邀约已过期：只算 status=expired（R-25）。
	//
	// 角色冲突导致的 failed 不计入。这是 R-25 的明确要求，
	// 也是 expired 和 failed 必须分成两个状态的原因。
	InvitesExpired int64 `json:"invitesExpired"`

	// ActiveMemberships 有效会员：统计时刻处于 active 的会员数。
	//
	// 注意这个指标和区间无关——它是一个"当前快照"。
	// 规格原文是"统计时刻处于 active 的会员"，不是"区间内开通的会员"。
	ActiveMemberships int64 `json:"activeMemberships"`

	// PaymentCount / PaymentAmount 收款笔数和金额（R-26）。
	//
	// 只汇总有效的后台线下收款记录。作废的不计入，金额单位是分。
	PaymentCount  int64 `json:"paymentCount"`
	PaymentAmount int64 `json:"paymentAmount"`
}

// Get 取指定区间的全部统计指标。
//
// 每个指标一条独立查询，不拼成一个大 SQL。
// 理由是这些数来自六张表，拼起来要么多层子查询要么几个 UNION，
// 任何一个口径要调整都得重读整条语句。而这个接口是后台页面
// 打开时调一次，几条简单查询的代价完全可以接受。
func (service *DashboardService) Get(r DashboardRange) (*Dashboard, error) {
	if global.GVA_DB == nil {
		return nil, errors.New("数据库未初始化")
	}
	if !r.End.After(r.Start) {
		return nil, errors.New("结束日期必须晚于开始日期")
	}

	result := &Dashboard{
		Start: r.Start.Format(time.DateOnly),
		End:   r.End.Format(time.DateOnly),
	}

	// 任何一条查询失败就整体失败。不返回部分结果——
	// 后台看到一个"浏览次数 0"分不出是真的没人看还是查询挂了，
	// 而那两件事的处理方式完全不同。
	type counter struct {
		target *int64
		run    func() (int64, error)
	}
	counters := []counter{
		{&result.NewAgents, func() (int64, error) { return service.newAgents(r) }},
		{&result.ActiveAgents, func() (int64, error) { return service.activeAgents(r) }},
		{&result.NewResources, func() (int64, error) { return service.newResources(r) }},
		{&result.Views, func() (int64, error) { return service.views(r) }},
		{&result.ContactClicks, func() (int64, error) { return service.contactClicks(r) }},
		{&result.InvitesSent, func() (int64, error) { return service.invitesSent(r) }},
		{&result.InvitesAuthorized, func() (int64, error) { return service.invitesAuthorized(r) }},
		{&result.InvitesExpired, func() (int64, error) { return service.invitesExpired(r) }},
		{&result.ActiveMemberships, func() (int64, error) { return service.activeMemberships() }},
	}
	for _, c := range counters {
		value, err := c.run()
		if err != nil {
			return nil, err
		}
		*c.target = value
	}

	count, amount, err := service.payments(r)
	if err != nil {
		return nil, err
	}
	result.PaymentCount = count
	result.PaymentAmount = amount

	return result, nil
}

func (service *DashboardService) newAgents(r DashboardRange) (int64, error) {
	var count int64
	err := global.GVA_DB.Model(&system.SysUser{}).
		Where("created_at >= ? AND created_at < ?", r.Start, r.End).
		Count(&count).Error
	return count, err
}

// activeAgents 活跃经纪人：区间内有有效业务事件的去重用户数。
//
// 口径（规格要求"口径必须固定"，所以定义在这里）：
// 以下任一动作算一次有效业务事件——
//  1. 查看过房东联系方式（house_contact_events.viewer_user_id）
//  2. 录入过房源（house_resources.owner）
//  3. 发出过邀约（house_landlord_invites.inviter_user_id）
//
// 为什么不含"浏览"：浏览是被动行为，一个经纪人刷了几页列表
// 不代表他在用这个平台做生意。把浏览算进去，活跃数会接近
// 打开过 App 的人数，那个数字已经由"浏览次数"反映了。
//
// 为什么不含"登录"：登录连业务动作都不是，而且小程序会自动续期登录态，
// 算进去等于统计"装了这个小程序的人数"。
//
// 用 UNION 去重而不是三条查询相加：同一个经纪人可能三件事都做了，
// 相加会把他算三次。
func (service *DashboardService) activeAgents(r DashboardRange) (int64, error) {
	var count int64
	err := global.GVA_DB.Raw(`
		SELECT COUNT(*) FROM (
			SELECT DISTINCT viewer_user_id AS user_id
			FROM house_contact_events
			WHERE created_at >= ? AND created_at < ? AND viewer_user_id > 0
			UNION
			SELECT DISTINCT owner AS user_id
			FROM house_resources
			WHERE created_at >= ? AND created_at < ? AND owner > 0
			  AND deleted_at IS NULL
			UNION
			SELECT DISTINCT inviter_user_id AS user_id
			FROM house_landlord_invites
			WHERE created_at >= ? AND created_at < ? AND inviter_user_id > 0
		) AS active_users
	`, r.Start, r.End, r.Start, r.End, r.Start, r.End).Scan(&count).Error
	return count, err
}

// newResources 新增房源：区间内创建的房源数。
//
// 口径是"去重房源数"而不是"创建事件数"（规格允许二选一但要求固定）。
// 选去重房源的理由是它能直接回答运营的问题："这个月平台多了多少房源"。
// 创建事件数会把同一套房源的反复编辑算进去，那个数字没有业务含义。
//
// 不排除房东直租房源：它们也是平台新增的房源。
// 要分开看的话应该加一个按来源分组的指标，而不是在总数里排除一半。
func (service *DashboardService) newResources(r DashboardRange) (int64, error) {
	var count int64
	err := global.GVA_DB.Model(&house.Resource{}).
		Where("created_at >= ? AND created_at < ?", r.Start, r.End).
		Count(&count).Error
	return count, err
}

// views 浏览次数：按访问事件统计。
//
// 读 visit_daily 的 view 列求和而不是数行数：
// 这张表一行是"某用户某天对某房源的一次访问记录"，
// 而 view 列存的是次数。数行数会把"一个人看了 10 次"算成 1。
func (service *DashboardService) views(r DashboardRange) (int64, error) {
	var total *int64
	err := global.GVA_DB.Table("visit_daily").
		Where("date >= ? AND date < ?", r.Start, r.End).
		Select("COALESCE(SUM(view), 0)").
		Scan(&total).Error
	if err != nil {
		return 0, err
	}
	if total == nil {
		return 0, nil
	}
	return *total, nil
}

// contactClicks 联系方式点击次数。
//
// "重复 24 小时事件不重复计数"这一点由数据本身保证，不需要在查询里处理：
// 命中去重时 ContactQuotaService.Consume 根本不写 ContactEvent
// （见那个方法里的注释）。所以表里每一行 reveal 都对应一次真实扣次。
//
// 这里仍然显式过滤 event_type：这张表还存 call 类型的事件
// （实际拨打），把它算进"联系方式点击"会让同一次授权被计两次——
// 用户查看了电话（reveal）然后点了拨打（call）。
func (service *DashboardService) contactClicks(r DashboardRange) (int64, error) {
	var count int64
	err := global.GVA_DB.Model(&house.ContactEvent{}).
		Where("created_at >= ? AND created_at < ?", r.Start, r.End).
		Where("event_type = ?", house.ContactEventReveal).
		Count(&count).Error
	return count, err
}

func (service *DashboardService) invitesSent(r DashboardRange) (int64, error) {
	var count int64
	err := global.GVA_DB.Model(&house.LandlordInvite{}).
		Where("created_at >= ? AND created_at < ?", r.Start, r.End).
		Count(&count).Error
	return count, err
}

// invitesAuthorized 已授权邀约数。
//
// 按 authorized_at 而不是 created_at 筛：授权可能发生在创建的第二天
// （邀约有 48 小时有效期）。按创建时间筛会把"昨天发出、今天授权的"
// 算进昨天，而运营要看的是"今天成了几单"。
func (service *DashboardService) invitesAuthorized(r DashboardRange) (int64, error) {
	var count int64
	err := global.GVA_DB.Model(&house.LandlordInvite{}).
		Where("authorized_at IS NOT NULL").
		Where("authorized_at >= ? AND authorized_at < ?", r.Start, r.End).
		Count(&count).Error
	return count, err
}

// invitesExpired 已过期邀约数（R-25）。
//
// 只算 status=expired。角色冲突导致的 failed 不计入——
// 这是 R-25 的明确要求，也是这两个状态必须分开存的原因：
// 合并成一个状态之后，这个数字就永久算不对了。
//
// 按 expires_at 筛而不是 updated_at：定时任务可能延迟几分钟才把
// 邀约置为过期，用 updated_at 会让跨零点的那批邀约落进第二天。
// expires_at 是创建时就定好的，不受任务执行时刻影响。
func (service *DashboardService) invitesExpired(r DashboardRange) (int64, error) {
	var count int64
	err := global.GVA_DB.Model(&house.LandlordInvite{}).
		Where("status = ?", house.InviteStatusExpired).
		Where("expires_at >= ? AND expires_at < ?", r.Start, r.End).
		Count(&count).Error
	return count, err
}

// activeMemberships 当前有效会员数。
//
// 和区间无关——规格原文是"统计时刻处于 active 的会员"，是个快照。
//
// 同时判断 status 和 expires_at，不只看 status：
// status 的翻转靠定时任务（ExpireMemberships），任务挂掉或者
// 还没跑到的时候，表里会有"status=active 但已经过期"的行。
// 只看 status 会把这些算成有效会员，数字比实际偏高。
func (service *DashboardService) activeMemberships() (int64, error) {
	now := time.Now()
	var count int64
	err := global.GVA_DB.Model(&membership.MembershipUserLevelPackage{}).
		Where("status = ?", membership.MembershipActive).
		Where("expires_at IS NULL OR expires_at > ?", now).
		Count(&count).Error
	return count, err
}

// payments 收款笔数和金额（R-26）。
//
// 只汇总有效记录，作废的排除。按 payment_date 而不是 created_at：
// 运营可能隔几天才补录收款，而 R-26 要的是实际收款日的口径。
//
// 金额单位是分，返回整数。不在这里转成元——转换要除以 100，
// 服务端返回浮点数会让前端拿到 19.799999999999997 这种值。
func (service *DashboardService) payments(r DashboardRange) (int64, int64, error) {
	var count int64
	err := global.GVA_DB.Model(&membership.OfflinePayment{}).
		Where("status = ?", membership.PaymentActive).
		Where("payment_date >= ? AND payment_date < ?", r.Start, r.End).
		Count(&count).Error
	if err != nil {
		return 0, 0, err
	}

	var amount *int64
	err = global.GVA_DB.Model(&membership.OfflinePayment{}).
		Where("status = ?", membership.PaymentActive).
		Where("payment_date >= ? AND payment_date < ?", r.Start, r.End).
		Select("COALESCE(SUM(amount), 0)").
		Scan(&amount).Error
	if err != nil {
		return 0, 0, err
	}
	if amount == nil {
		return count, 0, nil
	}
	return count, *amount, nil
}
