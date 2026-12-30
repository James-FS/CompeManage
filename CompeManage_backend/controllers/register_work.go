package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SubmitWorkReq struct {
	RegID   uint   `json:"reg_id" binding:"required"`
	WorkUrl string `json:"work_attachment_url"`
}

type WorkAuditCompListReq struct {
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
	CompName string `form:"comp_name"`
	Manager  string `form:"manager"`
	College  string `form:"college"`
	Status   string `form:"status"`
}

type WorkAuditStudentListReq struct {
	CompID   uint   `form:"comp_id" binding:"required"`
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
	Keyword  string `form:"keyword"`
}

func GetWorkAuditCompList(c *gin.Context) {
	var req WorkAuditCompListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}

	if req.Page < 1 {
		req.Page = 1
	}
	if req.PageSize < 1 {
		req.PageSize = 10
	}
	if req.PageSize > MaxPageSize {
		req.PageSize = MaxPageSize
	}

	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}
	now := time.Now()

	db := database.DB.WithContext(c.Request.Context())
	query := db.Model(&models.CompDirectory{}).
		Joins("LEFT JOIN users ON users.id = comp_directories.manager_id AND users.delete_time IS NULL").
		Where(`EXISTS (SELECT 1 FROM comp_details WHERE comp_details.comp_id = comp_directories.id
			AND comp_details.delete_time IS NULL AND comp_details.submit_start_time >= ?
			AND comp_details.submit_start_time <= ?)`, "1971-01-01", now)
	query = applyCompetitionScope(query, scope, "comp_directories")
	if name := strings.TrimSpace(req.CompName); name != "" {
		query = query.Where("comp_directories.comp_name LIKE ?", "%"+name+"%")
	}
	if manager := strings.TrimSpace(req.Manager); manager != "" {
		query = query.Where(`EXISTS (SELECT 1 FROM users manager_filter WHERE manager_filter.delete_time IS NULL
			AND manager_filter.realname LIKE ? AND `+competitionManagerMatch("comp_directories", "manager_filter.id")+")", "%"+manager+"%")
	}
	if college := strings.TrimSpace(req.College); college != "" {
		query = query.Where(`EXISTS (SELECT 1 FROM users unit_filter WHERE unit_filter.delete_time IS NULL
			AND unit_filter.college = ? AND `+competitionManagerMatch("comp_directories", "unit_filter.id")+")", college)
	}
	if status := strings.TrimSpace(req.Status); status != "" {
		query = query.Where("comp_directories.status = ?", status)
	}

	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		utils.InternalServerError(c, "查询作品审核赛事总数失败", err)
		return
	}

	type WorkAuditCompResp struct {
		CompID      uint   `json:"comp_id"`
		CompName    string `json:"comp_name"`
		ManagerName string `json:"manager_name"`
		CollegeName string `json:"college_name"`
		SubmitCount int64  `json:"submit_count"`
		Status      int8   `json:"status"`
	}

	list := make([]WorkAuditCompResp, 0, req.PageSize)
	if total > 0 && int64(req.Page-1) <= (total-1)/int64(req.PageSize) {
		if err := query.Select(`
			comp_directories.id AS comp_id,
			comp_directories.comp_name AS comp_name,
			COALESCE((SELECT GROUP_CONCAT(manager_profile.realname ORDER BY manager_order.ordinal SEPARATOR '、')
				FROM JSON_TABLE(
					CASE WHEN comp_directories.manager_ids IS NULL OR JSON_LENGTH(comp_directories.manager_ids) = 0
						THEN JSON_ARRAY(comp_directories.manager_id) ELSE comp_directories.manager_ids END,
					'$[*]' COLUMNS(manager_id BIGINT PATH '$', ordinal FOR ORDINALITY)
				) manager_order
				JOIN users manager_profile ON manager_profile.id = manager_order.manager_id AND manager_profile.delete_time IS NULL), '') AS manager_name,
			COALESCE(users.college, '') AS college_name,
			comp_directories.status AS status
		`).
			Order("comp_directories.create_time DESC, comp_directories.id DESC").
			Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Scan(&list).Error; err != nil {
			utils.InternalServerError(c, "查询作品审核赛事列表失败", err)
			return
		}
	}
	if len(list) > 0 {
		ids := make([]uint, len(list))
		for i, comp := range list {
			ids[i] = comp.CompID
		}
		var counts []struct {
			CompID      uint
			SubmitCount int64
		}
		if err := db.Model(&models.Register{}).Select("comp_id, COUNT(*) AS submit_count").
			Where("comp_id IN ? AND work_attachment_url <> ''", ids).Group("comp_id").Scan(&counts).Error; err != nil {
			utils.InternalServerError(c, "统计赛事作品提交数量失败", err)
			return
		}
		countByCompetition := make(map[uint]int64, len(counts))
		for _, count := range counts {
			countByCompetition[count.CompID] = count.SubmitCount
		}
		for i := range list {
			list[i].SubmitCount = countByCompetition[list[i].CompID]
		}
	}

	utils.Success(c, gin.H{
		"list":  list,
		"total": total,
		"page":  req.Page,
		"size":  req.PageSize,
	})
}

func GetWorkAuditStudentList(c *gin.Context) {
	var req WorkAuditStudentListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}

	if req.Page < 1 {
		req.Page = 1
	}
	if req.PageSize < 1 {
		req.PageSize = 10
	}
	if req.PageSize > MaxPageSize {
		req.PageSize = MaxPageSize
	}

	var comp models.CompDirectory
	if err := database.DB.WithContext(c.Request.Context()).Select("id", "manager_id", "manager_ids", "college_id").Where("id = ?", req.CompID).First(&comp).Error; err != nil {
		utils.NotFound(c, "赛事不存在")
		return
	}
	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}

	if !canAccessLoadedCompetition(database.DB.WithContext(c.Request.Context()), scope, comp) {
		utils.Forbidden(c, "无权查看该赛事提交信息")
		return
	}

	query := database.DB.WithContext(c.Request.Context()).Table("registers").
		Joins("LEFT JOIN reg_members ON reg_members.reg_id = registers.id AND reg_members.is_leader = ?", true).
		Where("registers.comp_id = ? AND registers.delete_time IS NULL", req.CompID).
		Where("registers.work_attachment_url IS NOT NULL AND registers.work_attachment_url <> ''")

	if strings.TrimSpace(req.Keyword) != "" {
		kw := "%" + strings.TrimSpace(req.Keyword) + "%"
		query = query.Where("registers.team_name LIKE ? OR reg_members.name LIKE ? OR reg_members.username LIKE ?", kw, kw, kw)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		utils.InternalServerError(c, "查询提交学生总数失败", err)
		return
	}

	type WorkAuditStudentResp struct {
		RegID      uint   `json:"reg_id"`
		TeamName   string `json:"team_name"`
		LeaderName string `json:"leader_name"`
		StuID      string `json:"stu_id"`
		College    string `json:"college"`
		Phone      string `json:"phone"`
		Email      string `json:"email"`
		UpdateTime string `json:"update_time"`
	}

	var list []WorkAuditStudentResp
	offset := (req.Page - 1) * req.PageSize
	if err := query.
		Select(`
			registers.id AS reg_id,
			registers.team_name AS team_name,
			COALESCE(reg_members.name, '') AS leader_name,
			COALESCE(reg_members.username, '') AS stu_id,
			COALESCE(reg_members.college, '') AS college,
			COALESCE(reg_members.phone, '') AS phone,
			COALESCE(reg_members.email, '') AS email,
			DATE_FORMAT(registers.update_time, '%Y-%m-%d %H:%i') AS update_time
		`).
		Order("registers.update_time DESC").
		Offset(offset).
		Limit(req.PageSize).
		Scan(&list).Error; err != nil {
		utils.InternalServerError(c, "查询提交学生列表失败", err)
		return
	}

	utils.Success(c, gin.H{
		"list":  list,
		"total": total,
		"page":  req.Page,
		"size":  req.PageSize,
	})
}

func SubmitWork(c *gin.Context) {
	var req SubmitWorkReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}
	if attachmentURLCount(req.WorkUrl) > maxWorkAttachments {
		utils.BadRequest(c, "每次最多提交10个作品文件")
		return
	}
	req.WorkUrl = attachmentURLsToLegacyString(req.WorkUrl)

	userIDVal, exists := c.Get("user_id")
	if !exists {
		utils.Unauthorized(c, "未登录")
		return
	}
	userID := userIDVal.(uint)

	var user models.User
	if err := database.DB.WithContext(c.Request.Context()).Select("username").First(&user, userID).Error; err != nil {
		utils.InternalServerError(c, "获取用户信息失败", err)
		return
	}
	currentStuID := user.Username

	var reg models.Register
	if err := database.DB.WithContext(c.Request.Context()).Preload("Competition.Detail").First(&reg, req.RegID).Error; err != nil {
		utils.NotFound(c, "报名记录不存在")
		return
	}

	var count int64
	database.DB.WithContext(c.Request.Context()).Model(&models.RegMember{}).
		Where("reg_id = ? AND username = ?", req.RegID, currentStuID).
		Count(&count)

	if count == 0 {
		utils.Forbidden(c, "无权操作：您不是该团队的成员")
		return
	}

	if reg.SupplementTime != nil {
		utils.ErrorWithType(c, http.StatusBadRequest, "work_registration_unapproved", "提交作品需要已通过的普通报名")
		return
	}

	if reg.Status == 0 && reg.Competition.Detail.NeedRegAudit == 0 {
		reg.Status = 1
		// 裸模型更新，避免 GORM 将 Preload 的 Competition/Detail 关联一起 Upsert 回写
		if result := database.DB.WithContext(c.Request.Context()).Model(&models.Register{}).Where("id = ?", reg.ID).Update("status", 1); result.Error == nil && result.RowsAffected > 0 {
			invalidateDashboard(c.Request.Context())
		}
	}

	if reg.Status != 1 && reg.Status != 4 {
		utils.ErrorWithType(c, http.StatusBadRequest, "work_registration_unapproved", "您的报名未通过审核，无法提交作品")
		return
	}

	now := time.Now()
	detail := reg.Competition.Detail

	if !isValidTime(detail.SubmitStartTime) || !isValidTime(detail.SubmitEndTime) {
		utils.ErrorWithType(c, http.StatusForbidden, "work_not_configured", "该赛事暂未开放作品提交")
		return
	}

	if now.Before(detail.SubmitStartTime) {
		utils.ErrorWithType(c, http.StatusForbidden, "work_not_open", "作品提交通道尚未开启")
		return
	}

	if now.After(detail.SubmitEndTime) {
		utils.ErrorWithType(c, http.StatusForbidden, "work_closed", "作品提交已截止")
		return
	}

	// 裸模型更新，避免 GORM 将 Preload 的 Competition/Detail 关联一起 Upsert 回写
	if err := database.DB.WithContext(c.Request.Context()).Model(&models.Register{}).Where("id = ?", reg.ID).Update("work_attachment_url", req.WorkUrl).Error; err != nil {
		utils.InternalServerError(c, "保存失败", err)
		return
	}

	// 自动创建评审记录，无需管理员手动初始化
	asyncDB := database.DB // 先捕获再进协程，避免后台读全局指针产生数据竞争
	go AutoCreateReviewRecordsForWork(asyncDB, reg.CompID, reg.ID)

	utils.SuccessWithMessage(c, "作品已成功保存", nil)
}
