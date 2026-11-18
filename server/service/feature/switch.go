package feature

import (
	"errors"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/feature"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 功能开关服务（R-22）。
//
// 规格要求三件事：所有写入口统一检查、关闭只拒绝新动作不删历史、
// 缓存带失效机制。前两条靠调用方，第三条在这里。

type SwitchService struct{}

// switchCacheTTL 缓存有效期。
//
// 为什么需要缓存：开关判断在写入口上，每次创建邀约、开通推广都要查一次。
// 不缓存的话每个写请求多一次 DB 往返，而开关的值几个月才改一次。
//
// 为什么 TTL 只有 30 秒：这是多实例部署下的陈旧上限。
// 本进程改开关会立即清掉本进程的缓存，但清不掉其他实例的——
// 没有消息总线。所以运营关掉一个功能后，最坏情况下另一个实例
// 还会放行 30 秒。
//
// 30 秒是在"每个写请求都查库"和"运营关停功能要等多久生效"之间取的。
// 要做到立即生效得引入 Redis 发布订阅或者让开关判断不走缓存，
// 前者本期没有这个基础设施，后者放弃了缓存的全部意义。
const switchCacheTTL = 30 * time.Second

// switchCache 开关缓存。
//
// 包级变量而不是 SwitchService 的字段：这个服务在各处都是
// SwitchService{} 现场构造的（和这个项目里其他服务一致），
// 字段级缓存等于每次构造都是空缓存，缓存完全不起作用。
var switchCache = struct {
	sync.RWMutex
	values   map[string]bool
	loadedAt time.Time
}{values: map[string]bool{}}

// IsEnabled 某个功能是否开启。
//
// 查不到记录时返回该键的默认值（见 model/feature 的 defaults）。
// 这一点很要紧：AutoMigrate 只建表不插数据，发版那一刻表是空的。
// 如果缺失一律按关闭处理，邀约、直租、推广会在升级瞬间全部停摆。
//
// 读库失败同样返回默认值，不返回 error。
// 理由是调用方都在写入口上，拿到 error 只能选择拒绝请求——
// 那等于数据库抖一下就把整个功能关停了，比用默认值放行更糟。
func (service *SwitchService) IsEnabled(key string) bool {
	if value, ok := readSwitchCache(key); ok {
		return value
	}

	values, err := service.loadAll()
	if err != nil {
		global.GVA_LOG.Error("读取功能开关失败，按默认值处理",
			zap.String("key", key),
			zap.Bool("default", feature.DefaultEnabled(key)),
			zap.Error(err))
		return feature.DefaultEnabled(key)
	}

	if value, ok := values[key]; ok {
		return value
	}
	return feature.DefaultEnabled(key)
}

// EnsureEnabled 开关关闭时返回可读错误，供写入口直接返回给用户。
//
// 单独提供这个方法而不是让调用方自己拼错误文案：
// 同一个开关在多处判断，各处文案不一致会让用户在不同入口
// 看到不同说法，客服没法判断是同一个原因。
func (service *SwitchService) EnsureEnabled(key string) error {
	if service.IsEnabled(key) {
		return nil
	}
	// 文案不提"开关"这个词——用户不需要知道后台有个开关，
	// 他需要知道的是这个功能现在不可用。
	return errors.New("该功能暂未开放，请稍后再试")
}

// List 列出全部开关，缺失的用默认值补齐。
//
// 补齐而不是只返回数据库里有的行：后台页面要展示全部开关，
// 只返回已有行的话，从来没改过的开关不会出现在列表里，
// 运营会以为这个功能没有开关可控。
func (service *SwitchService) List() ([]feature.FeatureSwitch, error) {
	var stored []feature.FeatureSwitch
	if global.GVA_DB != nil {
		if err := global.GVA_DB.Find(&stored).Error; err != nil {
			return nil, err
		}
	}

	byKey := make(map[string]feature.FeatureSwitch, len(stored))
	for _, item := range stored {
		byKey[item.Key] = item
	}

	result := feature.AllDefaults()
	for i := range result {
		if existing, ok := byKey[result[i].Key]; ok {
			result[i] = existing
		}
	}
	return result, nil
}

// SetEnabled 改开关状态。
//
// R-22 的验收点要求"后台修改有审计"，所以状态变更和审计写在同一个事务里。
func (service *SwitchService) SetEnabled(key string, enabled bool, operatorID uint) error {
	if !feature.IsKnownKey(key) {
		// 拒绝未声明的键。允许任意键会让开关表积累一堆
		// 没有任何代码读的行，而运营会以为它们有效果。
		return errors.New("未知的功能开关：" + key)
	}
	if global.GVA_DB == nil {
		return errors.New("数据库未初始化")
	}

	now := time.Now()
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 先读当前状态，用于审计的前值和"没变化就不写"判断。
		var current feature.FeatureSwitch
		err := tx.Where("`key` = ?", key).First(&current).Error
		exists := err == nil
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		before := feature.DefaultEnabled(key)
		if exists {
			before = current.Enabled
		}
		if exists && before == enabled {
			// 状态没变。不写审计——否则运营重复点一下按钮
			// 就会留一条看不出变化的记录。
			return nil
		}

		// Upsert：开关行可能还不存在（表是空的，一直在用默认值）。
		// 先查再决定 Insert 还是 Update 会在并发下双写，
		// 撞唯一索引报一个没有意义的错。
		defaultsByKey := map[string]feature.FeatureSwitch{}
		for _, item := range feature.AllDefaults() {
			defaultsByKey[item.Key] = item
		}
		record := defaultsByKey[key]
		record.Enabled = enabled
		record.OperatorID = operatorID
		record.ChangedAt = now

		err = tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "key"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"enabled", "operator_id", "changed_at",
			}),
		}).Create(&record).Error
		if err != nil {
			return err
		}

		recorder := auditService.RecorderService{}
		return recorder.Record(tx, auditService.Event{
			EventType:    auditModel.EventFeatureToggled,
			ObjectType:   auditModel.ObjectFeature,
			ObjectID:     record.ID,
			OperatorID:   operatorID,
			OperatorType: auditModel.OperatorAdmin,
			Source:       auditModel.SourceAdmin,
			BeforeState:  switchState(before),
			AfterState:   switchState(enabled),
			ReasonText:   "修改功能开关 " + record.Name,
			Detail:       map[string]interface{}{"key": key},
			OccurredAt:   now,
		})
	})
	if err != nil {
		return err
	}

	// 清本进程缓存，让改动立即生效。
	// 其他实例要等 TTL 过期——见 switchCacheTTL 的注释。
	InvalidateCache()
	return nil
}

// Seed 写入缺失的开关行，已存在的不动。
//
// 启动时调用。只插不改是必须的：运营关掉的开关不能被下次重启
// 用默认值覆盖回开启——那会让一个被刻意关停的功能自己重新上线。
func (service *SwitchService) Seed() {
	if global.GVA_DB == nil {
		return
	}
	for _, item := range feature.AllDefaults() {
		record := item
		// DoNothing：键已存在就跳过，不碰 enabled。
		err := global.GVA_DB.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoNothing: true,
		}).Create(&record).Error
		if err != nil {
			global.GVA_LOG.Error("写入功能开关默认配置失败",
				zap.String("key", item.Key), zap.Error(err))
		}
	}
	InvalidateCache()
}

// InvalidateCache 清空开关缓存。
func InvalidateCache() {
	switchCache.Lock()
	switchCache.values = map[string]bool{}
	switchCache.loadedAt = time.Time{}
	switchCache.Unlock()
}

// readSwitchCache 读缓存。第二个返回值表示缓存是否有效。
func readSwitchCache(key string) (bool, bool) {
	switchCache.RLock()
	defer switchCache.RUnlock()

	if switchCache.loadedAt.IsZero() ||
		time.Since(switchCache.loadedAt) > switchCacheTTL {
		return false, false
	}
	value, ok := switchCache.values[key]
	return value, ok
}

// loadAll 从库里读全部开关并刷新缓存。
//
// 一次读全部而不是按 key 单读：开关总数是个位数，一次读完和读一行
// 的代价几乎一样，而缓存里有全部键之后，后续判断全部命中缓存。
// 按 key 单读的话，第一次判断 A 填了 A 的缓存，判断 B 还要再查一次。
func (service *SwitchService) loadAll() (map[string]bool, error) {
	if global.GVA_DB == nil {
		return map[string]bool{}, nil
	}

	var stored []feature.FeatureSwitch
	if err := global.GVA_DB.Find(&stored).Error; err != nil {
		return nil, err
	}

	values := make(map[string]bool, len(stored))
	for _, item := range stored {
		values[item.Key] = item.Enabled
	}

	switchCache.Lock()
	switchCache.values = values
	switchCache.loadedAt = time.Now()
	switchCache.Unlock()

	return values, nil
}

func switchState(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}
