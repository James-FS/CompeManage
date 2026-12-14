package database

import (
	"fmt"
	"slices"

	"CompeManage_backend/models"
	"gorm.io/gorm"
)

// PrepareAwardTracks runs after AutoMigrate. It preserves historic award and
// member rows while retiring the superseded competition/project uniqueness rule.
func PrepareAwardTracks(db *gorm.DB) error {
	if err := dropLegacyAwardIndex(db); err != nil {
		return err
	}
	return backfillAwardTrackFlags(db)
}

func dropLegacyAwardIndex(db *gorm.DB) error {
	const legacyIndex = "idx_award_project"
	indexes, err := db.Migrator().GetIndexes(&models.Award{})
	if err != nil {
		return fmt.Errorf("检查获奖索引: %w", err)
	}
	for _, index := range indexes {
		if index.Name() != legacyIndex {
			continue
		}
		unique, _ := index.Unique()
		if !unique {
			break
		}
		columns := index.Columns()
		if len(columns) != 2 || !slices.Contains(columns, "comp_id") ||
			(!slices.Contains(columns, "project_key") && !slices.Contains(columns, "project_name")) {
			return fmt.Errorf("%s 的列为 %v，与旧获奖唯一索引定义不符，请核对数据库结构", legacyIndex, columns)
		}
		if err := db.Migrator().DropIndex(&models.Award{}, legacyIndex); err != nil {
			return fmt.Errorf("删除旧获奖唯一索引 %s: %w", legacyIndex, err)
		}
		break
	}

	return nil
}

func backfillAwardTrackFlags(db *gorm.DB) error {
	return db.Exec(`UPDATE comp_directories cd SET cd.award_tracks_enabled = TRUE
		WHERE cd.award_tracks_enabled = FALSE AND cd.delete_time IS NULL
		AND EXISTS (SELECT 1 FROM awards a WHERE a.comp_id = cd.id AND a.delete_time IS NULL AND TRIM(a.track) <> '')`).Error
}
