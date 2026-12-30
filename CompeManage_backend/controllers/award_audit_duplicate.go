package controllers

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 仅用于提示人工核对，不作为自动去重或覆盖原记录的依据。
func awardProjectHint(name string) string {
	compact := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
	if compact == "" {
		return strings.TrimSpace(name)
	}
	return compact
}

// 只要有一位成员重合就提示。赛道一侧缺失时由审核人确认，不自动覆盖。
type awardOverlap struct {
	ClaimID, OtherID, StudentID  uint
	ClaimVersion, OtherVersion   time.Time
	ClaimProject, OtherProject   string
	ClaimCategory, OtherCategory string
	ClaimGrade, OtherGrade       string
	ClaimLevel, OtherLevel       string
	ClaimDate                    time.Time
	ClaimTrack                   string
}

// 历史记录可能只有组合奖级。别名和等次只用于提示核对，保留未换算的原奖项。
func awardGradeHint(name, combined string) string {
	grade := awardExportGrade(name, combined)
	if canonical, err := normalizeAwardName(grade); err == nil {
		return canonical
	}
	return strings.TrimSpace(grade)
}

// 调用方先锁定赛事。审核检查已通过和同批待审，名单更正只比较其他已通过记录。
func findAwardOverlaps(tx *gorm.DB, ids []uint, audit bool) ([]awardOverlap, error) {
	var matches []awardOverlap
	q := tx.Table("awards claim").Where("claim.id IN ? AND claim.delete_time IS NULL", ids)
	if audit {
		q = q.Where("claim.status='draft'").Where("other.status IN ? OR (other.status='draft' AND other.id IN ?)", awardExportFilterStatus(), ids)
	} else {
		q = q.Where("claim.status IN ? AND other.status IN ?", awardExportFilterStatus(), awardExportFilterStatus())
	}
	err := q.
		Select(`claim.id AS claim_id, other.id AS other_id, cm.student_id, claim.update_time AS claim_version,
			other.update_time AS other_version, claim.project_name AS claim_project, other.project_name AS other_project,
			claim.award_time AS claim_date, claim.track AS claim_track,
			claim.award_category AS claim_category, other.award_category AS other_category,
			claim.award_name AS claim_grade, other.award_name AS other_grade,
			claim.award_level AS claim_level, other.award_level AS other_level`).
		Joins("JOIN award_members cm ON cm.award_id=claim.id AND cm.delete_time IS NULL").
		Joins("JOIN award_members om ON om.student_id=cm.student_id AND om.delete_time IS NULL AND om.award_id<>claim.id").
		Joins("JOIN awards other ON other.id=om.award_id AND other.comp_id=claim.comp_id AND other.delete_time IS NULL").
		Where("DATE_FORMAT(claim.award_time,'%Y-%m')=DATE_FORMAT(other.award_time,'%Y-%m')").
		Where("COALESCE(claim.track,'')='' OR COALESCE(other.track,'')='' OR BINARY claim.track=BINARY other.track").
		Order("claim.id,other.id,cm.student_id").Scan(&matches).Error

	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(matches, func(m awardOverlap) bool {
		return awardProjectHint(m.ClaimProject) != awardProjectHint(m.OtherProject) ||
			awardExportCategory(m.ClaimCategory, m.ClaimLevel) != awardExportCategory(m.OtherCategory, m.OtherLevel) ||
			awardGradeHint(m.ClaimGrade, m.ClaimLevel) != awardGradeHint(m.OtherGrade, m.OtherLevel)
	}), nil
}

// 单条审核及更正时，仅校级管理员可跨学院比对其他项目的原名单与证明。
func awardOverlapDetails(tx *gorm.DB, scope *UserAccessScope, matches []awardOverlap) ([]AwardImportDuplicate, error) {
	if !scope.IsSchoolAdmin() {
		return nil, nil
	}
	current := matches[0].ClaimID
	ids := []uint{current}
	for _, m := range matches {
		if ids[len(ids)-1] != m.OtherID {
			ids = append(ids, m.OtherID)
		}
	}
	var awards []models.Award
	if err := tx.Preload("Members").Where("id IN ?", ids).Order("id").Find(&awards).Error; err != nil {
		return nil, err
	}
	items := make([]AwardImportDuplicate, 0, len(awards))
	for _, a := range awards {
		items = append(items, awardForComparison(a))
		if a.ID == current {
			last := len(items) - 1
			items[0], items[last] = items[last], items[0]
		}
	}
	return items, nil
}

type awardEditOverlap struct {
	token   string
	records []AwardImportDuplicate
}

func (e *awardEditOverlap) Error() string {
	return "本次更正与已有获奖的项目、月份、奖项和成员重合，请核对是否属于不同获奖。"
}

func (e *awardEditOverlap) respond(c *gin.Context) {
	c.JSON(http.StatusConflict, utils.Response{Code: http.StatusConflict, ErrorType: "award_duplicate", Message: e.Error(), Data: gin.H{"token": e.token, "records": e.records}, Timestamp: time.Now().Unix()})
}

func checkEditedAward(tx *gorm.DB, scope *UserAccessScope, id uint, version time.Time, confirmation string) error {
	matches, err := findAwardOverlaps(tx, []uint{id}, false)
	if err != nil || len(matches) == 0 {
		return err
	}
	// 此处仍在修改事务内。校验原版本，不使用每次尝试新产生的更新时间。
	for i := range matches {
		matches[i].ClaimVersion = version
	}
	token := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("edit:%#v", matches))))
	if token != confirmation {
		records, err := awardOverlapDetails(tx, scope, matches)
		if err != nil {
			return err
		}
		return &awardEditOverlap{token: token, records: records}
	}
	return nil
}

// 与单赛事和统一导入按相同顺序锁定赛事，在首次普通查询前等待并发导入提交。
func checkPassDuplicates(c *gin.Context, tx *gorm.DB, scope *UserAccessScope, ids []uint, confirmation string, batch bool) bool {
	var competitions []uint
	if err := tx.Model(&models.CompDirectory{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN (SELECT comp_id FROM awards WHERE id IN ?)", ids).Order("id").Pluck("id", &competitions).Error; err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "锁定获奖赛事失败", err)
		return false
	}

	matches, err := findAwardOverlaps(tx, ids, true)
	if err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "核对已有获奖失败", err)
		return false
	}
	if len(matches) == 0 {
		return true
	}
	token := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(matches))))
	if !batch && confirmation == token {
		return true
	}
	if batch {
		tx.Rollback()
		utils.Conflict(c, fmt.Sprintf("申报 #%d 与其他获奖记录有重合成员，本批未通过任何记录，请逐条核对", matches[0].ClaimID))
		return false
	}
	records, err := awardOverlapDetails(tx, scope, matches)
	tx.Rollback()
	if err != nil {
		utils.InternalServerError(c, "读取重合项目失败", err)
		return false
	}
	var others []uint
	students := map[uint]bool{}
	for _, m := range matches {
		if len(others) == 0 || others[len(others)-1] != m.OtherID {
			others = append(others, m.OtherID)
		}
		students[m.StudentID] = true
	}
	message := fmt.Sprintf("同一赛事、月份和奖项已有 %d 条同名或近似项目通过记录，涉及本次申报的 %d 名成员。", len(others), len(students))
	if scope.IsSchoolAdmin() {
		message += fmt.Sprintf("已有记录编号 %v。", others)
	}
	message += "请核对获奖证明。仅在确认为不同获奖时继续通过。"
	c.JSON(http.StatusConflict, utils.Response{Code: http.StatusConflict, ErrorType: "award_duplicate", Message: message, Data: gin.H{"token": token, "records": records}, Timestamp: time.Now().Unix()})
	return false
}
