package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RevokeAwardAudit 将已审核通过的获奖记录驳回，退回申报人修改后重新提交。
// 2026-12-08 需求：老师误审核通过后可以撤回审核，让学生重新修改。
// 复用驳回语义（approved -> rejected），下游导出与统计只取 approved，自动排除该记录。
func RevokeAwardAudit(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil || id == 0 {
		utils.BadRequest(c, "获奖记录编号无效")
		return
	}

	var req struct {
		Reason    string     `json:"reason" binding:"required"`
		UpdatedAt *time.Time `json:"update_time"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Reason == "" {
		utils.BadRequest(c, "驳回原因必填")
		return
	}

	userIDVal, _ := c.Get("user_id")
	operatorID, ok := userIDVal.(uint)
	if !ok || operatorID == 0 {
		utils.Unauthorized(c, "请先登录")
		return
	}

	var award models.Award
	if err := database.DB.WithContext(c.Request.Context()).Preload("Register").First(&award, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.NotFound(c, "记录不存在")
			return
		}
		utils.InternalServerError(c, "查询获奖记录失败", err)
		return
	}

	// 需要审核的只有学生端申报（source=supplement），导入记录不走审核流程。
	// 撤回与审核范围保持一致，导入记录仍走名单页的编辑与删除。
	if award.Source != "supplement" {
		utils.BadRequest(c, "仅学生申报的获奖记录可以撤回审核；导入记录请直接编辑或删除")
		return
	}

	// 只允许撤回已通过的记录；待审核走正常审核，已驳回无需重复处理。
	if award.Status != awardExportApprovedStatus && award.Status != awardExportLegacyStatus {
		utils.BadRequest(c, "仅已审核通过的记录可以撤回审核")
		return
	}

	scope, ok := requireAwardAuditAccess(c, []uint{award.ID})
	if !ok {
		return
	}
	if req.UpdatedAt != nil && !award.UpdatedAt.Equal(*req.UpdatedAt) {
		awardEditConflict(c)
		return
	}

	now := time.Now()
	var operator models.User
	if err := database.DB.WithContext(c.Request.Context()).
		Select("id", "realname").First(&operator, operatorID).Error; err != nil {
		utils.InternalServerError(c, "查询操作人失败", err)
		return
	}

	tx := database.DB.WithContext(c.Request.Context()).Begin()
	if tx.Error != nil {
		utils.InternalServerError(c, "开启撤回事务失败", tx.Error)
		return
	}
	defer func() {
		_ = tx.Rollback().Error
	}()

	before, _ := json.Marshal(gin.H{"status": award.Status})

	update := tx.Model(&models.Award{}).
		Where("id = ? AND status IN ? AND update_time = ?", award.ID, awardExportFilterStatus(), award.UpdatedAt)
	update = applyCollegeRelatedCompetitionScope(update, tx, scope, "awards.comp_id")
	result := update.Updates(map[string]interface{}{
		"status":        "rejected",
		"auditor_id":    operatorID,
		"audit_time":    &now,
		"reject_reason": req.Reason,
	})
	if result.Error != nil {
		utils.InternalServerError(c, "撤回审核失败", result.Error)
		return
	}
	if result.RowsAffected == 0 {
		awardEditConflict(c)
		return
	}

	// 关联报名同步驳回，申报人可在「我的申报」修改后重新提交。
	if award.RegID != 0 {
		if err := tx.Model(&models.Register{}).Where("id = ?", award.RegID).Updates(map[string]interface{}{
			"status":        5,
			"reject_reason": req.Reason,
		}).Error; err != nil {
			utils.InternalServerError(c, "更新报名状态失败", err)
			return
		}
	}

	after, _ := json.Marshal(gin.H{"status": "rejected", "reject_reason": req.Reason})
	if err := tx.Create(&models.AwardChange{
		AwardID:      award.ID,
		OperatorID:   operatorID,
		OperatorName: operator.Realname,
		Before:       string(before),
		After:        string(after),
	}).Error; err != nil {
		utils.InternalServerError(c, "记录变更历史失败", err)
		return
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalServerError(c, "事务提交失败", err)
		return
	}

	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "已撤回审核，申报人可修改后重新提交", gin.H{"id": award.ID})
}
