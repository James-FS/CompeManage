package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ApplicationReq struct {
	RegID             uint            `json:"reg_id"`
	ParticipationType string          `json:"participation_type"`
	CompID            uint            `json:"comp_id" binding:"required"`
	TeamName          string          `json:"team_name"`
	Leader            MemberReq       `json:"leader"`
	Members           []MemberReq     `json:"members"`
	AdvisorID         *uint           `json:"advisor_id"`
	AdvisorInfo       AdvisorInfoList `json:"advisor_info"`
	AttachmentUrl     string          `json:"attachment_url"`
	Track             string          `json:"track"`
}

// AdvisorInfoList accepts both the legacy single-object payload and the current array payload.
type AdvisorInfoList []models.AdvisorInfo

func (advisors *AdvisorInfoList) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*advisors = nil
		return nil
	}
	if data[0] == '[' {
		var list []models.AdvisorInfo
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		*advisors = AdvisorInfoList(list)
		return nil
	}

	var advisor models.AdvisorInfo
	if err := json.Unmarshal(data, &advisor); err != nil {
		return err
	}
	*advisors = AdvisorInfoList{advisor}
	return nil
}

type MemberReq struct {
	Name    string `json:"name" binding:"required"`
	StuID   string `json:"stuID" binding:"required"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	College string `json:"college"`
}

func removeUploadedFile(c *gin.Context, fileUrl string) {
	userIDValue, exists := c.Get("user_id")
	userID, valid := userIDValue.(uint)
	if !exists || !valid {
		return
	}
	ctx := c.Request.Context()
	for _, url := range attachmentURLs(fileUrl) {
		const downloadPrefix = "/api/file/download/"
		if !strings.HasPrefix(url, downloadPrefix) {
			continue
		}
		parts := strings.SplitN(strings.TrimPrefix(url, downloadPrefix), "/", 2)
		if len(parts) != 2 {
			continue
		}
		filename := strings.SplitN(parts[1], "_", 2)
		if len(filename) != 2 || len(filename[0]) != 32 {
			continue
		}

		if _, err := deleteUnlinkedFile(ctx, userID, filename[0], parts[0]); err != nil {
			fmt.Println("清理垃圾文件失败:", err)
		}
	}
}

func SubmitRegistration(c *gin.Context) {
	var req ApplicationReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数格式错误")
		return
	}
	if attachmentURLCount(req.AttachmentUrl) > maxBusinessAttachments {
		utils.BadRequest(c, "报名附件最多5个")
		return
	}
	req.AttachmentUrl = attachmentURLsToLegacyString(req.AttachmentUrl)

	_, exists := c.Get("user_id")
	if !exists {
		utils.Unauthorized(c, "未登录")
		return
	}

	var comp models.CompDirectory

	if err := database.DB.WithContext(c.Request.Context()).Preload("Detail").First(&comp, req.CompID).Error; err != nil {
		utils.NotFound(c, "赛事不存在")
		return
	}

	if comp.Detail.ID == 0 {
		removeUploadedFile(c, req.AttachmentUrl)
		utils.BadRequest(c, "赛事配置未完成，暂不接受报名")
		return
	}

	if req.ParticipationType != "" {
		actorID, ok := c.Get("user_id")
		userID, valid := actorID.(uint)
		if !ok || !valid {
			utils.Unauthorized(c, "用户信息异常")
			return
		}
		if err := validateRegistrationParticipation(database.DB.WithContext(c.Request.Context()), &req, comp.Detail, userID); err != nil {
			utils.BadRequest(c, err.Error())
			return
		}
	}

	now := time.Now()

	if now.Before(comp.Detail.RegStartTime) {
		utils.ErrorWithType(c, http.StatusForbidden, "registration_not_open", "报名尚未开始")
		return
	}

	if now.After(comp.Detail.RegEndTime) {
		utils.ErrorWithType(c, http.StatusForbidden, "registration_closed", "报名已截止")
		return
	}

	var trackConfig []TrackReq
	if comp.Detail.Track != "" {
		if err := json.Unmarshal([]byte(comp.Detail.Track), &trackConfig); err == nil && len(trackConfig) > 0 {
			// 赛事配置了赛道，必须填写
			if req.Track == "" {
				utils.BadRequest(c, "该赛事要求必须选择赛道")
				return
			}

			// 验证选择的赛道是否存在
			trackValid := false
			for _, track := range trackConfig {
				if req.Track == track.TrackName {
					trackValid = true
					break
				}
				// 检查是否是 "trackName / subTrackTitle" 格式
				for _, subTrack := range track.SubTrack {
					expectedFormat := track.TrackName + " / " + subTrack.Title
					if req.Track == expectedFormat {
						trackValid = true
						break
					}
				}
				if trackValid {
					break
				}
			}

			if !trackValid {
				utils.BadRequest(c, "选择的赛道无效")
				return
			}
		}
	}

	if comp.Detail.NeedAttachment == 2 && req.AttachmentUrl == "" {
		utils.BadRequest(c, "该赛事要求必须上传报名附件/项目文档")
		return
	}

	// 2026-11-30 修改：指导老师可为空（同学找不到指导老师可自己参赛）。
	// 旧规则 NeedAdvisor==2 强制必填，现改为可选。
	// if comp.Detail.NeedAdvisor == 2 && len(req.AdvisorInfo) == 0 {
	// 	utils.BadRequest(c, "该赛事要求必须填写指导老师")
	// 	return
	// }

	var leader models.User
	if err := database.DB.WithContext(c.Request.Context()).Where("username = ?", req.Leader.StuID).First(&leader).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			utils.BadRequest(c, "负责人学号不存在")
			return
		}
		utils.InternalServerError(c, "查询负责人信息失败", err)
		return
	}

	if !validateRegistrationMembers(c, &req) {
		return
	}

	register := models.Register{
		CompID:        req.CompID,
		LeaderID:      leader.ID,
		TeamName:      req.TeamName,
		AdvisorInfo:   "[]",
		AttachmentUrl: req.AttachmentUrl,
		Status:        0,
		Members:       make([]models.RegMember, 0),
		Track:         req.Track,
	}
	if comp.Detail.NeedRegAudit == 0 {
		register.Status = 1
	}

	if len(req.AdvisorInfo) > 0 {
		advisorJSON, err := json.Marshal(req.AdvisorInfo)
		if err != nil {
			utils.InternalServerError(c, "指导老师信息处理失败", err)
			return
		}
		register.AdvisorInfo = string(advisorJSON)
	}

	leaderMember := models.RegMember{
		Name:      req.Leader.Name,
		StudentID: req.Leader.StuID,
		Phone:     req.Leader.Phone,
		Email:     req.Leader.Email,
		College:   req.Leader.College,
		IsLeader:  true,
	}
	register.Members = append(register.Members, leaderMember)

	for _, m := range req.Members {
		register.Members = append(register.Members, models.RegMember{
			Name:      m.Name,
			StudentID: m.StuID,
			Phone:     m.Phone,
			Email:     m.Email,
			College:   m.College,
			IsLeader:  false,
		})
	}

	if err := database.DB.WithContext(c.Request.Context()).Create(&register).Error; err != nil {
		errStr := strings.ToLower(err.Error())
		if strings.Contains(errStr, "duplicate") || strings.Contains(errStr, "unique") {
			utils.ErrorWithType(c, http.StatusConflict, "registration_exists", "您已报名过该赛事，请勿重复提交")
			return
		}
		utils.InternalServerError(c, "报名失败", err)
		return
	}

	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "报名提交成功", nil)
}

func GetMyRegStatus(c *gin.Context) {
	compid := c.Query("comp_id")
	if compid == "" {
		utils.BadRequest(c, "缺少 comp_id 参数")
		return
	}

	compID, err := strconv.ParseUint(compid, 10, 32)
	if err != nil {
		utils.BadRequest(c, "comp_id 参数格式错误")
		return
	}

	userIDVal, exists := c.Get("user_id")
	if !exists {
		utils.Unauthorized(c, "未登录")
		return
	}

	userID, ok := userIDVal.(uint)
	if !ok {
		utils.InternalServerError(c, "用户信息异常", errors.New("用户ID类型错误"))
		return
	}

	var user models.User
	if err := database.DB.WithContext(c.Request.Context()).Select("username").First(&user, userID).Error; err != nil {
		utils.InternalServerError(c, "获取用户信息失败", err)
		return
	}

	studentID := user.Username

	var reg models.Register
	err = database.DB.WithContext(c.Request.Context()).
		Preload("Members").
		Preload("Competition").
		Preload("Competition.Detail").
		Preload("Leader").
		Joins("INNER JOIN reg_members ON reg_members.reg_id = registers.id").
		Where("registers.comp_id = ? AND reg_members.username = ?", compID, studentID).
		First(&reg).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.Success(c, nil)
		} else {
			utils.InternalServerError(c, "查询失败", err)
		}
		return
	}

	if reg.Status == 0 && reg.Competition.Detail.NeedRegAudit == 0 {
		reg.Status = 1
		if result := database.DB.WithContext(c.Request.Context()).Model(&models.Register{}).Where("id = ?", reg.ID).Update("status", 1); result.Error == nil && result.RowsAffected > 0 {
			invalidateDashboard(c.Request.Context())
		}
	}

	type MemberResp struct {
		ID       uint   `json:"id"`
		Name     string `json:"name"`
		Username string `json:"username"`
		Phone    string `json:"phone"`
		Email    string `json:"email"`
		College  string `json:"college"`
		IsLeader bool   `json:"is_leader"`
	}

	var membersResp []MemberResp
	for _, m := range reg.Members {
		membersResp = append(membersResp, MemberResp{
			ID:       m.ID,
			Name:     m.Name,
			Username: m.StudentID,
			Phone:    m.Phone,
			Email:    m.Email,
			College:  m.College,
			IsLeader: m.IsLeader,
		})
	}

	utils.Success(c, gin.H{
		"id":             reg.ID,
		"team_name":      reg.TeamName,
		"status":         reg.Status,
		"reject_reason":  reg.RejectReason,
		"attachment_url": reg.AttachmentUrl,
		"members":        membersResp,
		"advisor_info":   reg.AdvisorInfo,
		"advisor_id":     reg.AdvisorID,
		"track":          reg.Track,
	})
}

func ResubmitRegistration(c *gin.Context) {
	var req ApplicationReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}
	if attachmentURLCount(req.AttachmentUrl) > maxBusinessAttachments {
		utils.BadRequest(c, "报名附件最多5个")
		return
	}
	req.AttachmentUrl = attachmentURLsToLegacyString(req.AttachmentUrl)

	userIDVal, exists := c.Get("user_id")
	if !exists {
		utils.Unauthorized(c, "未登录")
		return
	}

	userID, ok := userIDVal.(uint)
	if !ok {
		utils.InternalServerError(c, "用户信息异常", errors.New("用户ID类型错误"))
		return
	}

	var reg models.Register
	query := database.DB.WithContext(c.Request.Context()).Where("comp_id = ?", req.CompID)
	if req.ParticipationType != "" {
		if req.RegID == 0 {
			utils.BadRequest(c, "缺少原报名记录ID")
			return
		}
		query = query.Where("registers.id = ? AND EXISTS (SELECT 1 FROM reg_members rm JOIN users u ON u.username = rm.username WHERE rm.reg_id = registers.id AND u.id = ? AND u.delete_time IS NULL)", req.RegID, userID)
	} else {
		query = query.Where("leader_id = ?", userID)
	}
	if err := query.First(&reg).Error; err != nil {
		utils.NotFound(c, "未找到原报名记录")
		return
	}

	if reg.Status == 1 {
		utils.ErrorWithType(c, http.StatusForbidden, "registration_already_approved", "审核已通过，无法修改信息")
		return
	}

	var detail models.CompDetail
	if err := database.DB.WithContext(c.Request.Context()).Where("comp_id = ?", req.CompID).First(&detail).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.BadRequest(c, "赛事配置不存在")
		} else {
			utils.InternalServerError(c, "查询赛事配置失败", err)
		}
		return
	}

	var selectedLeader models.User
	if req.ParticipationType != "" {
		if err := validateRegistrationParticipation(database.DB.WithContext(c.Request.Context()), &req, detail, userID); err != nil {
			utils.BadRequest(c, err.Error())
			return
		}
		if err := database.DB.WithContext(c.Request.Context()).Where("username = ?", req.Leader.StuID).First(&selectedLeader).Error; err != nil {
			utils.BadRequest(c, "队长学号不存在")
			return
		}
	}

	now := time.Now()
	if now.Before(detail.RegStartTime) {
		utils.ErrorWithType(c, http.StatusBadRequest, "registration_not_open", "报名尚未开始")
		return
	}

	if now.After(detail.RegEndTime) {
		utils.ErrorWithType(c, http.StatusBadRequest, "registration_closed", "报名已截止，无法重新提交")
		return
	}

	// 验证赛道配置
	var trackConfig []TrackReq
	if detail.Track != "" {
		if err := json.Unmarshal([]byte(detail.Track), &trackConfig); err == nil && len(trackConfig) > 0 {
			// 赛事配置了赛道，必须填写
			if req.Track == "" {
				utils.BadRequest(c, "该赛事要求必须选择赛道")
				return
			}

			// 验证选择的赛道是否存在
			trackValid := false
			for _, track := range trackConfig {
				if req.Track == track.TrackName {
					trackValid = true
					break
				}
				// 检查是否是 "trackName / subTrackTitle" 格式
				for _, subTrack := range track.SubTrack {
					expectedFormat := track.TrackName + " / " + subTrack.Title
					if req.Track == expectedFormat {
						trackValid = true
						break
					}
				}
				if trackValid {
					break
				}
			}

			if !trackValid {
				utils.BadRequest(c, "选择的赛道无效")
				return
			}
		}
	}

	if detail.NeedAttachment == 2 && req.AttachmentUrl == "" {
		utils.BadRequest(c, "该赛事要求必须上传报名附件，请勿删除附件")
		return
	}

	// 2026-11-30 修改：指导老师可为空（同学找不到指导老师可自己参赛）。
	// if detail.NeedAdvisor == 2 && len(req.AdvisorInfo) == 0 {
	// 	utils.BadRequest(c, "该赛事要求必须填写指导老师")
	// 	return
	// }

	if !validateRegistrationMembers(c, &req) {
		return
	}

	tx := database.DB.WithContext(c.Request.Context()).Begin()

	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			fmt.Println("事务发生回滚 ", r)
		}
	}()

	if selectedLeader.ID != 0 {
		reg.LeaderID = selectedLeader.ID
	}
	if req.ParticipationType != "" && len(req.AdvisorInfo) == 0 {
		reg.AdvisorInfo = "[]"
	}
	reg.TeamName = req.TeamName
	reg.AttachmentUrl = req.AttachmentUrl
	reg.AdvisorID = req.AdvisorID
	reg.Track = req.Track

	if len(req.AdvisorInfo) > 0 {
		advisorJSON, err := json.Marshal(req.AdvisorInfo)
		if err != nil {
			utils.InternalServerError(c, "指导老师信息处理失败", err)
			return
		}
		reg.AdvisorInfo = string(advisorJSON)
	}

	reg.Status = 0
	if detail.NeedRegAudit == 0 {
		reg.Status = 1
	}
	reg.RejectReason = ""

	if err := tx.Save(&reg).Error; err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "更新失败", err)
		return
	}

	if err := tx.Where("reg_id = ?", reg.ID).Delete(&models.RegMember{}).Error; err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "清理旧成员失败", err)
		return
	}

	var newMembers []models.RegMember
	newMembers = append(newMembers, models.RegMember{
		RegID:     reg.ID,
		Name:      req.Leader.Name,
		StudentID: req.Leader.StuID,
		Phone:     req.Leader.Phone,
		Email:     req.Leader.Email,
		College:   req.Leader.College,
		IsLeader:  true,
	})

	for _, m := range req.Members {
		newMembers = append(newMembers, models.RegMember{
			RegID:     reg.ID,
			Name:      m.Name,
			StudentID: m.StuID,
			Phone:     m.Phone,
			Email:     m.Email,
			College:   m.College,
			IsLeader:  false,
		})
	}

	if err := tx.Create(&newMembers).Error; err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "保存成员失败", err)
		return
	}

	if err := tx.Commit().Error; err != nil {
		fmt.Println("事务提交失败:", err)
		utils.InternalServerError(c, "提交失败，请重试", err)
		return
	}

	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "重新提交成功", nil)
}

func GetMyRegList(c *gin.Context) {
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
	studentID := user.Username

	targetRegID := c.Query("id")

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "10"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	offset := (page - 1) * pageSize

	var regs []models.Register
	var total int64

	subQuery := database.DB.WithContext(c.Request.Context()).Model(&models.RegMember{}).
		Select("reg_id").
		Where("username = ?", studentID)

	query := database.DB.WithContext(c.Request.Context()).Model(&models.Register{}).
		Where("id IN (?)", subQuery).
		Preload("Competition").
		Preload("Competition.Detail")

	if c.Query("registration_only") == "true" {
		query = query.Where("registers.supplement_time IS NULL")
	}

	if targetRegID != "" {
		query = query.Where("id = ?", targetRegID)
	}

	query.Count(&total)

	if err := query.Order("create_time desc").Offset(offset).Limit(pageSize).Find(&regs).Error; err != nil {
		utils.InternalServerError(c, "查询失败", err)
		return
	}

	var list []gin.H
	for _, r := range regs {
		compName := "未知赛事"
		submitStartStr := ""
		submitEndStr := ""

		if r.Competition.ID != 0 {
			compName = r.Competition.CompName
			if r.Competition.Detail.ID != 0 {
				if isValidTime(r.Competition.Detail.SubmitStartTime) {
					submitStartStr = r.Competition.Detail.SubmitStartTime.Format("2006-01-02 15:04:05")
				}
				if isValidTime(r.Competition.Detail.SubmitEndTime) {
					submitEndStr = r.Competition.Detail.SubmitEndTime.Format("2006-01-02 15:04:05")
				}
			}
		}

		regAttachment := ""
		if targetRegID != "" {
			regAttachment = r.AttachmentUrl
		}

		list = append(list, gin.H{
			"id":        r.ID,
			"comp_id":   r.CompID,
			"comp_name": compName,
			"status": func() int8 {
				if r.Status == 0 && r.Competition.Detail.NeedRegAudit == 0 {
					return 1
				}
				if r.Status == 3 && r.Competition.Detail.NeedRegAudit == 0 {
					return 4
				}
				return r.Status
			}(),
			"reg_url":           regAttachment,
			"work_url":          r.WorkAttachmentUrl,
			"submit_start_time": submitStartStr,
			"submit_end_time":   submitEndStr,
		})
	}

	utils.Success(c, gin.H{
		"list":  list,
		"total": total,
	})
}

func validateRegistrationMembers(c *gin.Context, req *ApplicationReq) bool {
	if len(req.Members) == 0 {
		return true
	}
	usernames := make([]string, 0, len(req.Members))
	seen := map[string]bool{strings.TrimSpace(req.Leader.StuID): true}
	for i := range req.Members {
		member := &req.Members[i]
		member.StuID = strings.TrimSpace(member.StuID)
		member.Name = strings.TrimSpace(member.Name)
		if member.StuID == "" || member.Name == "" {
			utils.BadRequest(c, "请完整填写参赛成员的姓名和学号")
			return false
		}
		if seen[member.StuID] {
			utils.BadRequest(c, "参赛成员不能重复")
			return false
		}
		seen[member.StuID] = true
		usernames = append(usernames, member.StuID)
	}

	var students []models.User
	if err := database.DB.WithContext(c.Request.Context()).Scopes(studentAccountScope).
		Select("username", "realname", "college").Where("username IN ?", usernames).Find(&students).Error; err != nil {
		utils.InternalServerError(c, "查询参赛成员失败", err)
		return false
	}
	byUsername := make(map[string]models.User, len(students))
	for _, student := range students {
		byUsername[student.Username] = student
	}
	for i := range req.Members {
		member := &req.Members[i]
		student, ok := byUsername[member.StuID]
		if !ok {
			utils.BadRequest(c, fmt.Sprintf("队员学号 %s 不存在或不是学生账号", member.StuID))
			return false
		}
		if member.Name != strings.TrimSpace(student.Realname) {
			utils.BadRequest(c, fmt.Sprintf("队员学号 %s 与系统姓名不匹配", member.StuID))
			return false
		}
		member.Name, member.College = student.Realname, student.College
	}
	return true
}

// Verify the selected mode against the competition's participant limits.
func validateRegistrationParticipation(db *gorm.DB, req *ApplicationReq, detail models.CompDetail, userID uint) error {
	req.TeamName = strings.TrimSpace(req.TeamName)
	if req.TeamName == "" || len([]rune(req.TeamName)) > 255 {
		return errors.New("参赛项目名称不能为空且不能超过255字")
	}
	if req.ParticipationType != "individual" && req.ParticipationType != "team" {
		return errors.New("请选择个人参赛或团队参赛")
	}
	count := len(req.Members) + 1
	min, max := detail.MinTeamMember, detail.MaxTeamMember
	if min < 1 {
		min = 1
	}
	if max < 1 {
		max = 1
	}
	if detail.ParticipantType == 1 {
		if req.ParticipationType != "individual" || count != 1 {
			return errors.New("个人赛只能由本人单独参赛")
		}
	} else if req.ParticipationType == "individual" {
		if min > 1 || count != 1 {
			return errors.New("该赛事不允许个人参赛")
		}
	} else {
		if min < 2 {
			min = 2
		}
		if count < min || count > max {
			return fmt.Errorf("团队参赛人数须为%d-%d人（含队长）", min, max)
		}
	}
	var applicant models.User
	if err := db.First(&applicant, userID).Error; err != nil {
		return errors.New("无法获取申报人信息")
	}
	if req.ParticipationType == "individual" && req.Leader.StuID != applicant.Username {
		return errors.New("个人参赛只能填写本人信息")
	}
	seen := map[string]bool{}
	includesApplicant := false
	all := append([]MemberReq{req.Leader}, req.Members...)
	for _, member := range all {
		if strings.TrimSpace(member.StuID) == "" || strings.TrimSpace(member.Name) == "" {
			return errors.New("请完整填写参赛成员的姓名和学号")
		}
		if seen[member.StuID] {
			return errors.New("参赛成员不能重复")
		}
		seen[member.StuID] = true
		if member.StuID == applicant.Username {
			includesApplicant = true
		}
	}
	if !includesApplicant {
		return errors.New("申报人必须在参赛成员中")
	}
	return nil
}
