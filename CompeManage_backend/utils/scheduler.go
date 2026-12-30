package utils

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"context"
	"log"
	"sync"
	"time"
)

const RegistrationWindowConfigured = "YEAR(reg_start_time) > 1970 AND YEAR(reg_end_time) > 1970 AND reg_start_time <= reg_end_time"
const RegistrationWindowOpen = RegistrationWindowConfigured + " AND reg_start_time <= ? AND reg_end_time >= ?"

const CompetitionWindowConfigured = "YEAR(comp_start_time) > 1970 AND YEAR(comp_end_time) > 1970 AND comp_start_time <= comp_end_time"
const CompetitionWindowOngoing = CompetitionWindowConfigured + " AND comp_start_time <= ? AND comp_end_time >= ?"

func CompetitionStatusAt(detail models.CompDetail, now time.Time) int8 {
	if detail.CompStartTime.Year() <= 1970 || detail.CompEndTime.Year() <= 1970 || now.Before(detail.CompStartTime) {
		return 0
	}
	if now.After(detail.CompEndTime) {
		return 2
	}
	return 1
}

func StartCompStatusScheduler(interval time.Duration, onChange ...func(context.Context)) (stop func()) {
	stopCh := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		updateExpiredComps(onChange...)

		for {
			select {
			case <-ticker.C:
				updateExpiredComps(onChange...)
			case <-stopCh:
				return
			}
		}
	}()
	var once sync.Once
	// stop 会等待协程完全退出，保证调用方在停机/测试清理前没有残留读写
	return func() {
		once.Do(func() {
			close(stopCh)
			<-done
		})
	}
}

func updateExpiredComps(onChange ...func(context.Context)) {
	ctx := database.WithCacheEvents(context.Background())
	db := database.DB.WithContext(ctx)
	changed := false
	defer func() {
		if changed {
			for _, notify := range onChange {
				notify(ctx)
			}
		}
	}()
	now := time.Now()

	// 1) 未开始 -> 进行中：使用保存时确定的完整赛事时段。
	var startedIDs []uint
	err := db.Model(&models.CompDetail{}).
		Where(CompetitionWindowOngoing, now, now).
		Pluck("comp_id", &startedIDs).Error
	if err != nil {
		log.Printf("[Scheduler] 查询可开始竞赛失败: %v", err)
		return
	}

	if len(startedIDs) > 0 {
		startResult := db.Model(&models.CompDirectory{}).
			Where("id IN ? AND status = 0", startedIDs).
			Update("status", 1)

		if startResult.Error != nil {
			log.Printf("[Scheduler] 更新竞赛状态 0->1 失败: %v", startResult.Error)
			return
		}
		if startResult.RowsAffected > 0 {
			changed = true
			log.Printf("[Scheduler] 已将 %d 个竞赛状态更新为进行中", startResult.RowsAffected)
		}
	}

	// 2) 赛事时段已过期，包括两次调度之间已经开始并结束的赛事。
	var expiredIDs []uint
	err = db.Model(&models.CompDetail{}).
		Where(CompetitionWindowConfigured+" AND comp_end_time < ?", now).
		Pluck("comp_id", &expiredIDs).Error
	if err != nil {
		log.Printf("[Scheduler] 查询过期竞赛失败: %v", err)
		return
	}

	if len(expiredIDs) > 0 {
		endResult := db.Model(&models.CompDirectory{}).
			Where("id IN ? AND status IN (0, 1)", expiredIDs).
			Update("status", 2)

		if endResult.Error != nil {
			log.Printf("[Scheduler] 更新竞赛状态 1->2 失败: %v", endResult.Error)
			return
		}
		if endResult.RowsAffected > 0 {
			changed = true
			log.Printf("[Scheduler] 已将 %d 个竞赛状态更新为已结束", endResult.RowsAffected)
		}
	}
}
