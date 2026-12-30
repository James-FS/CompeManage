package controllers

import (
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 新记录取实际类别和等级，历史记录使用已保存的合并等级。
const awardLevelSQL = `CASE WHEN TRIM(award_category) <> '' AND TRIM(award_name) <> ''
	THEN CONCAT(TRIM(award_category), TRIM(award_name))
	ELSE COALESCE(NULLIF(TRIM(award_level), ''), CONCAT_WS('', award_category, award_name)) END`

// 以完整成员集合识别重复记录。JSON 对象的键由 MySQL 排序，避免依赖成员录入顺序
// 或 GROUP_CONCAT 的长度上限。无成员的历史奖项无法确认是同一队，按记录分别计数。
func countedAwardIDs(db *gorm.DB, year string) *gorm.DB {
	q := db.Session(&gorm.Session{NewDB: true}).Table("awards src").
		Select("MIN(src.id)").
		Joins(`LEFT JOIN (
			SELECT award_id, SHA2(CAST(JSON_OBJECTAGG(student_id, 1) AS CHAR), 256) AS team
			FROM award_members WHERE delete_time IS NULL GROUP BY award_id
		) members ON members.award_id = src.id`).
		Where("src.delete_time IS NULL AND src.status IN ?", awardExportFilterStatus()).
		Group(`src.comp_id, BINARY TRIM(src.project_name), BINARY TRIM(COALESCE(src.track, '')), DATE(src.award_time),
			BINARY ` + awardLevelSQL + `,
			members.team, IF(members.team IS NULL, src.id, NULL)`)
	if year != "" {
		q = q.Where("YEAR(src.award_time) = ?", year)
	}
	return q
}

// 名称、级别和所属单位均筛选赛事。赛事级别不决定实际奖项类别。
type competitionFilters struct {
	name, level, college string
}

func readCompetitionFilters(c *gin.Context) competitionFilters {
	return competitionFilters{
		name:    strings.ToLower(strings.TrimSpace(c.Query("name"))),
		level:   strings.TrimSpace(c.Query("level")),
		college: strings.TrimSpace(c.Query("college")),
	}
}

func (f competitionFilters) apply(db *gorm.DB, alias string) *gorm.DB {
	if f.name != "" {
		db = db.Where("INSTR(CAST(LOWER(TRIM("+alias+".comp_name)) AS BINARY), ?) > 0", f.name)
	}
	if f.level != "" {
		db = db.Where("COALESCE(NULLIF(TRIM("+alias+".comp_level), ''), '未分类') = ?", f.level)
	}
	if f.college == "-" {
		db = db.Where("COALESCE(TRIM(comp_manager.college), '') IN ('', '未知学院')")
	} else if f.college != "" {
		db = db.Where("TRIM(comp_manager.college) = ?", f.college)
	}
	return db
}
