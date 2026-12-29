package controllers

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"time"

	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 与单赛事和统一导入按相同顺序锁定赛事，在首次普通查询前等待并发导入提交。
func checkPassDuplicates(c *gin.Context, tx *gorm.DB, scope *UserAccessScope, ids []uint, confirmation string, batch bool) bool {
	var competitions []uint
	if err := tx.Model(&models.CompDirectory{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN (SELECT comp_id FROM awards WHERE id IN ?)", ids).Order("id").Pluck("id", &competitions).Error; err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "锁定获奖赛事失败", err)
		return false
	}

	// 只要有一位成员重合就提示。赛道一侧缺失时由审核人确认，不自动覆盖。
	type match struct {
		ClaimID, OtherID, StudentID uint
		ClaimVersion, OtherVersion  time.Time
	}
	var matches []match
	err := tx.Table("awards claim").
		Select("claim.id AS claim_id, other.id AS other_id, cm.student_id, claim.update_time AS claim_version, other.update_time AS other_version").
		Joins("JOIN award_members cm ON cm.award_id=claim.id AND cm.delete_time IS NULL").
		Joins("JOIN award_members om ON om.student_id=cm.student_id AND om.delete_time IS NULL AND om.award_id<>claim.id").
		Joins("JOIN awards other ON other.id=om.award_id AND other.comp_id=claim.comp_id AND other.delete_time IS NULL").
		Where("claim.id IN ? AND claim.delete_time IS NULL AND claim.status='draft'", ids).
		Where("other.status IN ? OR (other.status='draft' AND other.id IN ?)", awardExportFilterStatus(), ids).
		Where("BINARY TRIM(claim.project_name)=BINARY TRIM(other.project_name)").
		Where("DATE_FORMAT(claim.award_time,'%Y-%m')=DATE_FORMAT(other.award_time,'%Y-%m')").
		Where("COALESCE(claim.track,'')='' OR COALESCE(other.track,'')='' OR BINARY claim.track=BINARY other.track").
		Where("claim.award_category=other.award_category AND claim.award_name=other.award_name").
		Order("claim.id,other.id,cm.student_id").Scan(&matches).Error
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
	tx.Rollback()
	if batch {
		utils.Conflict(c, fmt.Sprintf("申报 #%d 与其他获奖记录有重合成员，本批未通过任何记录，请逐条核对", matches[0].ClaimID))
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
	message := fmt.Sprintf("同一赛事、项目、月份和奖项已有 %d 条通过记录，涉及本次申报的 %d 名成员。", len(others), len(students))
	if scope.IsSchoolAdmin() {
		message += fmt.Sprintf("已有记录编号 %v。", others)
	}
	message += "请核对获奖证明。仅在确认为不同获奖时继续通过。"
	c.JSON(http.StatusConflict, utils.Response{Code: http.StatusConflict, ErrorType: "award_duplicate", Message: message, Data: gin.H{"token": token}, Timestamp: time.Now().Unix()})
	return false
}
