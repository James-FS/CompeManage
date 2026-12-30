package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ConfigReq struct {
	CompID           uint       `json:"comp_id" binding:"required"`
	ParticipantType  int8       `json:"participant_type"`
	MinTeamMember    int        `json:"min_team_member"`
	MaxTeamMember    int        `json:"max_team_member"`
	RegStartTime     *time.Time `json:"reg_start_time"`
	RegEndTime       *time.Time `json:"reg_end_time"`
	SubmitStartTime  *time.Time `json:"submit_start_time"`
	SubmitEndTime    *time.Time `json:"submit_end_time"`
	GradeRequirement []int      `json:"grade_requirement"`
	AwardHierarchy   []string   `json:"award_hierarchy"`
	NeedAdvisor      int        `json:"need_advisor"`
	NeedAttachment   int        `json:"need_attachment"`
	NeedRegAudit     *int       `json:"need_reg_audit"`
	Track            []TrackReq `json:"track"`
	// 专家评审配置
	NeedReview       *int       `json:"need_review"`
	ReviewStartTime  *time.Time `json:"review_start_time"`
	ReviewEndTime    *time.Time `json:"review_end_time"`
	ExpertIDs        []uint     `json:"expert_ids"`
	ForceCloseReview bool       `json:"force_close_review"`
}

type TrackReq struct {
	TrackName string        `json:"trackName"`
	SubTrack  []SubTrackReq `json:"subTrack"`
}

type SubTrackReq struct {
	Title string `json:"title"`
}

func SaveRegConfig(c *gin.Context) {
	var req ConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数格式错误")
		return
	}

	if req.RegStartTime == nil || req.RegEndTime == nil {
		utils.BadRequest(c, "报名起止时间不能为空")
		return
	}

	if (req.SubmitStartTime == nil) != (req.SubmitEndTime == nil) {
		utils.BadRequest(c, "作品提交时间必须同时填写开始和结束")
		return
	}
	if !isValidTime(*req.RegStartTime) || !isValidTime(*req.RegEndTime) || req.RegEndTime.Before(*req.RegStartTime) {
		utils.BadRequest(c, "请填写有效的报名起止时间")
		return
	}

	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}

	var comp models.CompDirectory
	db := database.DB.WithContext(c.Request.Context()).Model(&models.CompDirectory{}).Where("id = ?", req.CompID)
	db = applyCompetitionScope(db, scope, "comp_directories")

	if err := db.First(&comp).Error; err != nil {
		utils.Forbidden(c, "您无权操作此赛事或赛事不存在")
		return
	}

	if !requireCompetitionWrite(c, scope, comp, "reg:config:edit") {
		return
	}
	gradeJson, err := json.Marshal(req.GradeRequirement)
	if err != nil {
		utils.InternalServerError(c, "年级数据处理失败", err)
		return
	}

	hierarchyJson, err := json.Marshal(req.AwardHierarchy)
	if err != nil {
		utils.InternalServerError(c, "奖项信息处理失败", err)
		return
	}

	trackJson, err := json.Marshal(req.Track)
	if err != nil {
		utils.InternalServerError(c, "赛道数据处理失败", err)
		return
	}

	var detail models.CompDetail
	err = database.DB.WithContext(c.Request.Context()).Where("comp_id = ?", req.CompID).First(&detail).Error

	detail.CompID = req.CompID
	detail.ParticipantType = req.ParticipantType
	detail.MinTeamMember = req.MinTeamMember
	detail.MaxTeamMember = req.MaxTeamMember
	detail.NeedAdvisor = req.NeedAdvisor
	detail.NeedAttachment = req.NeedAttachment
	needRegAudit := 1
	if detail.ID != 0 && (detail.NeedRegAudit == 0 || detail.NeedRegAudit == 1) {
		needRegAudit = detail.NeedRegAudit
	}
	if req.NeedRegAudit != nil {
		if *req.NeedRegAudit != 0 && *req.NeedRegAudit != 1 {
			utils.BadRequest(c, "need_reg_audit 仅支持 0 或 1")
			return
		}
		needRegAudit = *req.NeedRegAudit
	}
	detail.NeedRegAudit = needRegAudit
	detail.GradeRequirement = string(gradeJson)
	detail.AwardHierarchy = string(hierarchyJson)

	detail.Track = string(trackJson)

	// 专家评审配置
	if req.NeedReview != nil {
		detail.NeedReview = int8(*req.NeedReview)
	}
	if req.ReviewStartTime != nil {
		detail.ReviewStartTime = *req.ReviewStartTime
	} else {
		// 未提供评审时间必须落哨兵值：time.Time 零值会被写成 '0000-00-00'，
		// 被 MySQL 严格模式拒绝（Error 1292），导致未填评审时间的配置保存 500。
		detail.ReviewStartTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	if req.ReviewEndTime != nil {
		detail.ReviewEndTime = *req.ReviewEndTime
	} else {
		detail.ReviewEndTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	}

	// 时间字段判空处理 (防止空指针崩溃)

	if req.RegStartTime != nil {
		detail.RegStartTime = *req.RegStartTime
	}
	if req.RegEndTime != nil {
		detail.RegEndTime = *req.RegEndTime
	}

	if req.SubmitStartTime != nil {
		detail.SubmitStartTime = *req.SubmitStartTime
	} else {
		detail.SubmitStartTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	}

	if req.SubmitEndTime != nil {
		detail.SubmitEndTime = *req.SubmitEndTime
	} else {
		detail.SubmitEndTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	}

	detail.CompStartTime = *req.RegStartTime

	if req.SubmitEndTime != nil && req.SubmitEndTime.After(*req.RegEndTime) {
		detail.CompEndTime = *req.SubmitEndTime
	} else {
		detail.CompEndTime = *req.RegEndTime
	}

	if err == gorm.ErrRecordNotFound {
		if err := database.DB.WithContext(c.Request.Context()).Create(&detail).Error; err != nil {
			utils.InternalServerError(c, "创建配置失败", err)
			return
		}
	} else {
		if err := database.DB.WithContext(c.Request.Context()).Save(&detail).Error; err != nil {
			utils.InternalServerError(c, "更新配置失败", err)
			return
		}
	}

	invalidate := sync.OnceFunc(func() { clearCompListCache(c.Request.Context()) })
	defer invalidate()

	// 首次创建时 NeedRegAudit=0 可能被数据库默认值(default:1)覆盖，强制回写以保证配置立即生效。
	if err := database.DB.WithContext(c.Request.Context()).Model(&models.CompDetail{}).
		Where("comp_id = ?", req.CompID).
		Update("need_reg_audit", needRegAudit).Error; err != nil {
		utils.InternalServerError(c, "更新审核开关失败", err)
		return
	}
	detail.NeedRegAudit = needRegAudit

	if detail.NeedRegAudit == 0 {
		if err := database.DB.WithContext(c.Request.Context()).Model(&models.Register{}).
			Where("comp_id = ? AND supplement_time IS NULL AND status = 0", req.CompID).
			Update("status", 1).Error; err != nil {
			utils.InternalServerError(c, "更新报名审核状态失败", err)
			return
		}
	}

	if err := database.DB.WithContext(c.Request.Context()).Model(&models.CompDirectory{}).
		Where("id = ?", req.CompID).
		Update("status", utils.CompetitionStatusAt(detail, time.Now())).Error; err != nil {
		utils.InternalServerError(c, "更新赛事状态失败", err)
		return
	}
	invalidateDashboard(c.Request.Context())

	// 同步评审专家
	if detail.NeedReview == 1 || req.ForceCloseReview {
		now := time.Now()
		warnings := syncReviewTasks(c, req.CompID, req.ExpertIDs, scope.UserID, now, req.ForceCloseReview, "")
		if len(warnings) > 0 {
			invalidate()
			utils.SuccessWithMessage(c, "报名设置保存成功，但有警告："+strings.Join(warnings, "；"), detail)
			return
		}
	}

	clearReviewCompListCache(c.Request.Context())

	invalidate()
	utils.SuccessWithMessage(c, "报名设置保存成功", detail)
}

func GetRegConfig(c *gin.Context) {
	compID := c.Query("comp_id")
	if compID == "" {
		utils.BadRequest(c, "缺少 comp_id 参数")
		return
	}

	id, err := strconv.ParseUint(compID, 10, 32)
	if err != nil {
		utils.BadRequest(c, "comp_id 参数格式错误，必须是正整数")
		return
	}

	var comp models.CompDirectory

	if err := database.DB.WithContext(c.Request.Context()).Preload("Detail").First(&comp, id).Error; err != nil {
		utils.NotFound(c, "赛事不存在")
		return
	}
	if c.GetString("role_code") == "college_admin" && !requireCompetitionAccessIfScoped(c, comp.ID) {
		return
	}

	caps, ok := competitionCapabilities(c, comp)
	if !ok {
		return
	}
	if comp.Detail.ID == 0 {
		utils.Success(c, gin.H{"comp_name": comp.CompName, "capabilities": caps})
		return
	}

	detail := comp.Detail

	var grades []int
	if detail.GradeRequirement != "" {
		_ = json.Unmarshal([]byte(detail.GradeRequirement), &grades)
	} else {
		grades = []int{}
	}

	var awardHierarchy []string
	if detail.AwardHierarchy != "" {
		_ = json.Unmarshal([]byte(detail.AwardHierarchy), &awardHierarchy)
	} else {
		awardHierarchy = []string{}
	}

	var track []TrackReq
	if detail.Track != "" {
		if err := json.Unmarshal([]byte(detail.Track), &track); err != nil {
			track = []TrackReq{}
		}
	} else {
		track = []TrackReq{}
	}

	var regStartTime, regEndTime, submitStartTime, submitEndTime *time.Time
	if !detail.RegStartTime.IsZero() {
		regStartTime = &detail.RegStartTime
	}
	if !detail.RegEndTime.IsZero() {
		regEndTime = &detail.RegEndTime
	}

	if isValidTime(detail.SubmitStartTime) {
		submitStartTime = &detail.SubmitStartTime
	}
	if isValidTime(detail.SubmitEndTime) {
		submitEndTime = &detail.SubmitEndTime
	}

	var revStartPtr, revEndPtr *time.Time
	if isValidTime(detail.ReviewStartTime) {
		revStartPtr = &detail.ReviewStartTime
	}
	if isValidTime(detail.ReviewEndTime) {
		revEndPtr = &detail.ReviewEndTime
	}

	// 查询已分配评审专家
	type ExpertItem struct {
		ID       uint   `json:"id"`
		Name     string `json:"name"`
		Username string `json:"username"`
	}
	var experts []ExpertItem
	if detail.NeedReview == 1 {
		var tasks []models.ReviewTask
		database.DB.WithContext(c.Request.Context()).Where("comp_id = ?", detail.CompID).Find(&tasks)
		for _, t := range tasks {
			var user models.User
			if err := database.DB.WithContext(c.Request.Context()).Select("id, realname, username").First(&user, t.ExpertID).Error; err == nil {
				experts = append(experts, ExpertItem{ID: user.ID, Name: user.Realname, Username: user.Username})
			}
		}
	}

	utils.Success(c, gin.H{
		"comp_name":         comp.CompName,
		"capabilities":      caps,
		"participant_type":  detail.ParticipantType,
		"min_team_member":   detail.MinTeamMember,
		"max_team_member":   detail.MaxTeamMember,
		"grade_requirement": grades,
		"need_advisor":      detail.NeedAdvisor,
		"need_attachment":   detail.NeedAttachment,
		"need_reg_audit":    detail.NeedRegAudit,
		"reg_start_time":    regStartTime,
		"reg_end_time":      regEndTime,
		"submit_start_time": submitStartTime,
		"submit_end_time":   submitEndTime,
		"award_hierarchy":   awardHierarchy,
		"track":             track,
		// 专家评审配置
		"need_review":       detail.NeedReview,
		"review_start_time": revStartPtr,
		"review_end_time":   revEndPtr,
		"experts":           experts,
	})
}
