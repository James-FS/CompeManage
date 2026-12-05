package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"strconv"

	"github.com/gin-gonic/gin"
)

type AuditListResp struct {
	ID            uint   `json:"id"`
	CompID        uint   `json:"comp_id"`
	CompName      string `json:"comp_name"`
	TeamName      string `json:"team_name"`
	LeaderName    string `json:"leader_name"`
	StuID         string `json:"stu_id"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	CreateTime    string `json:"create_time"`
	Status        int8   `json:"status"`
	AttachmentUrl string `json:"attachment_url"`
}

func GetRegList(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		page = 1
	}

	pageSize, err := strconv.Atoi(c.DefaultQuery("size", "10"))
	if err != nil || pageSize < 1 {
		pageSize = 10
	}

	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}

	keyword := c.Query("keyword")
	email := c.Query("email")
	phone := c.Query("phone")
	status := c.Query("status")
	compName := c.Query("comp_name")
	pType := c.Query("participant_type")

	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}

	query := database.DB.WithContext(c.Request.Context()).Model(&models.Register{}).
		Where("registers.supplement_time IS NULL").
		Joins("LEFT JOIN comp_directories ON comp_directories.id = registers.comp_id").
		Joins("LEFT JOIN comp_details ON comp_details.comp_id = registers.comp_id").
		Preload("Competition").
		Preload("Competition.Detail").
		Preload("Leader").
		Preload("Members")

	query = applyCompetitionScope(query, scope, "comp_directories")

	if compName != "" {
		query = query.Where("comp_directories.comp_name LIKE ?", "%"+compName+"%")
	}

	if status != "" {
		query = query.Where("registers.status = ?", status)
	}

	if pType != "" {
		query = query.Where("comp_details.participant_type = ?", pType)
	}

	needUserJoin := keyword != "" || email != ""
	if needUserJoin {
		query = query.Joins("LEFT JOIN users ON users.id = registers.leader_id")
	}

	if keyword != "" {
		query = query.Where(
			"registers.team_name LIKE ? OR users.realname LIKE ? OR users.username LIKE ?",
			"%"+keyword+"%",
			"%"+keyword+"%",
			"%"+keyword+"%",
		)
	}

	if email != "" {
		query = query.Where(
			"EXISTS (SELECT 1 FROM reg_members WHERE reg_members.reg_id = registers.id AND reg_members.email LIKE ? AND reg_members.is_leader = ?)",
			"%"+email+"%",
			true,
		)
	}

	if phone != "" {
		query = query.Where(
			"EXISTS (SELECT 1 FROM reg_members WHERE reg_members.reg_id = registers.id AND reg_members.phone LIKE ? AND reg_members.is_leader = ?)",
			"%"+phone+"%",
			true,
		)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		utils.InternalServerError(c, "查询失败", err)
		return
	}

	var list []models.Register
	offset := (page - 1) * pageSize

	if err := query.Order("registers.create_time desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		utils.InternalServerError(c, "获取数据失败", err)
		return
	}

	type AuditListResp struct {
		ID            uint               `json:"id"`
		CompID        uint               `json:"comp_id"`
		CompName      string             `json:"comp_name"`
		TeamName      string             `json:"team_name"`
		LeaderName    string             `json:"leader_name"`
		StuID         string             `json:"stu_id"`
		Email         string             `json:"email"`
		Phone         string             `json:"phone"`
		CreateTime    string             `json:"create_time"`
		Status        int8               `json:"status"`
		AttachmentUrl string             `json:"attachment_url"`
		Members       []models.RegMember `json:"members"`
		AdvisorInfo   string             `json:"advisor_info"`
	}

	var respList []AuditListResp
	for _, item := range list {
		leaderName := "未知"
		stuID := ""
		leaderEmail := ""
		leaderPhone := ""

		for _, m := range item.Members {
			if m.IsLeader {
				leaderEmail = m.Email
				leaderPhone = m.Phone

				if leaderName == "未知" || leaderName == "" {
					leaderName = m.Name
				}
				break
			}
		}

		respList = append(respList, AuditListResp{
			ID:         item.ID,
			CompID:     item.CompID,
			CompName:   item.Competition.CompName,
			TeamName:   item.TeamName,
			LeaderName: leaderName,
			StuID:      stuID,
			Email:      leaderEmail,
			Phone:      leaderPhone,
			CreateTime: item.CreatedAt.Format("2006-01-02 15:04"),
			Status: func() int8 {
				if item.Status == 0 && item.Competition.Detail.NeedRegAudit == 0 {
					return 1
				}
				if item.Status == 3 && item.Competition.Detail.NeedRegAudit == 0 {
					return 4
				}
				return item.Status
			}(),
			AttachmentUrl: item.AttachmentUrl,
			Members:       item.Members,
			AdvisorInfo:   item.AdvisorInfo,
		})
	}

	utils.Success(c, gin.H{
		"list":  respList,
		"total": total,
	})
}

func GetRegDetail(c *gin.Context) {
	regID := c.Query("id")
	if regID == "" {
		utils.BadRequest(c, "缺少 id 参数")
		return
	}

	regid, err := strconv.Atoi(regID)
	if err != nil {
		utils.BadRequest(c, "id 参数格式错误，必须是正整数")
		return
	}

	var reg models.Register
	err = database.DB.WithContext(c.Request.Context()).
		Preload("Competition").
		Preload("Leader").
		Preload("Members").
		First(&reg, regid).Error

	if err != nil {
		utils.NotFound(c, "报名记录不存在")
		return
	}
	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}

	if !canAccessLoadedCompetition(database.DB.WithContext(c.Request.Context()), scope, reg.Competition) {
		utils.Forbidden(c, "无权查看此记录")
		return
	}

	leaderName := "未知"
	stuID := ""
	email := ""
	phone := ""

	if reg.Leader.ID != 0 {
		leaderName = reg.Leader.Realname
		if leaderName == "" {
			leaderName = reg.Leader.Username
		}
		stuID = reg.Leader.Username
	}

	for _, m := range reg.Members {
		if m.IsLeader {
			phone = m.Phone
			email = m.Email

			if reg.Leader.Realname == "" {
				leaderName = m.Name
			}
			break
		}
	}

	utils.Success(c, gin.H{
		"id":             reg.ID,
		"comp_name":      reg.Competition.CompName,
		"team_name":      reg.TeamName,
		"leader_name":    leaderName,
		"stu_id":         stuID,
		"phone":          phone,
		"email":          email,
		"update_time":    reg.UpdatedAt.Format("2006-01-02 15:04:05"),
		"status":         reg.Status,
		"attachment_url": reg.AttachmentUrl,
		"work_url":       reg.WorkAttachmentUrl,
		"members":        reg.Members,
		"advisor_info":   reg.AdvisorInfo,
		"reject_reason":  reg.RejectReason,
		"track":          reg.Track,
	})
}

func AuditRegister(c *gin.Context) {
	type AuditReq struct {
		ID     uint   `json:"id" binding:"required"`
		Status int8   `json:"status"`
		Reason string `json:"reason"`
	}
	var req AuditReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}

	if req.Status != 1 && req.Status != 2 {
		utils.BadRequest(c, "非法的审核状态")
		return
	}

	if req.Status == 2 && req.Reason == "" {
		utils.BadRequest(c, "驳回时必须填写原因")
		return
	}

	var reg models.Register
	err := database.DB.WithContext(c.Request.Context()).Preload("Competition").Preload("Competition.Detail").First(&reg, req.ID).Error

	if err != nil {
		utils.NotFound(c, "记录不存在")
		return
	}

	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}
	db := database.DB.WithContext(c.Request.Context())
	if !canAccessLoadedCompetition(db, scope, reg.Competition) {
		utils.Forbidden(c, "您无权审核此条记录")
		return
	}
	if reg.SupplementTime != nil {
		utils.BadRequest(c, "获奖补录请在填报审核中处理")
		return
	}
	update := applyCollegeRelatedCompetitionScope(db.Model(&models.Register{}).
		Where("id = ? AND status = ?", reg.ID, 0), db, scope, "registers.comp_id")

	if reg.Competition.Detail.NeedRegAudit == 0 {
		if reg.Status == 0 {
			// 裸模型更新，避免 GORM 将 Preload 的 Competition/Detail 关联一起 Upsert 回写
			if result := update.Updates(map[string]interface{}{"status": 1, "reject_reason": ""}); result.Error == nil && result.RowsAffected > 0 {
				invalidateDashboard(c.Request.Context())
			}
		}
		utils.BadRequest(c, "该赛事已设置为免审核，报名会自动通过")
		return
	}

	if reg.Status != 0 {
		utils.Error(c, 409, 409, "该记录已被审核，请勿重复操作")
		return
	}

	updateMap := map[string]interface{}{
		"status": req.Status,
	}

	if req.Status == 2 {
		updateMap["reject_reason"] = req.Reason
	} else {
		updateMap["reject_reason"] = ""
	}

	// 裸模型更新，避免 GORM 将 Preload 的 Competition/Detail 关联一起 Upsert 回写
	result := update.Updates(updateMap)
	if result.Error != nil {
		utils.InternalServerError(c, "数据库更新失败", result.Error)
		return
	}
	if result.RowsAffected == 0 {
		utils.Conflict(c, "报名状态或项目来源已变化，请刷新后重试")
		return
	}

	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "审核完成", nil)
}
