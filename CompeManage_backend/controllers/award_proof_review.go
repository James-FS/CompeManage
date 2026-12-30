package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func awardProofStatus(a models.Award) string {
	if a.Source == "review" {
		return ""
	}
	if len(a.ProofAttachments()) == 0 {
		return "missing"
	}
	if a.Source == "supplement" {
		if a.Status == "draft" {
			return "pending"
		}
		if a.Status == "1" {
			return "approved"
		}
		return a.Status
	}
	return a.ProofStatus
}

func canEditStudentProof(a models.Award, studentID uint) bool {
	if a.Source == "supplement" {
		return a.Status == "draft" && isStudentAwardSubmitter(a, studentID)
	}
	return a.Source == "import" && slices.Contains(awardExportFilterStatus(), a.Status) && (a.ProofStatus == "missing" || a.ProofStatus == "pending" || a.ProofStatus == "rejected") &&
		slices.ContainsFunc(a.Members, func(m models.AwardMember) bool { return m.StudentID == studentID })
}

func checkStudentProofFiles(c *gin.Context, tx *gorm.DB, leaderID uint, proofURLs, previousProofs []string) bool {
	// Lock attachments in a consistent order when different submissions reuse them.
	for _, proofURL := range slices.Sorted(slices.Values(proofURLs)) {
		if strings.HasPrefix(proofURL, "/static/") && slices.Contains(previousProofs, proofURL) {
			continue
		}
		if err := validateStudentAwardProof(tx, leaderID, proofURL); err != nil {
			switch {
			case errors.Is(err, errInvalidAwardProofURL):
				utils.ErrorWithType(c, http.StatusBadRequest, "award_proof_unusable", errInvalidAwardProofURL.Error())
			case errors.Is(err, errAwardProofUseDenied):
				utils.ErrorWithType(c, http.StatusBadRequest, "award_proof_unusable", "请使用本人上传或本人获奖项目已有的证明文件")
			default:
				utils.InternalServerError(c, "校验获奖证明文件失败", err)
			}
			return false
		}
	}

	return true
}

func UpdateStudentAwardProofs(c *gin.Context) {
	if c.GetString("role_code") != "student" {
		utils.Forbidden(c, "仅学生可以提交获奖证明")
		return
	}
	studentID := c.GetUint("user_id")
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	var req struct {
		UpdatedAt time.Time `json:"update_time" binding:"required"`
		URLs      []string  `json:"proof_urls" binding:"required"`
	}
	if err != nil || id == 0 || c.ShouldBindJSON(&req) != nil {
		utils.BadRequest(c, "请刷新获奖记录后重新提交")
		return
	}
	tx := database.DB.WithContext(c.Request.Context()).Begin()
	if tx.Error != nil {
		utils.InternalServerError(c, "开启证明提交事务失败", tx.Error)
		return
	}
	defer tx.Rollback()
	var a models.Award
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(activeAwardCompetition).Preload("Members").Preload("Register").First(&a, uint(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		utils.NotFound(c, "获奖记录不存在")
		return
	}
	if err != nil {
		utils.InternalServerError(c, "查询获奖失败", err)
		return
	}
	if !canEditStudentProof(a, studentID) {
		utils.Forbidden(c, "没有修改权限或证明已锁定")
		return
	}
	if !a.UpdatedAt.Equal(req.UpdatedAt) {
		awardEditConflict(c)
		return
	}
	updates := map[string]any{}
	if len(req.URLs) == 0 {
		if a.Source == "supplement" {
			utils.BadRequest(c, "待审核申报至少保留一份证明，或撤回申报")
			return
		}
		updates["proof_url"], updates["proof_urls"], updates["proof_status"] = "", nil, "missing"
	} else {
		previous := a.ProofAttachments()
		urls, err := selectAwardProofs("", req.URLs, previous, true)
		if err != nil {
			utils.BadRequest(c, err.Error())
			return
		}
		if !checkStudentProofFiles(c, tx, studentID, urls, previous) {
			return
		}
		updateAwardProofFields(updates, a, urls)
		if a.Source == "import" {
			updates["proof_status"] = "pending"
		}
	}
	if a.Source == "import" {
		updates["proof_reject_reason"], updates["proof_audit_time"], updates["proof_auditor_id"] = "", nil, nil
	}
	if err := tx.Model(&a).Updates(updates).Error; err != nil {
		utils.InternalServerError(c, "保存证明失败", err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		utils.InternalServerError(c, "提交证明失败", err)
		return
	}
	if a.Source == "import" {
		invalidateDashboard(c.Request.Context())
	}
	utils.SuccessWithMessage(c, "证明已更新", nil)
}

func AuditAwardProofs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	var req struct {
		UpdatedAt time.Time `json:"update_time" binding:"required"`
		Status    string    `json:"status" binding:"oneof=approved rejected"`
		Reason    string    `json:"reason"`
	}
	if err != nil || id == 0 || c.ShouldBindJSON(&req) != nil {
		utils.BadRequest(c, "审核参数错误")
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Status == "approved" {
		req.Reason = ""
	} else if req.Reason == "" || utf8.RuneCountInString(req.Reason) > 200 {
		utils.BadRequest(c, "请填写不超过200字的驳回原因")
		return
	}
	scope, ok := requireAwardAuditAccess(c, []uint{uint(id)})
	if !ok {
		return
	}
	db := database.DB.WithContext(c.Request.Context())
	q := db.Model(&models.Award{}).Where("id = ? AND source = 'import' AND status IN ? AND proof_status = 'pending' AND update_time = ?", id, awardExportFilterStatus(), req.UpdatedAt)
	result := applyAwardAuditUpdateScope(q, db, scope).Updates(map[string]any{"proof_status": req.Status, "proof_reject_reason": req.Reason, "proof_auditor_id": c.GetUint("user_id"), "proof_audit_time": time.Now()})
	if result.Error != nil {
		utils.InternalServerError(c, "审核获奖证明失败", result.Error)
		return
	}
	if result.RowsAffected != 1 {
		awardEditConflict(c)
		return
	}
	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "证明审核完成", nil)
}
