package controllers

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func validFeedbackImage(file *multipart.FileHeader, ext string) bool {
	src, err := file.Open()
	if err != nil {
		return false
	}
	defer src.Close()
	header, err := io.ReadAll(io.LimitReader(src, 512))
	return err == nil && http.DetectContentType(header) == mimeTypeForExtension(ext)
}

var errFeedbackImage = errors.New("附件无效或已失效，请移除后重新上传")

func CreateFeedback(c *gin.Context) {
	var req struct {
		Module      string   `json:"module" binding:"required,max=64"`
		Location    string   `json:"location" binding:"max=255"`
		Description string   `json:"description" binding:"required,max=4000"`
		Images      []string `json:"images" binding:"max=10,dive,required,max=4096"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "请检查涉及模块、具体位置和详细说明，附件最多 10 个")
		return
	}
	// 兼容历史非空列，新提交的反馈不再区分类型。
	row := models.Feedback{UserID: c.GetUint("user_id"), Kind: "feedback", Module: strings.TrimSpace(req.Module), Location: strings.TrimSpace(req.Location), Description: strings.TrimSpace(req.Description), Images: req.Images}
	if row.Module == "" || row.Description == "" {
		utils.BadRequest(c, "请填写涉及模块和详细说明")
		return
	}
	err := database.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if len(row.Images) > 0 {
			hashes := make([]string, 0, len(row.Images))
			for _, link := range row.Images {
				hash, _, ok := strings.Cut(strings.TrimPrefix(link, "/api/file/download/feedback/"), "_")
				if !ok || len(hash) != 32 {
					return errFeedbackImage
				}
				hashes = append(hashes, hash)
			}
			// 与未引用文件清理互斥，按上传人和完整下载地址核实归属。
			var files []models.FileRecord
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("biz_type = ? AND uploader_id = ? AND file_hash IN ?", "feedback", row.UserID, hashes).Find(&files).Error; err != nil {
				return err
			}
			allowed := make(map[string]bool, len(files))
			for _, file := range files {
				allowed[buildDownloadURL(file.BizType, file.FileHash, file.OriginalName)] = true
			}
			for _, link := range row.Images {
				if !allowed[link] {
					return errFeedbackImage
				}
			}
		}
		return tx.Create(&row).Error
	})
	if errors.Is(err, errFeedbackImage) {
		utils.BadRequest(c, err.Error())
		return
	}
	if err != nil {
		utils.InternalServerError(c, "反馈提交失败", err)
		return
	}
	utils.Success(c, gin.H{"id": row.ID})
}

func ListFeedback(c *gin.Context) {
	var query struct {
		Status string `form:"status" binding:"omitempty,oneof=pending processing resolved"`
		Page   int    `form:"page,default=1" binding:"min=1,max=10000000"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		utils.BadRequest(c, "页码无效")
		return
	}
	db := database.DB.WithContext(c.Request.Context()).Model(&models.Feedback{})
	if query.Status != "" {
		db = db.Where("feedbacks.status = ?", query.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		utils.InternalServerError(c, "统计反馈失败", err)
		return
	}
	var rows []struct {
		models.Feedback
		Handler  string `json:"handler"`
		Realname string `json:"realname"`
		Username string `json:"username"`
		College  string `json:"college"`
	}
	const size = 20
	err := db.Select("feedbacks.*, users.realname, users.username, users.college, handler.realname AS handler").Joins("LEFT JOIN users AS handler ON handler.id = feedbacks.handled_by").Joins("LEFT JOIN users ON users.id = feedbacks.user_id").Order("feedbacks.id DESC").Limit(size).Offset((query.Page - 1) * size).Find(&rows).Error
	if err != nil {
		utils.InternalServerError(c, "查询反馈失败", err)
		return
	}
	utils.Success(c, gin.H{"list": rows, "total": total})
}

func HandleFeedback(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	var req struct {
		Status   string `json:"status" binding:"required,oneof=pending processing resolved"`
		Note     string `json:"note" binding:"max=2000"`
		Revision *uint  `json:"revision" binding:"required"`
	}
	if err != nil || id == 0 || c.ShouldBindJSON(&req) != nil {
		utils.BadRequest(c, "请检查处理状态和说明，说明最多 2000 字")
		return
	}
	result := database.DB.WithContext(c.Request.Context()).Model(&models.Feedback{}).Where("id = ? AND revision = ?", id, *req.Revision).Updates(map[string]any{
		"status": req.Status, "note": strings.TrimSpace(req.Note), "handled_by": c.GetUint("user_id"), "handled_at": time.Now(), "revision": gorm.Expr("revision + 1"),
	})
	if result.Error != nil {
		utils.InternalServerError(c, "保存处理结果失败", result.Error)
		return
	}
	if result.RowsAffected == 0 {
		utils.BadRequest(c, "反馈已更新或不存在，请刷新列表后重试")
		return
	}
	utils.Success(c, gin.H{"id": id})
}
