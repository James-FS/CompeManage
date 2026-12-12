package middleware

import (
	"CompeManage_backend/logger"
	"CompeManage_backend/models"
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func StartCacheInvalidationWorker(db *gorm.DB, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		failing := false
		for {
			err := publishPendingCacheInvalidations(ctx, db)
			if err != nil && !failing && ctx.Err() == nil {
				logger.Error("缓存失效队列暂未发布，稍后重试", "error", err)
			}
			failing = err != nil
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}

func publishPendingCacheInvalidations(ctx context.Context, db *gorm.DB) error {
	return publishCacheEvents(ctx, db, nil, nil)
}

func publishCacheEvents(ctx context.Context, db *gorm.DB, eventIDs []uint64, direct []string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var events []models.CacheInvalidationEvent
		lock := clause.Locking{Strength: "UPDATE"}
		query := tx.Order("id")
		if len(eventIDs) > 0 {
			// 同步路径等待已领取这些事件的后台事务提交，避免重复发布。
			query = query.Where("id IN ?", eventIDs)
		} else {
			lock.Options = "SKIP LOCKED"
			query = query.Limit(256)
		}
		if err := query.Clauses(lock).Find(&events).Error; err != nil {
			return err
		}
		if len(events) == 0 {
			return rotateCacheVersions(ctx, direct)
		}
		ids := make([]uint64, 0, len(events))
		namespaces := make(map[string]bool)
		for _, event := range events {
			ids = append(ids, event.ID)
			namespaces[event.Namespace] = true
		}
		keys := direct
		for namespace := range namespaces {
			keys = append(keys, namespace)
		}
		if err := rotateCacheVersions(ctx, keys); err != nil {
			cacheStats.Add("outbox_publish_error", 1)
			return err
		}
		if err := tx.Delete(&models.CacheInvalidationEvent{}, ids).Error; err != nil {
			return err
		}
		return nil
	})
}
