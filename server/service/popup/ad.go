package popup

import (
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/popup"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 弹窗投放与配置（原型 01b，R-23）。

type AdService struct{}

// Content 弹窗内容，对应原型 01b 的 content_lines + images。
//
// 单独定义结构而不是让调用方自己拼 JSON：
// 后台保存和前端投放读的是同一份内容，两边各自手拼
// 迟早会出现字段名不一致（contentLines vs content_lines），
// 而那种错误只在运营配好弹窗、用户看到空白时才暴露。
type Content struct {
	Lines  []string `json:"lines"`
	Images []string `json:"images"`
}

// ActiveAd 投放接口返回的弹窗。
type ActiveAd struct {
	ID      uint    `json:"id"`
	Version int     `json:"version"`
	Title   string  `json:"title"`
	Content Content `json:"content"`
	// SessionID 本次展示的会话标识。
	//
	// 必须回传给前端：关闭接口要用同一个会话标识才能命中同一条展示记录。
	// 让前端自己生成也行，但那样"前端没传"和"前端传了新的"无法区分，
	// 服务端会把一次打开记成两次展示。
	SessionID string `json:"sessionId"`
	// ShownCount 这个用户已经看过这个版本几次（含本次）。
	ShownCount int `json:"shownCount"`
}

// SaveRequest 后台保存弹窗版本。
type SaveRequest struct {
	Title        string     `json:"title" binding:"required"`
	Content      Content    `json:"content"`
	Audience     string     `json:"audience"`
	MaxShowCount int        `json:"maxShowCount"`
	Enabled      bool       `json:"enabled"`
	StartsAt     *time.Time `json:"startsAt"`
	EndsAt       *time.Time `json:"endsAt"`
	OperatorID   uint       `json:"-"`
}

// Save 保存一个新的弹窗版本（R-23：发布生成版本）。
//
// 每次保存都是新版本，不改旧版本。理由见 model/popup 里 PopupAd 的注释：
// 展示次数按版本计数，改旧版本会让看过的老用户看不到新内容。
//
// 启用新版本时自动停用旧版本——同一时间只该有一个弹窗在投。
// 不自动停用的话，投放接口得在多个启用版本里挑一个，
// 而"挑哪个"没有业务上的正确答案。
func (service *AdService) Save(req SaveRequest) (*popup.PopupAd, error) {
	if req.Audience == "" {
		req.Audience = popup.AudienceAll
	}
	if !popup.IsValidAudience(req.Audience) {
		return nil, errors.New("受众取值不合法")
	}
	if req.MaxShowCount < 0 {
		return nil, errors.New("展示次数不能为负数")
	}
	if req.StartsAt != nil && req.EndsAt != nil && !req.EndsAt.After(*req.StartsAt) {
		return nil, errors.New("结束时间必须晚于开始时间")
	}

	raw, err := json.Marshal(req.Content)
	if err != nil {
		return nil, err
	}

	var created *popup.PopupAd
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 版本号在事务里算，并且对表加锁。
		//
		// 不加锁的话两个运营同时保存会算出同一个版本号，
		// 其中一个撞唯一索引失败——而他看到的是"保存失败"，
		// 不知道该重试还是内容有问题。
		var maxVersion int
		err := tx.Model(&popup.PopupAd{}).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("COALESCE(MAX(version), 0)").
			Scan(&maxVersion).Error
		if err != nil {
			return err
		}

		if req.Enabled {
			// 停用所有旧版本。带 enabled 条件只更新真正启用着的，
			// 避免把几十个历史版本全部写一遍。
			if err := tx.Model(&popup.PopupAd{}).
				Where("enabled = ?", true).
				Update("enabled", false).Error; err != nil {
				return err
			}
		}

		ad := popup.PopupAd{
			Version:      maxVersion + 1,
			Title:        req.Title,
			ContentJSON:  string(raw),
			Audience:     req.Audience,
			MaxShowCount: req.MaxShowCount,
			Enabled:      req.Enabled,
			StartsAt:     req.StartsAt,
			EndsAt:       req.EndsAt,
			OperatorID:   req.OperatorID,
		}
		if err := tx.Create(&ad).Error; err != nil {
			return err
		}
		created = &ad

		// 审计：R-22 的验收点要求"后台修改有审计"，弹窗同理——
		// 运营换了弹窗内容之后用户投诉，要能查出是谁什么时候改的。
		recorder := auditService.RecorderService{}
		return recorder.Record(tx, auditService.Event{
			EventType:    auditModel.EventPopupSaved,
			ObjectType:   auditModel.ObjectPopup,
			ObjectID:     ad.ID,
			OperatorID:   req.OperatorID,
			OperatorType: auditModel.OperatorAdmin,
			Source:       auditModel.SourceAdmin,
			AfterState:   enabledState(req.Enabled),
			ReasonText:   "保存弹窗版本 " + req.Title,
			Detail: map[string]interface{}{
				"version":      ad.Version,
				"audience":     req.Audience,
				"maxShowCount": req.MaxShowCount,
			},
		})
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// Active 取当前用户可展示的弹窗，并记录一次展示（R-23）。
//
// 返回 nil 表示没有可展示的弹窗（没配置、已停用、不在时间窗口、
// 受众不匹配，或这个用户已经看够次数）。这些情况对前端是同一回事：
// 不弹。分别返回不同错误码只会让前端写一堆等价的分支。
//
// sessionID 由前端传本次打开的标识。传空时服务端按时间生成一个，
// 那种情况下每次调用都算新会话。
func (service *AdService) Active(userID uint, identityType, sessionID string) (*ActiveAd, error) {
	if userID == 0 {
		return nil, nil
	}
	now := time.Now()

	// 取最新的启用版本。按 version 倒序而不是 id 倒序：
	// 版本号是业务语义上的"第几版"，id 只是插入顺序。
	// 正常情况下两者一致，但如果以后支持回滚到旧版本（重新启用），
	// 按 id 排就会取错。
	var ad popup.PopupAd
	err := global.GVA_DB.
		Where("enabled = ?", true).
		Order("version desc").
		First(&ad).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if !ad.IsServable(now) || !ad.MatchesAudience(identityType) {
		return nil, nil
	}

	if sessionID == "" {
		// 前端没传会话标识。用纳秒时间戳生成一个——
		// 等于"每次调用都是新会话"，弹窗会按次数上限正常计数。
		//
		// 不用随机数：时间戳能看出这条记录是服务端补的
		//（纯数字且和 shown_at 对得上），排查前端有没有传参时有用。
		sessionID = strconv.FormatInt(now.UnixNano(), 10)
	}

	// 已看次数。统计的是这个用户对这个版本的展示记录数。
	var shown int64
	err = global.GVA_DB.Model(&popup.PopupAdDelivery{}).
		Where("user_id = ? AND version = ?", userID, ad.Version).
		Count(&shown).Error
	if err != nil {
		return nil, err
	}

	// MaxShowCount 为 0 表示每次打开都展示，不做次数限制（原型 01b）。
	if ad.MaxShowCount > 0 && shown >= int64(ad.MaxShowCount) {
		return nil, nil
	}

	// 记录本次展示。ON CONFLICT DO NOTHING 保证同一会话重复调用
	// 不会被计成多次展示——前端在一次打开里重复请求是常见的
	//（路由重渲染、用户下拉刷新），每次都计数会让 max_show_count=1
	// 的弹窗只能显示半秒。
	delivery := popup.PopupAdDelivery{
		PopupID:      ad.ID,
		Version:      ad.Version,
		UserID:       userID,
		IdentityType: identityType,
		SessionID:    sessionID,
		ShownAt:      now,
	}
	err = global.GVA_DB.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&delivery).Error
	if err != nil {
		return nil, err
	}

	var content Content
	if ad.ContentJSON != "" {
		// 解析失败不拦住投放：内容坏了弹窗显示空白总比不弹好——
		// 不弹的话运营会以为配置没生效，去反复重新保存。
		_ = json.Unmarshal([]byte(ad.ContentJSON), &content)
	}

	return &ActiveAd{
		ID:         ad.ID,
		Version:    ad.Version,
		Title:      ad.Title,
		Content:    content,
		SessionID:  sessionID,
		ShownCount: int(shown) + 1,
	}, nil
}

// Close 记录用户关闭弹窗（原型 01b：点关闭或"我知道了"后本次打开不再展示）。
//
// 幂等：重复调用只更新时间，不报错。前端可能在关闭动画里重复触发。
func (service *AdService) Close(userID uint, version int, sessionID string) error {
	if userID == 0 {
		return errors.New("请先登录")
	}
	if sessionID == "" {
		return errors.New("缺少会话标识")
	}

	now := time.Now()
	// 带 closed_at IS NULL 条件：只记第一次关闭的时间。
	// 不带的话用户每次重复触发都会刷新时间，
	// "弹窗被看了多久"就算不出来了。
	return global.GVA_DB.Model(&popup.PopupAdDelivery{}).
		Where("user_id = ? AND version = ? AND session_id = ?",
			userID, version, sessionID).
		Where("closed_at IS NULL").
		Update("closed_at", now).Error
}

// List 后台列出弹窗版本。
func (service *AdService) List(page, pageSize int) ([]popup.PopupAd, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	db := global.GVA_DB.Model(&popup.PopupAd{})
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []popup.PopupAd
	err := db.Order("version desc").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&list).Error
	return list, total, err
}

// SetEnabled 启用或停用某个版本。
//
// 启用时同样要停掉其他版本，理由同 Save。
func (service *AdService) SetEnabled(adID uint, enabled bool, operatorID uint) error {
	if adID == 0 {
		return errors.New("请指定弹窗")
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var ad popup.PopupAd
		if err := tx.Where("id = ?", adID).First(&ad).Error; err != nil {
			return err
		}
		if ad.Enabled == enabled {
			// 状态没变，不写审计——否则运营重复点一下按钮
			// 就会在审计里留一条看不出变化的记录。
			return nil
		}

		if enabled {
			if err := tx.Model(&popup.PopupAd{}).
				Where("enabled = ? AND id <> ?", true, adID).
				Update("enabled", false).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&popup.PopupAd{}).
			Where("id = ?", adID).
			Update("enabled", enabled).Error; err != nil {
			return err
		}

		recorder := auditService.RecorderService{}
		return recorder.Record(tx, auditService.Event{
			EventType:    auditModel.EventPopupSaved,
			ObjectType:   auditModel.ObjectPopup,
			ObjectID:     adID,
			OperatorID:   operatorID,
			OperatorType: auditModel.OperatorAdmin,
			Source:       auditModel.SourceAdmin,
			BeforeState:  enabledState(ad.Enabled),
			AfterState:   enabledState(enabled),
			ReasonText:   "切换弹窗启用状态",
			Detail:       map[string]interface{}{"version": ad.Version},
		})
	})
}

// CleanupDeliveries 清理超出保留期的展示记录（规格 §9 的 PopupCleanup 任务）。
//
// 为什么需要清理：展示记录是每个用户每次打开首页一条，
// 日活一万的话每天就是一万行，一年三百多万行。而这张表的唯一用途是
// "这个用户看过这个版本几次"，老版本的记录永远不会再被查。
//
// 按版本保留而不是只按时间：当前启用版本的记录不能删——
// 删了之后看过次数归零，已经看够次数的用户会重新看到同一个弹窗。
func (service *AdService) CleanupDeliveries(retainDays int) (int64, error) {
	if retainDays <= 0 {
		retainDays = 90
	}
	cutoff := time.Now().AddDate(0, 0, -retainDays)

	// 当前启用的版本号，这些记录无论多老都保留。
	var activeVersions []int
	err := global.GVA_DB.Model(&popup.PopupAd{}).
		Where("enabled = ?", true).
		Pluck("version", &activeVersions).Error
	if err != nil {
		return 0, err
	}

	db := global.GVA_DB.Where("shown_at < ?", cutoff)
	if len(activeVersions) > 0 {
		db = db.Where("version NOT IN ?", activeVersions)
	}
	result := db.Delete(&popup.PopupAdDelivery{})
	return result.RowsAffected, result.Error
}

func enabledState(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}
