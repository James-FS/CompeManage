package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"slices"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// The query must include awards and the competition table under the given alias.
func applyAwardAuditScope(query *gorm.DB, scope *UserAccessScope, competitionAlias string) *gorm.DB {
	if !scope.IsCollegeAdmin() {
		return applyCompetitionScope(query, scope, competitionAlias)
	}
	return applyAwardCollegeScope(query, scope, competitionAlias, "awards", false)
}

// 学生申报按审核归属，附件中其他来源还允许院管理员导出明确指派的赛事。
func applyAwardCollegeScope(query *gorm.DB, scope *UserAccessScope, competitionAlias, awardAlias string, includeAssigned bool) *gorm.DB {
	if scope.ManagedCollegeID == nil {
		return query.Where("1 = 0")
	}
	condition := `CASE
		WHEN ` + awardAlias + `.source = 'supplement' AND COALESCE(` + competitionAlias + `.manager_id, 0) = 0 THEN EXISTS (
			SELECT 1 FROM award_members AS leader
			JOIN colleges ON colleges.name = leader.college AND colleges.is_valid = TRUE
			WHERE leader.award_id = ` + awardAlias + `.id AND leader.is_leader = TRUE
				AND leader.delete_time IS NULL AND colleges.id = ?
		)
		ELSE ` + competitionAlias + `.college_id = ?
	END`
	id := *scope.ManagedCollegeID
	if includeAssigned {
		return query.Where("("+condition+" OR ("+awardAlias+".source <> 'supplement' AND "+competitionManagerMatch(competitionAlias, "?")+"))", id, id, scope.UserID, scope.UserID)
	}
	return query.Where(condition, id, id)
}

func awardAuditQuery(db *gorm.DB) *gorm.DB {
	return db.Model(&models.Award{}).
		Joins("JOIN comp_directories ON comp_directories.id = awards.comp_id AND comp_directories.delete_time IS NULL")
}

func requireAwardAuditAccess(c *gin.Context, ids []uint) (*UserAccessScope, bool) {
	scope, ok := requestAccessScopeIfAvailable(c)
	if !ok || scope == nil {
		return scope, ok
	}
	if !scope.IsSchoolAdmin() && !scope.IsCollegeAdmin() && scope.RoleCode != "competition_manager" {
		utils.Forbidden(c, "没有获奖填报权限")
		return nil, false
	}
	uniqueIDs := slices.Clone(ids)
	slices.Sort(uniqueIDs)
	uniqueIDs = slices.Compact(uniqueIDs)

	db := database.DB.WithContext(c.Request.Context())
	query := applyAwardAuditScope(awardAuditQuery(db), scope, "comp_directories")
	var count int64
	if err := query.Where("awards.id IN ?", uniqueIDs).Count(&count).Error; err != nil {
		utils.InternalServerError(c, "查询申报审核范围失败", err)
		return nil, false
	}
	if count != int64(len(uniqueIDs)) {
		utils.Forbidden(c, "申报记录不存在或不在可审核范围")
		return nil, false
	}
	return scope, true
}

func applyAwardAuditUpdateScope(update, tx *gorm.DB, scope *UserAccessScope) *gorm.DB {
	if !scope.IsCollegeAdmin() {
		return update
	}
	competition := tx.Session(&gorm.Session{NewDB: true}).Model(&models.CompDirectory{}).
		Select("1").Where("comp_directories.id = awards.comp_id")
	return update.Where("EXISTS (?)", applyAwardAuditScope(competition, scope, "comp_directories"))
}
