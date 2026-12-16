package task

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	popupService "github.com/flipped-aurora/gin-vue-admin/server/service/popup"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// PopupCleanup 清理超出保留期的弹窗展示记录（规格 §9 的 PopupCleanup 任务）。
//
// 为什么需要这个任务：展示记录是「每个用户每次打开首页一条」。
// 日活一万就是每天一万行，一年三百多万行。而这张表唯一的用途是
// 「这个用户看过这个版本几次」——老版本的记录永远不会再被查到。
//
// popupDeliveryRetainDays 保留天数。
//
// 90 天不是随便取的：运营要看弹窗的展示和关闭数据来判断内容效果，
// 而一次弹窗投放周期通常是几周。留 90 天能覆盖「上个季度那个弹窗
// 效果怎么样」这类回溯，再往前就没人看了。
//
// 当前启用版本的记录不受这个期限约束（服务层保证）——
// 删掉之后用户的已看次数归零，已经看够次数的人会重新看到同一个弹窗。
const popupDeliveryRetainDays = 90

func PopupCleanup(db *gorm.DB) error {
	ad := popupService.AdService{}

	removed, err := ad.CleanupDeliveries(popupDeliveryRetainDays)
	if err != nil {
		global.GVA_LOG.Error("清理弹窗展示记录失败", zap.Error(err))
		return err
	}
	if removed > 0 {
		global.GVA_LOG.Info("已清理弹窗展示记录",
			zap.Int64("removed", removed),
			zap.Int("retainDays", popupDeliveryRetainDays))
	}
	return nil
}
