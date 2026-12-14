package database

import (
	"CompeManage_backend/models"
	"fmt"
	"time"
)

func (seed *permissionSeed) applyCollegeAdvisorDefaults() {
	if seed.err != nil {
		return
	}
	const name = "20261202_college_advisor_award_defaults"
	var marker models.PermissionDefaultsMigration
	result := seed.db.Where("name = ?", name).Limit(1).Find(&marker)
	if result.Error != nil || result.RowsAffected > 0 {
		seed.err = result.Error
		return
	}
	for _, code := range []string{"award:advisor:list", "award:advisor:update"} {
		p, ok := seed.permissions[code]
		if !ok {
			seed.err = fmt.Errorf("缺少指导获奖权限 %s", code)
			return
		}
		seed.grant(seed.roles["college_admin"], p.ID)
	}
	seed.err = seed.db.Create(&models.PermissionDefaultsMigration{Name: name, AppliedAt: time.Now()}).Error
}
