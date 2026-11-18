package task

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ResourceExpiry 到期房源自动下架（R-01）。
//
// 任务本身不写任何 SQL，全部委托给 service 层——定时任务和接口走同一套
// 状态变更逻辑，避免两边口径不一致。
//
// 参数 db 保留是为了和 task 包其他任务签名一致，实际未使用：
// service 层直接用 global.GVA_DB。
func ResourceExpiry(db *gorm.DB) error {
	service := houseService.ResourceExpiryService{}
	count, err := service.ExpireOverdueResources()
	if err != nil {
		global.GVA_LOG.Error("到期房源下架任务失败", zap.Error(err))
		return err
	}
	if count > 0 {
		global.GVA_LOG.Info("到期房源已自动下架", zap.Int64("count", count))
	}
	return nil
}
