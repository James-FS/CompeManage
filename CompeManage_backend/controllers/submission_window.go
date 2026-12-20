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
		utils.InternalServerError(c, "申报状态读取失败，请稍后重试", err)
		return w, false
	}
	return w, true
}

func sendWindow(c *gin.Context, w models.SubmissionWindow) {
	c.Header("Cache-Control", "no-store")
	utils.Success(c, gin.H{"open": w.IsOpen(time.Now().Unix()), "scheduled": w.End > 0})
}

func GetAwardWindow(c *gin.Context) {
	if w, ok := readAwardWindow(c); ok {
		sendWindow(c, w)
	}
}

func SetAwardWindow(c *gin.Context) {
	if c.GetString("role_code") != "school_admin" {
		utils.Forbidden(c, "仅校级管理员可设置学生获奖申报开关")
		return
	}
	var req struct {
		Open *bool `json:"open" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "请设置是否开放学生获奖申报")
		return
	}
	db := database.DB.WithContext(c.Request.Context())
	var w models.SubmissionWindow
	var err error
	if *req.Open {
		err = db.Where("business = ?", studentAwardBusiness).Delete(&models.SubmissionWindow{}).Error
	} else {
		// An empty interval closes submissions indefinitely, replacing any prior schedule.
		w.Business = studentAwardBusiness
		err = db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "business"}}, DoUpdates: clause.AssignmentColumns([]string{"start", "end"})}).Create(&w).Error
	}
	if err != nil {
		utils.InternalServerError(c, "保存申报设置失败", err)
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
	if !w.IsOpen(time.Now().Unix()) {
		c.Abort()
		utils.ErrorWithType(c, http.StatusForbidden, "award_window_closed", "学生获奖申报已关闭")
	}
}
