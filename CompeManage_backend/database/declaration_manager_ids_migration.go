package database

import "gorm.io/gorm"

// BackfillDeclarationManagerIDs copies each historical declaration manager into
// the new JSON array while keeping manager_id as the primary compatibility field.
func BackfillDeclarationManagerIDs(db *gorm.DB) error {
	if err := db.Exec(`UPDATE comp_declarations
		SET manager_ids = JSON_ARRAY(manager_id)
		WHERE manager_id > 0
		  AND (manager_ids IS NULL OR JSON_TYPE(manager_ids) <> 'ARRAY' OR JSON_LENGTH(manager_ids) = 0)`).Error; err != nil {
		return err
	}
	return db.Exec(`UPDATE comp_declarations
		SET manager_ids = JSON_ARRAY()
		WHERE manager_ids IS NULL OR JSON_TYPE(manager_ids) <> 'ARRAY'`).Error
}
