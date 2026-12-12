package database

import (
	"CompeManage_backend/models"
	"context"

	"gorm.io/gorm"
)

type cacheEventsKey struct{}

// WithCacheEvents 记录本次写入生成的事件 ID，供提交后的同步发布与后台任务竞争同一批事件。
func WithCacheEvents(ctx context.Context) context.Context {
	return context.WithValue(ctx, cacheEventsKey{}, make(map[string][]uint64))
}

// TakeCacheEvents 只取指定范围的事件。未通过 ORM 产生事件的范围仍需直接刷新。
func TakeCacheEvents(ctx context.Context, namespaces []string) (ids []uint64, direct []string) {
	events, _ := ctx.Value(cacheEventsKey{}).(map[string][]uint64)
	for _, ns := range namespaces {
		if len(events[ns]) == 0 {
			direct = append(direct, ns)
			continue
		}
		ids = append(ids, events[ns]...)
		delete(events, ns)
	}
	return
}

var cacheNamespacesByTable = map[string][]string{
	"comp_directories":  {models.CompetitionListCache, models.DashboardCache},
	"comp_details":      {models.CompetitionListCache},
	"comp_declarations": {models.DashboardCache},
	"registers":         {models.DashboardCache},
	"awards":            {models.DashboardCache},
	"award_members":     {models.DashboardCache},
	"summaries":         {models.DashboardCache},
	"notices":           {models.NoticeListCache},
}

// InstallCacheInvalidationOutbox records ORM changes before their transaction commits.
func InstallCacheInvalidationOutbox(db *gorm.DB) error {
	const name = "compemanage:cache_invalidation_outbox"
	if err := db.Callback().Create().After("gorm:save_after_associations").
		Before("gorm:commit_or_rollback_transaction").Register(name, enqueueCacheInvalidations); err != nil {
		return err
	}
	if err := db.Callback().Update().After("gorm:save_after_associations").
		Before("gorm:commit_or_rollback_transaction").Register(name, enqueueCacheInvalidations); err != nil {
		return err
	}
	return db.Callback().Delete().After("gorm:after_delete").
		Before("gorm:commit_or_rollback_transaction").Register(name, enqueueCacheInvalidations)
}

func enqueueCacheInvalidations(tx *gorm.DB) {
	namespaces := cacheNamespacesByTable[tx.Statement.Table]
	if tx.Error != nil || tx.RowsAffected == 0 || len(namespaces) == 0 {
		return
	}
	events := make([]models.CacheInvalidationEvent, 0, len(namespaces))
	for _, namespace := range namespaces {
		events = append(events, models.CacheInvalidationEvent{Namespace: namespace})
	}
	if err := tx.Session(&gorm.Session{NewDB: true, SkipHooks: true}).Create(&events).Error; err != nil {
		tx.AddError(err)
		return
	}
	if tracked, ok := tx.Statement.Context.Value(cacheEventsKey{}).(map[string][]uint64); ok {
		for _, event := range events {
			tracked[event.Namespace] = append(tracked[event.Namespace], event.ID)
		}
	}
}
