package task

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// IndexSyncRetry 重试搜索索引同步的补偿队列（规格 §10.1）。
//
// 队列只在同步失败时才有记录，所以绝大多数轮次是空跑一次查询就返回。
// 这是刻意的：成功是绝对多数路径，每次保存都先入队会让这张表的
// 写入量和房源保存量相同，而其中 99% 的行在几毫秒后就变成垃圾。
//
// indexRetryBatchSize 单轮处理条数。
// 有上限是因为 Zinc 整体不可用时队列可能堆积几千条，
// 一轮全部重试会把任务卡住几分钟，而且对刚恢复的 Zinc 是一波尖峰。
const indexRetryBatchSize = 100

func IndexSyncRetry(db *gorm.DB) error {
	indexSync := houseService.IndexSyncService{}

	succeeded, failed, err := indexSync.RetryPending(indexRetryBatchSize)
	if err != nil {
		global.GVA_LOG.Error("索引同步重试失败", zap.Error(err))
		return err
	}
	if succeeded > 0 || failed > 0 {
		global.GVA_LOG.Info("索引同步补偿完成",
			zap.Int("succeeded", succeeded),
			zap.Int("failed", failed))
	}
	return nil
}
