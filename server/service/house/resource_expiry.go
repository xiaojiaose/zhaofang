package house

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
)

// R-01：普通房源满 N 天不更新自动下架。
//
// 起算点取「上架、编辑、刷新」三者中最新的一次，不是创建时间。
// 房东直租房源不参与过期（source_type = landlord_direct），只有业主申请
// 或后台手动下架才下架。
const (
	// ExpiryWindowParamKey 窗口天数的配置键，存在 sys_params 表。
	// 放配置而不是写死常量：产品改天数时不用改代码重新发版。
	ExpiryWindowParamKey = "house_expiry_window_days"
	// DefaultExpiryWindowDays 默认窗口天数。配置缺失或非法时用它兜底，
	// 不要在这种情况下按 0 天算——那会把全部在架房源立刻下架。
	DefaultExpiryWindowDays = 15
)

type ResourceExpiryService struct{}

// parseExpiryWindowDays 解析配置值，非法时回退默认值。
// 单独抽出来是为了能直接测——读表那层不好在单测里构造。
func parseExpiryWindowDays(raw string) int {
	days, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || days < 1 {
		return DefaultExpiryWindowDays
	}
	return days
}

// ExpiryWindowDays 读取窗口天数。
// 配置不存在、不是数字或小于 1 时回退到默认值。
func (service *ResourceExpiryService) ExpiryWindowDays() int {
	if global.GVA_DB == nil {
		return DefaultExpiryWindowDays
	}
	var param system.SysParams
	if err := global.GVA_DB.Where("`key` = ?", ExpiryWindowParamKey).First(&param).Error; err != nil {
		return DefaultExpiryWindowDays
	}
	return parseExpiryWindowDays(param.Value)
}

// CalcExpiresAt 按给定基准时间算出到期时间。
// 基准时间应当传上架、编辑、刷新三者中最新的那个。
func (service *ResourceExpiryService) CalcExpiresAt(base time.Time) time.Time {
	return base.AddDate(0, 0, service.ExpiryWindowDays())
}

// ExpireOverdueResources 把已到期的普通房源批量下架，返回本次下架的条数。
//
// 幂等性：用条件更新实现，只会命中「在架 + 经纪人来源 + 已过期」的行。
// 重复执行第二次时这些行已经是已下架状态，条件不再匹配，不会重复下架、
// 也不会重复释放推广位。
//
// 这里刻意不用事务包住全部：一次下架几千条时长事务会压住行锁，
// 而每条房源的下架彼此独立，中途失败下一轮任务会补上。
func (service *ResourceExpiryService) ExpireOverdueResources() (int64, error) {
	now := time.Now()

	// 先取出待下架的 ID，用于事后同步索引。
	// 不能先更新再查——更新完条件就不匹配了，查不回来是哪些行。
	var ids []uint
	err := global.GVA_DB.Model(&house.Resource{}).
		Scopes(house.ScopeAgentResources).
		Where("status = ?", house.ResourceStatusOnShelf).
		Where("expires_at IS NOT NULL AND expires_at <= ?", now).
		Pluck("id", &ids).Error
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}

	// 条件更新：status 再带一次，避免取 ID 和更新之间有人手工下架导致覆盖。
	result := global.GVA_DB.Model(&house.Resource{}).
		Where("id IN ?", ids).
		Where("status = ?", house.ResourceStatusOnShelf).
		Updates(map[string]interface{}{
			"status":           house.ResourceStatusOffShelf,
			"off_shelf_reason": house.OffShelfReasonExpired,
			// 到期即释放推广位，否则推广额度会被已下架房源长期占住。
			"is_promoted": false,
		})
	if result.Error != nil {
		return 0, result.Error
	}

	// R-11：到期下架和手工下架是同一个失效语义，虚拟号一样要解绑。
	// 失败不回滚：房源已经下架了，漏掉的绑定由 VirtualNumberExpiry 任务补。
	virtual := VirtualNumberService{}
	for _, id := range ids {
		if e := virtual.ReleaseByResource(nil, id, "房源到期下架"); e != nil {
			global.GVA_LOG.Error("到期下架后虚拟号解绑失败，留给定时任务重试")
		}
	}

	// 到期下架同样要释放录入槽位，否则已下架房源会一直占着额度。
	resourceAlloc := ResourceService{}
	resourceAlloc.SyncPublishAllocations(ids, membership.ReleaseReasonExpired)

	// 审计（§10.3）。批量写而不是逐条：一轮可能下架上百套房源，
	// 逐条 INSERT 会让任务耗时被审计写入主导。
	//
	// 用 Quietly 而不是挂在事务里：上面的状态更新是一条批量 SQL，
	// 已经提交了。审计失败只记日志——房源的 status 和 off_shelf_reason
	// 本身就在业务表里，审计缺一条不影响定位到期下架这件事。
	recorder := auditService.RecorderService{}
	events := make([]auditService.Event, 0, len(ids))
	for _, id := range ids {
		events = append(events, auditService.Event{
			EventType:    auditModel.EventResourceOffShelf,
			ObjectType:   auditModel.ObjectResource,
			ObjectID:     id,
			OperatorType: auditModel.OperatorSystem,
			Source:       auditModel.SourceTimer,
			BeforeState:  house.ResourceStatusOnShelf,
			AfterState:   house.ResourceStatusOffShelf,
			Reason:       house.OffShelfReasonExpired,
			ReasonText:   "满 15 天未更新自动下架",
			OccurredAt:   now,
		})
	}
	recorder.RecordBatchQuietly(events)

	// 索引同步失败不回滚数据库：房源确实已经下架了，
	// 这里只是索引滞后，下一轮任务或后续编辑会把它带上。
	resourceService := ResourceService{}
	if err := resourceService.SyncIndexByIDs(ids); err != nil {
		global.GVA_LOG.Error("到期下架后同步搜索索引失败")
		return result.RowsAffected, err
	}
	return result.RowsAffected, nil
}

// RefreshResource 刷新房源，续一个完整的过期窗口（R-01，原型 04b 的「刷新一次续 15 天」）。
// 返回新的到期时间，供前端直接展示剩余天数。
//
// 几条约束：
//   - 只有归属本人的房源能刷新，否则传别人的 ID 过来就能替别人续期。
//   - 只有在架房源能刷新。已下架的要走重新上架，那条路径本身会重算窗口。
//   - 房东直租房源不参与过期，刷新对它没有意义，明确报错而不是静默成功。
//   - 刷新不消耗任何额度，产品没有对刷新设限。
func (service *ResourceExpiryService) RefreshResource(userID, resourceID uint) (*time.Time, error) {
	var resource house.Resource
	if err := global.GVA_DB.Where("id = ?", resourceID).First(&resource).Error; err != nil {
		return nil, err
	}

	// 归属校验用 CanEditBy，和编辑房源同一套判断，避免两边标准不一致。
	if !resource.CanEditBy(userID) {
		return nil, errors.New("无权操作该房源")
	}
	if resource.Status != house.ResourceStatusOnShelf {
		return nil, errors.New("只有在架房源可以刷新，已下架房源请重新上架")
	}
	if house.IsLandlordSource(resource.SourceType) {
		return nil, errors.New("房东直租房源长期展示，无需刷新")
	}

	now := time.Now()
	expiresAt := service.CalcExpiresAt(now)
	err := global.GVA_DB.Model(&house.Resource{}).
		Where("id = ?", resourceID).
		// 带上状态条件：避免和并发的下架操作互相覆盖。
		Where("status = ?", house.ResourceStatusOnShelf).
		Updates(map[string]interface{}{
			"last_refresh_at": now,
			"expires_at":      expiresAt,
			// 刷新也算一次「更新」，同步 updated_last_at，
			// 否则后台按最后编辑时间排序时刷新过的房源不会往前走。
			"updated_last_at": now,
		}).Error
	if err != nil {
		return nil, err
	}

	// 索引里的 last_refresh_at 参与房源排序，必须同步。
	// 同步失败不返回错误：数据库已经改了，刷新本身是成功的。
	resourceService := ResourceService{}
	if err := resourceService.SyncIndexByIDs([]uint{resourceID}); err != nil {
		global.GVA_LOG.Error("刷新房源后同步搜索索引失败")
	}
	return &expiresAt, nil
}
