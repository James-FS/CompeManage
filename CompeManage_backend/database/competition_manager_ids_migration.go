package database

import "gorm.io/gorm"

// BackfillCompetitionManagerIDs copies the historical single manager into the new JSON array.
// The legacy manager_id column remains synchronized with the first ID for older clients.
func BackfillCompetitionManagerIDs(db *gorm.DB) error {
	if err := db.Exec(`UPDATE comp_directories
		SET manager_ids = JSON_ARRAY(manager_id)
		WHERE manager_id > 0
		  AND (manager_ids IS NULL OR JSON_TYPE(manager_ids) <> 'ARRAY' OR JSON_LENGTH(manager_ids) = 0)`).Error; err != nil {
		return err
	}
	return db.Exec(`UPDATE comp_directories
		SET manager_ids = JSON_ARRAY()
		WHERE manager_ids IS NULL OR JSON_TYPE(manager_ids) <> 'ARRAY'`).Error
}
