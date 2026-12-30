package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const awardStatusWithdrawn = "withdrawn"

var errAwardSubmissionChanged = errors.New("申报状态已变化，请刷新后重试")

func isStudentAwardSubmitter(award models.Award, studentID uint) bool {
	if award.Source != "supplement" || studentID == 0 || (award.Register.ID != 0 && award.Register.CompID != award.CompID) {
		return false
	}
	if award.SubmittedBy != nil {
		return *award.SubmittedBy == studentID
	}
	if award.Register.ID == 0 {
		return false
	}
	// A legacy individual submission could only include the submitting student.
	if award.ParticipationType == "individual" && len(award.Members) == 1 {
		return award.Members[0].StudentID == studentID
	}
	// A synthetic registration starts with the submitting student as its leader.
	// Legacy resubmission, including one by a teammate, updated its timestamp.
	reg := award.Register
	return reg.LeaderID == studentID && reg.SupplementTime != nil &&
		reg.Status == models.RegistrationSupplementPending && !reg.CreatedAt.IsZero() && reg.CreatedAt.Equal(reg.UpdatedAt)
}

func canResubmitStudentAward(award models.Award, studentID uint) bool {
	if award.Source != "supplement" || (award.Register.ID != 0 && award.Register.CompID != award.CompID) {
		return false
	}
	switch award.Status {
	case awardStatusWithdrawn:
		return isStudentAwardSubmitter(award, studentID)
	case "rejected":
		for _, member := range award.Members {
			if member.StudentID == studentID {
				return true
			}
		}
		return len(award.Members) == 0 && isStudentAwardSubmitter(award, studentID)
	default:
		return false
	}
}

func studentAwardSubmissionConflict(c *gin.Context) {
	utils.ErrorWithType(c, http.StatusConflict, "award_submission_changed", errAwardSubmissionChanged.Error())
}

func WithdrawStudentAward(c *gin.Context) {
	user, _ := c.Get("user_id")
	studentID, ok := user.(uint)
	if !ok || studentID == 0 {
		utils.Unauthorized(c, "请先登录")
		return
	}
	if c.GetString("role_code") != "student" {
		utils.Forbidden(c, "请使用提交申报的学生账号撤回")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		utils.BadRequest(c, "获奖申报编号无效")
		return
	}
	var req struct {
		UpdatedAt time.Time `json:"update_time" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "请刷新申报列表后再撤回")
		return
	}

	var award models.Award
	err = database.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("source = ?", "supplement").Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Register").Preload("Members").First(&award, uint(id)).Error; err != nil {
			return err
		}
		if !isStudentAwardSubmitter(award, studentID) {
			if award.SubmittedBy == nil && award.Register.LeaderID == studentID && award.Status != "draft" {
				return errAwardSubmissionChanged
			}
			return gorm.ErrRecordNotFound
		}
		if award.Status != "draft" || !award.UpdatedAt.Equal(req.UpdatedAt) {
			return errAwardSubmissionChanged
		}
		if err := tx.Model(&award).Updates(map[string]interface{}{
			"status": awardStatusWithdrawn, "withdrawn_at": tx.NowFunc(), "submitted_by": studentID,
		}).Error; err != nil {
			return err
		}
		return updateSingleAwardSupplement(tx, award.RegID, award.ID, models.RegistrationSupplementWithdrawn, "")
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		utils.NotFound(c, "找不到可由当前账号撤回的申报")
	case errors.Is(err, errAwardSubmissionChanged):
		studentAwardSubmissionConflict(c)
	case err != nil:
		utils.InternalServerError(c, "撤回获奖申报失败", err)
	default:
		invalidateDashboard(c.Request.Context())
		utils.SuccessWithMessage(c, "申报已撤回", nil)
	}
}

// The registration status mirrors an award only for a supplement linked to
// exactly one live award. Every claim always keeps its own audit status.
func updateSingleAwardSupplement(tx *gorm.DB, regID, awardID uint, status int, reason string) error {
	if regID == 0 {
		return nil
	}
	return tx.Model(&models.Register{}).Where("id = ? AND supplement_time IS NOT NULL", regID).
		Where(`NOT EXISTS (SELECT 1 FROM awards
			WHERE awards.reg_id = registers.id AND awards.id <> ? AND awards.delete_time IS NULL)`, awardID).
		Updates(map[string]any{"status": status, "reject_reason": reason}).Error
}
