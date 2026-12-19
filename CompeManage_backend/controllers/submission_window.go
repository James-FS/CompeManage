package controllers

import (
	"net/http"
	"time"

	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
)

const studentAwardBusiness = "student_award"

func readAwardWindow(c *gin.Context) (models.SubmissionWindow, bool) {
	var w models.SubmissionWindow
	err := database.DB.WithContext(c.Request.Context()).Where("business = ?", studentAwardBusiness).Limit(1).Find(&w).Error
	if err != nil {
		utils.InternalServerError(c, "申报时段读取失败，请稍后重试", err)
		return w, false
	}
	return w, true
}

func sendWindow(c *gin.Context, w models.SubmissionWindow) {
	c.Header("Cache-Control", "no-store")
	now := time.Now().Unix()
	utils.Success(c, gin.H{"start": w.Start, "end": w.End, "now": now, "status": w.Status(now)})
}

func GetAwardWindow(c *gin.Context) {
	if w, ok := readAwardWindow(c); ok {
		sendWindow(c, w)
	}
}

func SetAwardWindow(c *gin.Context) {
	// Only the actual school administrator can change this school-wide setting.
	if c.GetString("role_code") != "school_admin" {
		utils.Forbidden(c, "仅校级管理员可设置申报时段")
		return
	}
	var req struct {
		Enabled *bool `json:"enabled" binding:"required"`
		Start   int64 `json:"start"`
		End     int64 `json:"end"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "请检查申报时段设置")
		return
	}
	db := database.DB.WithContext(c.Request.Context())
	var w models.SubmissionWindow
	var err error
	if *req.Enabled {
		if req.Start <= 0 || req.End <= req.Start || req.End > 253402300799 {
			utils.BadRequest(c, "请选择有效时间，截止时间必须晚于开始时间")
			return
		}
		w = models.SubmissionWindow{Business: studentAwardBusiness, Start: req.Start, End: req.End}
		err = db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "business"}}, DoUpdates: clause.AssignmentColumns([]string{"start", "end"})}).Create(&w).Error
	} else {
		err = db.Where("business = ?", studentAwardBusiness).Delete(&models.SubmissionWindow{}).Error
	}
	if err != nil {
		utils.InternalServerError(c, "保存申报时段失败", err)
		return
	}
	sendWindow(c, w)
}

func RequireAwardWindow(c *gin.Context) {
	w, ok := readAwardWindow(c)
	if !ok {
		c.Abort()
		return
	}
	switch w.Status(time.Now().Unix()) {
	case "upcoming":
		c.Abort()
		utils.ErrorWithType(c, http.StatusForbidden, "award_window_upcoming", "申报尚未开放")
	case "closed":
		c.Abort()
		utils.ErrorWithType(c, http.StatusForbidden, "award_window_closed", "申报已截止")
	}
}
