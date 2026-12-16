package house

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/search"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 搜索索引同步的补偿队列（规格 §10.1）。
//
// 这个服务只做两件事：同步失败时入队，定时任务来取待办重试。
// 它不负责"第一次同步"——那仍然由各个业务路径在改完数据后直接调 Zinc，
// 因为绝大多数情况下同步是成功的，走队列会让每次保存都多等一轮任务周期，
// 用户保存完立刻搜索会搜不到自己的房源。

type IndexSyncService struct{}

// EnqueueTx persists an index update together with the originating change.
func (service *IndexSyncService) EnqueueTx(tx *gorm.DB, resourceID uint) error {
	if tx == nil || resourceID == 0 {
		return errors.New("缺少索引同步事务或房源")
	}
	now := time.Now()
	record := search.ResourceIndexSync{ResourceID: resourceID, Action: search.IndexActionUpsert, Status: search.IndexSyncPending, Generation: 1, NextAttemptAt: now}
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "resource_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"action": search.IndexActionUpsert, "status": search.IndexSyncPending,
			"last_error": "", "last_attempt_at": nil, "next_attempt_at": now,
			"attempt_count": 0, "generation": gorm.Expr("generation + 1"),
		}),
	}).Create(&record).Error
}

// indexSyncMaxAttempts 最大重试次数。
//
// 超过就标记 abandoned 不再重试。有上限是必须的：
// 一条永远失败的记录（房源数据本身让 Zinc 拒绝）会每轮都占用任务配额，
// 把后面本来能成功的记录挤掉，最后变成一条坏记录拖垮整个队列。
const indexSyncMaxAttempts = 8

// indexSyncBatchSize 单轮重试条数。
const indexSyncBatchSize = 100

// Enqueue 把一次失败的同步放进补偿队列。
//
// 刻意不返回 error：调用方都是"数据已经改完、索引没同步上"的场景，
// 入队失败也没有别的办法可做，让它继续往上抛只会把一个
// 已经降级处理的问题重新变成接口错误。失败时记日志。
func (service *IndexSyncService) Enqueue(resourceID uint, action string, cause error) {
	if resourceID == 0 || global.GVA_DB == nil {
		return
	}
	if action == "" {
		action = search.IndexActionUpsert
	}

	reason := ""
	if cause != nil {
		reason = cause.Error()
		if len(reason) > 512 {
			reason = reason[:512]
		}
	}

	now := time.Now()
	record := search.ResourceIndexSync{
		ResourceID:    resourceID,
		Action:        action,
		Status:        search.IndexSyncPending,
		AttemptCount:  0,
		Generation:    1,
		LastError:     reason,
		LastAttemptAt: &now,
		NextAttemptAt: nextIndexAttemptAt(now, 0),
	}

	// ON CONFLICT 更新而不是先查再写：并发的两次失败会同时查到"没有记录"
	// 然后都插入，唯一索引会让其中一个报错，而那个错误没有意义——
	// 两次失败说的是同一件事。
	//
	// A newer change gets a new generation and its own retry budget. Workers
	// completing an older generation must not overwrite this pending request.
	err := global.GVA_DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "resource_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"action": action, "status": search.IndexSyncPending,
			"last_error": reason, "last_attempt_at": now,
			"next_attempt_at": nextIndexAttemptAt(now, 0),
			"attempt_count":   0, "generation": gorm.Expr("generation + 1"),
		}),
	}).Create(&record).Error
	if err != nil {
		global.GVA_LOG.Error("索引同步失败后入队也失败，这次同步会丢",
			zap.Uint("resourceID", resourceID),
			zap.String("action", action),
			zap.Error(err))
	}
}

// RetryPending 重试队列里到点的待办。
//
// 返回成功和失败条数。供定时任务调用。
func (service *IndexSyncService) RetryPending(limit int) (succeeded int, failed int, err error) {
	if limit <= 0 {
		limit = indexSyncBatchSize
	}
	if global.GVA_DB == nil {
		return 0, 0, nil
	}
	now := time.Now()

	var pending []search.ResourceIndexSync
	err = global.GVA_DB.
		Where("status = ?", search.IndexSyncPending).
		Where("next_attempt_at <= ?", now).
		Order("next_attempt_at asc, id asc").
		Limit(limit).
		Find(&pending).Error
	if err != nil {
		return 0, 0, err
	}

	resourceService := ResourceService{}
	for _, item := range pending {
		// 条件更新抢占这条待办：多实例部署时两个实例可能同时取到它。
		// 带 status 和 attempt_count 条件，抢输的那个 RowsAffected 为 0 就跳过，
		// 不会对同一套房源重复同步。
		claim := global.GVA_DB.Model(&search.ResourceIndexSync{}).
			Where("id = ? AND status = ? AND attempt_count = ? AND generation = ? AND next_attempt_at <= ?",
				item.ID, search.IndexSyncPending, item.AttemptCount, item.Generation, now).
			Updates(map[string]interface{}{
				"attempt_count":   item.AttemptCount + 1,
				"last_attempt_at": now,
				"next_attempt_at": nextIndexAttemptAt(now, item.AttemptCount+1),
			})
		if claim.Error != nil {
			return succeeded, failed, claim.Error
		}
		if claim.RowsAffected == 0 {
			continue
		}

		syncErr := service.syncOne(resourceService, item)
		attempts := item.AttemptCount + 1

		if syncErr == nil {
			// 成功后保留记录（规格要求能查询同步状态），只改状态。
			result := global.GVA_DB.Model(&search.ResourceIndexSync{}).
				Where("id = ? AND status = ? AND generation = ? AND attempt_count = ?", item.ID, search.IndexSyncPending, item.Generation, attempts).
				Updates(map[string]interface{}{
					"status":     search.IndexSyncSucceeded,
					"last_error": "",
				})
			if result.Error != nil {
				return succeeded, failed, result.Error
			}
			if result.RowsAffected > 0 {
				succeeded++
			}
			continue
		}

		failed++
		status := search.IndexSyncPending
		if attempts >= indexSyncMaxAttempts {
			status = search.IndexSyncAbandoned
			global.GVA_LOG.Error("索引同步重试次数耗尽，已放弃",
				zap.Uint("resourceID", item.ResourceID),
				zap.Int("attempts", attempts),
				zap.Error(syncErr))
		}
		reason := syncErr.Error()
		if len(reason) > 512 {
			reason = reason[:512]
		}
		result := global.GVA_DB.Model(&search.ResourceIndexSync{}).
			Where("id = ? AND status = ? AND generation = ? AND attempt_count = ?", item.ID, search.IndexSyncPending, item.Generation, attempts).
			Updates(map[string]interface{}{
				"status":          status,
				"last_error":      reason,
				"next_attempt_at": nextIndexAttemptAt(now, attempts),
			})
		if result.Error != nil {
			return succeeded, failed, result.Error
		}
	}
	return succeeded, failed, nil
}

// syncOne 执行一条待办。
func (service *IndexSyncService) syncOne(resourceService ResourceService, item search.ResourceIndexSync) error {
	// Always derive the operation from the latest database state. A queued
	// delete can become stale if the resource was restored before retry.
	var resource house.Resource
	err := global.GVA_DB.Where("id = ?", item.ResourceID).First(&resource).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// 房源在排队期间被删了。改成删除索引而不是报错——
		// 如果它还留在索引里，搜索会返回一个点进去 404 的结果。
		return global.Gva_ResourceSearch.Del(context.Background(),
			strconv.Itoa(int(item.ResourceID)))
	}
	if err != nil {
		return err
	}
	return global.Gva_ResourceSearch.Add(context.Background(), *search.FromDeviceDB(&resource))
}

// nextIndexAttemptAt 按已尝试次数算下次重试时间。
//
// 退避序列：1、2、4、8…分钟，上限 30 分钟。
// 失败的主因通常是 Zinc 整体不可用，固定间隔重试既拖慢任务，
// 又会在 Zinc 恢复的那一刻给它一波几百条的尖峰。
func nextIndexAttemptAt(now time.Time, attempts int) time.Time {
	delay := time.Minute
	for i := 0; i < attempts && delay < 30*time.Minute; i++ {
		delay *= 2
	}
	if delay > 30*time.Minute {
		delay = 30 * time.Minute
	}
	return now.Add(delay)
}

// SyncStatus 查一套房源的索引同步状态（规格要求"最终必须能查询到"）。
//
// 返回 nil 表示没有失败记录——也就是同步一直是成功的。
// 这里刻意不返回"成功"记录以外的任何推断：队列只记失败，
// 查不到记录只能说明没失败过，不能证明索引里一定有这套房源。
// 要那个保证得做一次全量比对，不在本期范围。
func (service *IndexSyncService) SyncStatus(resourceID uint) (*search.ResourceIndexSync, error) {
	if resourceID == 0 || global.GVA_DB == nil {
		return nil, nil
	}
	var record search.ResourceIndexSync
	err := global.GVA_DB.Where("resource_id = ?", resourceID).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}
