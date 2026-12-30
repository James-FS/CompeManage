package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DateOnly 解析日期，支持 "2006-01-02" 和 RFC3339 两种格式
type DateOnly struct {
	time.Time
}

func (d *DateOnly) UnmarshalJSON(data []byte) error {
	str := strings.Trim(string(data), `"`)
	if str == "" || str == "null" {
		return nil
	}
	// 先试纯日期格式
	parsed, err := time.Parse("2006-01-02", str)
	if err == nil {
		d.Time = parsed
		return nil
	}
	// 再试 RFC3339
	parsed, err = time.Parse(time.RFC3339, str)
	if err == nil {
		d.Time = parsed
		return nil
	}
	return err
}

type AwardAuditListItem struct {
	ProjectName       string    `json:"project_name"`
	ProofURLs         []string  `json:"proof_urls,omitempty"`
	ProofRejectReason string    `json:"proof_reject_reason,omitempty"`
	UpdatedAt         time.Time `json:"update_time"`
	ID                uint      `json:"id"`
	StudentName       string    `json:"student_name"`
	StudentID         string    `json:"student_id"`
	CompName          string    `json:"comp_name"`
	Track             string    `json:"track"`
	AwardLevel        string    `json:"award_level"`
	AwardDate         string    `json:"award_date"`
	Phone             string    `json:"phone"`
	SubmitTime        string    `json:"submit_time"`
	Status            int       `json:"status"`
}

type AwardAuditDetailResp struct {
	UpdatedAt         time.Time `json:"update_time"`
	ID                uint      `json:"id"`
	StudentName       string    `json:"student_name"`
	StudentID         string    `json:"student_id"`
	College           string    `json:"college"`
	Phone             string    `json:"phone"`
	Email             string    `json:"email"`
	CompName          string    `json:"comp_name"`
	AwardLevel        string    `json:"award_level"`
	AwardSpecific     string    `json:"award_specific"`
	AwardDate         string    `json:"award_date"`
	AwardCategory     string    `json:"award_category"`
	ParticipationType string    `json:"participation_type"`
	AdvisorInfo       string    `json:"advisor_info"`
	Remark            string    `json:"remark"`
	TeamName          string    `json:"team_name"`
	Track             string    `json:"track"`
	Teammates         []gin.H   `json:"teammates"`
	CertImage         string    `json:"cert_image"`
	ProofURLs         []string  `json:"proof_urls,omitempty"`
	SubmitTime        string    `json:"submit_time"`
	Status            int       `json:"status"`
	RejectReason      string    `json:"reject_reason"`
}

type CompSearchResp struct {
	ID       uint   `json:"id"`
	CompName string `json:"comp_name"`
	Year     int    `json:"year"`
}

func mapAwardStatusToInt(status string) int {
	switch status {
	case "approved", "1":
		return 1
	case "rejected":
		return 2
	case awardStatusWithdrawn:
		return 3
	default:
		return 0
	}
}

func mapAwardStatusFromInt(status int) string {
	switch status {
	case 1:
		return "approved"
	case 2:
		return "rejected"
	case 3:
		return awardStatusWithdrawn
	default:
		return "draft"
	}
}

func getLeaderMember(members []models.RegMember, fallback models.User) (string, string, string, string) {
	for _, m := range members {
		if m.IsLeader {
			return m.Name, m.StudentID, m.Phone, m.Email
		}
	}
	return fallback.Realname, fallback.Username, "", ""
}

func GetAwardCompList(c *gin.Context) {
	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}

	if c.Query("export_only") == "1" && (scope.IsSchoolAdmin() || scope.IsCollegeAdmin() || scope.RoleCode == "competition_manager") {
		listAwardExportCompetitions(c, scope)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("size", "10"))
	offset := (page - 1) * pageSize

	var comps []models.CompDirectory
	var total int64

	db := database.DB.WithContext(c.Request.Context()).Model(&models.CompDirectory{})

	db = awardCompetitionScope(db, scope)

	// 可选筛选：关键词（赛事名称/编号）、级别、举办年份、进行状态；缺省不过滤
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where("comp_name LIKE ? OR comp_code LIKE ?", like, like)
	}
	// 2026-11-26 按所属单位筛选（统一口径）
	if college := strings.TrimSpace(c.Query("college")); college != "" {
		db = db.Joins("LEFT JOIN colleges ON comp_directories.college_id = colleges.id").Where("colleges.name = ?", college)
	}
	if level := c.Query("level"); level != "" && level != "全部" {
		db = db.Where("comp_level = ?", level)
	}
	if year := c.Query("year"); year != "" {
		yearInt, err := strconv.Atoi(year)
		if err != nil || len(year) != 4 {
			utils.BadRequest(c, "year 参数须为4位赛事年份")
			return
		}
		db = db.Where("year = ?", yearInt)
	}
	switch status := c.Query("status"); status {
	case "upcoming", "未开始":
		db = db.Where("status = ?", 0)
	case "ongoing", "进行中":
		db = db.Where("status = ?", 1)
	case "ended", "已结束":
		db = db.Where("status = ?", 2)
	}

	db.Count(&total)

	if err := db.Preload("Detail").
		Order("id desc").
		Offset(offset).Limit(pageSize).
		Find(&comps).Error; err != nil {
		utils.InternalServerError(c, "查询失败", err)
		return
	}

	// 年份下拉选项：全部赛事的去重举办年份，倒序
	var years []int
	yearQuery := awardCompetitionScope(database.DB.WithContext(c.Request.Context()).Model(&models.CompDirectory{}), scope)
	yearQuery.Distinct().Order("year desc").Pluck("year", &years)

	utils.Success(c, gin.H{"list": comps, "total": total, "years": years})
}

func SearchCompetition(c *gin.Context) {
	keyword := c.Query("keyword")
	if keyword == "" && c.Query("paginated") != "true" {
		utils.BadRequest(c, "关键词不能为空")
		return
	}

	pageSize := c.DefaultQuery("page_size", "20")
	size := 20
	if ps, err := strconv.Atoi(pageSize); err == nil && ps > 0 && ps <= 100 {
		size = ps
	}

	var list []models.CompDirectory
	query := database.DB.WithContext(c.Request.Context()).Model(&models.CompDirectory{})
	if roleCode, _ := c.Get("role_code"); roleCode == "college_admin" || roleCode == "competition_manager" {
		scope, ok := requireUserAccessScope(c)
		if !ok {
			return
		}
		query = awardCompetitionScope(query, scope)
	}
	if keyword != "" {
		query = query.Where("comp_name LIKE ? OR comp_code LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if year := c.Query("year"); year != "" {
		yearInt, err := strconv.Atoi(year)
		if err != nil || len(year) != 4 {
			utils.BadRequest(c, "年份格式错误")
			return
		}
		query = query.Where("year = ?", yearInt)
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	if c.Query("paginated") == "true" {
		var total int64
		if err := query.Count(&total).Error; err != nil {
			utils.InternalServerError(c, "统计赛事失败", err)
			return
		}
		if err := query.Select("id", "comp_name", "comp_code", "comp_level", "year").Order("year DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
			utils.InternalServerError(c, "查询失败", err)
			return
		}
		utils.Success(c, gin.H{"list": list, "total": total})
		return
	}
	if err := query.Select("id", "comp_name", "year").Order("create_time DESC").Limit(size).Find(&list).Error; err != nil {
		utils.InternalServerError(c, "查询失败", err)
		return
	}

	var results []CompSearchResp
	for _, item := range list {
		results = append(results, CompSearchResp{
			ID:       item.ID,
			CompName: item.CompName,
			Year:     item.Year,
		})
	}

	utils.Success(c, results)
}

func GetCompAwards(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("comp_id"), 10, 32)
	if err != nil || id == 0 {
		utils.BadRequest(c, "赛事ID无效")
		return
	}
	scope, comp, ok := requireAwardCompetition(c, uint(id))
	if !ok {
		return
	}
	db := database.DB.WithContext(c.Request.Context())
	var awards []models.Award
	awardQuery, ok := competitionAwardRows(c, db, uint(id))
	if !ok {
		return
	}
	tracks := []string{}
	if comp.AwardTracksEnabled {
		if err := awardQuery.Session(&gorm.Session{}).Where("awards.track <> ''").Distinct("awards.track").Order("awards.track").Pluck("awards.track", &tracks).Error; err != nil {
			utils.InternalServerError(c, "查询获奖赛道失败", err)
			return
		}
	}
	awardQuery = filterCompetitionAwards(awardQuery, c)
	// Preserve the complete advisor display text when matching a pasted combination.
	searching := strings.TrimSpace(c.Query("keyword")) != ""
	countAwards := func(query *gorm.DB, total *int64) error {
		if searching {
			return query.Select("/*+ SET_VAR(group_concat_max_len=1048576) */ COUNT(*)").Scan(total).Error
		}
		return query.Count(total).Error
	}
	var teamTotal, studentTotal, uniqueStudentTotal int64
	paged := c.Query("page") != ""
	if paged {
		page, size := awardListPagination(c.Query("page"), c.DefaultQuery("page_size", "10"))
		if err := countAwards(awardQuery.Session(&gorm.Session{}), &teamTotal); err != nil {
			utils.InternalServerError(c, "查询获奖项目总数失败", err)
			return
		}
		if teamTotal > 0 {
			members := awardQuery.Session(&gorm.Session{}).
				Joins("JOIN award_members ON award_members.award_id = awards.id AND award_members.delete_time IS NULL")
			var counts struct{ Appearances, Students int64 }
			if err := members.Select(`/*+ SET_VAR(group_concat_max_len=1048576) */ COUNT(*) AS appearances,
				COUNT(DISTINCT award_members.student_id) AS students`).Scan(&counts).Error; err != nil {
				utils.InternalServerError(c, "查询获奖成员总数失败", err)
				return
			}
			studentTotal, uniqueStudentTotal = counts.Appearances, counts.Students
		}
		if int64(page-1) > teamTotal/int64(size) {
			awardQuery = awardQuery.Where("1 = 0")
		} else {
			awardQuery = awardQuery.Offset((page - 1) * size).Limit(size)
		}
	}
	if searching {
		awardQuery = awardQuery.Select("/*+ SET_VAR(group_concat_max_len=1048576) */ awards.*")
	}
	// Import assigns team and member IDs in spreadsheet order.
	if err := awardQuery.Preload("Members", func(db *gorm.DB) *gorm.DB {
		return db.Order("id ASC")
	}).Preload("Members.Student").Preload("Advisors", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort ASC, id ASC")
	}).Preload("Register").
		Order("awards.id ASC").Find(&awards).Error; err != nil {
		utils.InternalServerError(c, "查询失败", err)
		return
	}
	collegeIDs := []uint{}
	collegeNames := map[uint]string{}
	for _, a := range awards {
		for _, m := range a.Members {
			if m.SubmittedCollegeID != nil {
				collegeIDs = append(collegeIDs, *m.SubmittedCollegeID)
			}
		}
	}
	if len(collegeIDs) > 0 {
		var colleges []models.College
		if err := db.Where("id IN ?", collegeIDs).Find(&colleges).Error; err != nil {
			utils.InternalServerError(c, "查询填报学院失败", err)
			return
		}
		for _, college := range colleges {
			collegeNames[college.ID] = college.Name
		}
	}

	canEdit := canEditScopedAward(scope)
	list := []gin.H{}
	studentCount := 0
	students := map[uint]struct{}{}
	for _, a := range awards {
		members := []gin.H{}
		for _, m := range a.Members {
			if !paged {
				students[m.StudentID] = struct{}{}
			}
			submittedCollegeName := ""
			if m.SubmittedCollegeID != nil {
				submittedCollegeName = collegeNames[*m.SubmittedCollegeID]
			}
			members = append(members, gin.H{"id": m.ID, "name": m.Name, "student_id": m.StudentNumber, "college": m.College, "major": m.Major, "remark": m.Remark, "submitted_college_id": m.SubmittedCollegeID, "submitted_college_name": submittedCollegeName, "submitted_by": m.SubmittedBy, "can_edit": canEdit, "update_time": m.UpdatedAt})
		}
		month, date := "", ""
		if a.AwardTime != nil {
			month = a.AwardTime.Format("2006-01")
			if a.Source != "import" || a.AwardTime.Day() != 1 {
				date = a.AwardTime.Format(time.DateOnly)
			}
		}
		project := a.ProjectName
		if project == "" && a.Source != "supplement" {
			project = a.Register.TeamName
		}
		advisors := []gin.H{}
		for _, adv := range a.Advisors {
			advisors = append(advisors, gin.H{"username": adv.Username, "name": adv.Name, "college": adv.College, "sort": adv.Sort})
		}
		studentCount += len(members)
		list = append(list, gin.H{
			"id": a.ID, "project_name": project, "team_name": project, "track": a.Track,
			"award_category": awardCategoryPrefix(a.AwardCategory, a.AwardLevel), "award_name": awardExportGrade(a.AwardName, a.AwardLevel),
			"award_level": a.AwardLevel, "award_month": month, "award_date": date, "update_time": a.UpdatedAt,
			"members": members, "advisors": advisors, "proof_urls": a.ProofAttachments(),
			"can_edit_team": canEdit, "can_delete": canDeleteImportedAward(scope, a), "status": a.Status,
			"advisor_info": a.AdvisorInfo, "remark": a.Remark, "participation_type": a.ParticipationType,
		})
	}
	var hierarchy []string
	_ = json.Unmarshal([]byte(comp.Detail.AwardHierarchy), &hierarchy)
	if !paged {
		teamTotal = int64(len(list))
		studentTotal = int64(studentCount)
		uniqueStudentTotal = int64(len(students))
	}
	utils.Success(c, gin.H{"list": list, "award_hierarchy": hierarchy, "student_count": studentTotal, "unique_student_count": uniqueStudentTotal, "team_count": teamTotal, "award_tracks_enabled": comp.AwardTracksEnabled, "award_tracks": tracks})
}

func canDeleteImportedAward(scope *UserAccessScope, award models.Award) bool {
	// 2026-12-01 修改：管理员/负责人可删除所有已通过申报（含学生申报）。
	// 旧规则只允许 source=import（导入的），学生申报（source=supplement）不能删除。
	// 新规则按 scope 权限：校级管理员或该赛事负责人可删除任何来源的申报。
	return scope != nil && (scope.IsSchoolAdmin() || scope.RoleCode == "competition_manager")
}

func softDeleteImportedAwards(tx *gorm.DB, ids []uint) error {
	for _, dependent := range []interface{}{&models.AwardMember{}, &models.AwardAdvisor{}, &models.AwardChange{}} {
		if err := tx.Where("award_id IN ?", ids).Delete(dependent).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&models.Award{}).Where("id IN ?", ids).Update("project_key", nil).Error; err != nil {
		return err
	}
	return tx.Where("id IN ?", ids).Delete(&models.Award{}).Error
}

// DeleteImportedAward removes an imported award project and its dependent snapshots.
// The project key is cleared before soft deletion so a corrected import can reuse it.
func DeleteImportedAward(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		utils.BadRequest(c, "获奖ID无效")
		return
	}

	db := database.DB.WithContext(c.Request.Context())
	var award models.Award
	if err := db.First(&award, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.NotFound(c, "获奖记录不存在")
		} else {
			utils.InternalServerError(c, "查询获奖记录失败", err)
		}
		return
	}

	scope, _, ok := requireAwardCompetition(c, award.CompID)
	if !ok {
		return
	}
	if !canDeleteImportedAward(scope, award) {
		utils.Forbidden(c, "仅校级管理员或该赛事负责人可删除导入的获奖记录")
		return
	}

	denied := false
	err = db.Transaction(func(tx *gorm.DB) error {
		var current models.Award
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, uint(id)).Error; err != nil {
			return err
		}
		if current.CompID != award.CompID || !canDeleteImportedAward(scope, current) {
			denied = true
			return errors.New("获奖记录不可删除")
		}
		return softDeleteImportedAwards(tx, []uint{uint(id)})
	})
	if denied {
		utils.Forbidden(c, "无权删除该获奖记录")
		return
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.NotFound(c, "获奖记录不存在")
		} else {
			utils.InternalServerError(c, "删除获奖记录失败", err)
		}
		return
	}

	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "获奖记录已删除", nil)
}

func BatchDeleteImportedAwards(c *gin.Context) {
	var req struct {
		CompID uint   `json:"comp_id" binding:"required"`
		IDs    []uint `json:"ids" binding:"required,min=1,max=100"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "赛事ID或获奖记录列表无效，每次最多删除100条")
		return
	}

	seen := make(map[uint]struct{}, len(req.IDs))
	for _, id := range req.IDs {
		if id == 0 {
			utils.BadRequest(c, "获奖ID无效")
			return
		}
		if _, exists := seen[id]; exists {
			utils.BadRequest(c, "获奖ID不能重复")
			return
		}
		seen[id] = struct{}{}
	}

	scope, _, ok := requireAwardCompetition(c, req.CompID)
	if !ok {
		return
	}
	if !scope.IsSchoolAdmin() && scope.RoleCode != "competition_manager" {
		utils.Forbidden(c, "仅校级管理员或该赛事负责人可删除导入的获奖记录")
		return
	}

	db := database.DB.WithContext(c.Request.Context())
	missing := false
	denied := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var awards []models.Award
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ? AND comp_id = ?", req.IDs, req.CompID).Find(&awards).Error; err != nil {
			return err
		}
		if len(awards) != len(req.IDs) {
			missing = true
			return errors.New("获奖记录不存在或不属于当前赛事")
		}
		for _, award := range awards {
			if !canDeleteImportedAward(scope, award) {
				denied = true
				return errors.New("仅能删除导入的获奖记录")
			}
		}
		return softDeleteImportedAwards(tx, req.IDs)
	})
	if missing {
		utils.NotFound(c, "部分获奖记录不存在或不属于当前赛事")
		return
	}
	if denied {
		utils.Forbidden(c, "选中的记录中包含不可删除的获奖数据")
		return
	}
	if err != nil {
		utils.InternalServerError(c, "批量删除获奖记录失败", err)
		return
	}

	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, fmt.Sprintf("已删除 %d 条获奖记录", len(req.IDs)), nil)
}

func GetStudentMyAwardList(c *gin.Context) {
	userIDVal, exists := c.Get("user_id")
	if !exists {
		utils.Unauthorized(c, "请先登录")
		return
	}
	studentID, ok := userIDVal.(uint)
	if !ok {
		utils.BadRequest(c, "用户ID格式错误")
		return
	}

	compIDStr := c.Query("comp_id")
	status := c.Query("status")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "10"))

	if page < 1 {
		page = 1
	}
	if size < 1 || size > 50 {
		size = 10
	}
	offset := (page - 1) * size

	orderMembersByID := func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }
	dbQuery := database.DB.WithContext(c.Request.Context()).Model(&models.Award{}).
		Where(activeAwardCompetition).
		Preload("Register").
		Preload("Register.Leader").
		Preload("Register.Competition").
		Preload("Register.Members", orderMembersByID).
		Preload("Members", orderMembersByID).Preload("Competition").
		Where("EXISTS (SELECT 1 FROM award_members WHERE award_members.award_id = awards.id AND award_members.student_id = ? AND award_members.delete_time IS NULL) OR (NOT EXISTS (SELECT 1 FROM award_members WHERE award_members.award_id = awards.id AND award_members.delete_time IS NULL) AND EXISTS (SELECT 1 FROM registers WHERE registers.id = awards.reg_id AND registers.delete_time IS NULL AND (registers.leader_id = ? OR EXISTS (SELECT 1 FROM reg_members WHERE reg_members.reg_id = registers.id AND reg_members.username = (SELECT username FROM users WHERE id = ?)))))", studentID, studentID, studentID)

	if compIDStr != "" {
		compID, err := strconv.ParseUint(compIDStr, 10, 32)
		if err != nil {
			utils.BadRequest(c, "赛事ID格式错误，必须是数字")
			return
		}
		dbQuery = dbQuery.Where("awards.comp_id = ?", compID)
	}

	if source := c.Query("source"); source != "" {
		if source != "supplement" && source != "import" {
			utils.BadRequest(c, "来源参数错误，仅支持supplement/import")
			return
		}
		dbQuery = dbQuery.Where("awards.source = ?", source)
	}

	if status != "" {
		validStatus := map[string]bool{"draft": true, "approved": true, "rejected": true, awardStatusWithdrawn: true}
		if !validStatus[status] {
			utils.BadRequest(c, "状态参数错误，仅支持draft/approved/rejected/withdrawn")
			return
		}
		if status == "approved" {
			dbQuery = dbQuery.Where("awards.status IN ?", awardExportFilterStatus())
		} else {
			dbQuery = dbQuery.Where("awards.status = ?", status)
		}
	}

	dbQuery = dbQuery.Order("awards.create_time DESC, awards.id DESC")

	var total int64
	var myAwardList []models.Award

	if err := dbQuery.Count(&total).Error; err != nil {
		utils.InternalServerError(c, "统计我的获奖申报总数失败", err)
		return
	}

	if err := dbQuery.Offset(offset).Limit(size).Find(&myAwardList).Error; err != nil {
		utils.InternalServerError(c, "查询我的获奖申报列表失败", err)
		return
	}

	type studentAwardListItem struct {
		*models.Award
		CanEditProof        bool `json:"can_edit_proof"`
		CanManageSubmission bool `json:"can_manage_submission,omitempty"`
		CanResubmit         bool `json:"can_resubmit,omitempty"`
	}
	list := make([]studentAwardListItem, 0, len(myAwardList))
	for i := range myAwardList {
		a := &myAwardList[i]
		if a.Status == awardExportLegacyStatus {
			a.Status = awardExportApprovedStatus
		}
		if a.Source == "supplement" || a.ProjectName != "" {
			a.Register.TeamName = a.ProjectName
		}
		hasParticipantSnapshot := false
		for _, m := range a.Members {
			if m.IsLeader {
				hasParticipantSnapshot = true
				break
			}
		}
		if a.Source == "supplement" && hasParticipantSnapshot {
			a.Register.Members = nil
			for _, m := range a.Members {
				a.Register.Members = append(a.Register.Members, models.RegMember{Name: m.Name, StudentID: m.StudentNumber, College: m.College, Phone: m.Phone, Email: m.Email, IsLeader: m.IsLeader})
			}
		}
		a.Register.Competition = a.Competition
		canManage := c.GetString("role_code") == "student" && (a.Status == "draft" || a.Status == awardStatusWithdrawn) && isStudentAwardSubmitter(*a, studentID)
		canEditProof := c.GetString("role_code") == "student" && canEditStudentProof(*a, studentID)
		a.ProofStatus = awardProofStatus(*a)
		list = append(list, studentAwardListItem{Award: a, CanEditProof: canEditProof, CanManageSubmission: canManage, CanResubmit: c.GetString("role_code") == "student" && canResubmitStudentAward(*a, studentID)})
	}
	utils.Success(c, gin.H{
		"list":  list,
		"total": total,
		"page":  page,
		"size":  size,
	})
}

type studentAwardSubmission struct {
	ParticipationType string                 `json:"participation_type"`
	AwardCategory     string                 `json:"award_category"`
	Advisors          []models.AdvisorInfo   `json:"advisors"`
	Remark            string                 `json:"remark"`
	CompID            uint                   `json:"comp_id" binding:"required"`
	AwardID           uint                   `json:"award_id"`
	TeamName          string                 `json:"team_name"`
	Track             string                 `json:"track"`
	Members           []models.RegMemberInfo `json:"members" binding:"required,dive"`
	AwardLevel        string                 `json:"award_level" binding:"required"`
	AwardName         string                 `json:"award_name" binding:"required"`
	AwardDate         DateOnly               `json:"award_date"`
	ProofURL          string                 `json:"proof_url"`
	ProofURLs         []string               `json:"proof_urls"`
	UpdatedAt         *time.Time             `json:"update_time"`
}

func SubmitStudentAwardSupplement(c *gin.Context) {
	userIDVal, exists := c.Get("user_id")
	if !exists {
		utils.Unauthorized(c, "请先登录")
		return
	}
	leaderID, ok := userIDVal.(uint)
	if !ok {
		utils.BadRequest(c, "用户ID格式错误")
		return
	}

	var req studentAwardSubmission
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}
	if req.AwardID != 0 && (req.UpdatedAt == nil || req.UpdatedAt.IsZero()) {
		utils.BadRequest(c, "请从我的申报打开原记录后重新提交")
		return
	}
	req.TeamName = strings.TrimSpace(req.TeamName)
	if req.TeamName == "" {
		utils.BadRequest(c, "请填写获奖项目名称")
		return
	}

	advisorJSON, err := json.Marshal(req.Advisors)
	if err != nil {
		utils.BadRequest(c, "指导教师信息无效")
		return
	}
	if req.Advisors == nil {
		advisorJSON = []byte("[]")
	}

	leaderCount := 0
	seenMemberUsernames := make(map[string]bool, len(req.Members))
	for i := range req.Members {
		member := &req.Members[i]
		member.StudentID = strings.TrimSpace(member.StudentID)
		if member.IsLeader {
			leaderCount++
		}
		if member.Name == "" || member.StudentID == "" || member.Phone == "" || member.College == "" {
			utils.BadRequest(c, fmt.Sprintf("队员[%s]的姓名/学号/手机号/学院不能为空", member.Name))
			return
		}
		if seenMemberUsernames[member.StudentID] {
			utils.BadRequest(c, "队员列表中存在重复学号")
			return
		}
		seenMemberUsernames[member.StudentID] = true
	}
	if leaderCount != 1 {
		utils.BadRequest(c, "队员列表必须且仅能指定1名队长")
		return
	}
	if req.ParticipationType != "" {
		awardName, nameErr := normalizeAwardName(req.AwardName)
		if nameErr != nil {
			utils.BadRequest(c, nameErr.Error())
			return
		}
		req.AwardName = awardName
		if err := validateStudentAwardDetails(req.ParticipationType, req.AwardCategory, req.AwardName, req.AwardDate.Time, req.Members, req.Advisors, req.Remark); err != nil {
			utils.BadRequest(c, err.Error())
			return
		}
		req.AwardLevel = req.AwardCategory + req.AwardName
	}

	req.Track = strings.TrimSpace(req.Track)
	if len([]rune(req.TeamName)) > 255 || len([]rune(req.Track)) > 255 {
		utils.BadRequest(c, "参赛项目名称和赛道名称不能超过255字")
		return
	}

	tx := database.DB.WithContext(c.Request.Context()).Begin()
	if tx.Error != nil {
		utils.InternalServerError(c, "开启获奖申报事务失败", tx.Error)
		return
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			fmt.Println("事务发生 panic，已回滚:", r)
			return
		}
		_ = tx.Rollback().Error
	}()

	var comp models.CompDirectory
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&comp, req.CompID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.ErrorWithType(c, http.StatusNotFound, "award_competition_missing", "赛事不存在")
			return
		}
		utils.InternalServerError(c, "查询赛事失败", err)
		return
	}

	// Validate work IDs server-side and store authoritative teacher snapshots.
	resolvedAdvisors, advisorErr := resolveStudentAwardAdvisors(tx, req.Advisors)
	if advisorErr != nil {
		utils.BadRequest(c, advisorErr.Error())
		return
	}
	advisorJSON, _ = json.Marshal(resolvedAdvisors)
	var existingReg models.Register
	var existingAward models.Award
	regID := uint(0)
	if req.AwardID != 0 {
		err := tx.Where("comp_id = ? AND source = ?", req.CompID, "supplement").
			Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Register").Preload("Members").First(&existingAward, req.AwardID).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			utils.NotFound(c, "找不到可由当前账号重新提交的申报")
			return
		case err != nil:
			utils.InternalServerError(c, "查询原申报记录失败", err)
			return
		case c.GetString("role_code") != "student" || !canResubmitStudentAward(existingAward, leaderID):
			if isStudentAwardSubmitter(existingAward, leaderID) && c.GetString("role_code") == "student" {
				studentAwardSubmissionConflict(c)
			} else {
				utils.NotFound(c, "找不到可由当前账号重新提交的申报")
			}
			return
		case !existingAward.UpdatedAt.Equal(*req.UpdatedAt):
			studentAwardSubmissionConflict(c)
			return
		}
		existingReg = existingAward.Register
		regID = existingReg.ID
	}

	submittedMembers := make([]models.AwardMember, 0, len(req.Members))
	includesApplicant := false
	var projectCollege string
	memberIDs := make(map[uint]bool, len(req.Members))
	for _, member := range req.Members {
		var user models.User
		if err := tx.Scopes(studentAccountScope).Where("username = ?", member.StudentID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				utils.BadRequest(c, "参赛成员学号不存在，请重新选择成员")
				return
			}
			utils.InternalServerError(c, "查询申报队员失败", err)
			return
		}
		if memberIDs[user.ID] {
			utils.BadRequest(c, "队员列表中存在重复学号")
			return
		}
		memberIDs[user.ID] = true
		if user.ID == leaderID {
			includesApplicant = true
		}
		if member.IsLeader {
			projectCollege = user.College
		}
		// 2026-11-26 学号一键填充：班级信息从系统用户表取
		memberClass := ""
		if user.ClassName != nil {
			memberClass = *user.ClassName
		}
		submittedMembers = append(submittedMembers, models.AwardMember{
			StudentID: user.ID, Name: user.Realname, StudentNumber: user.Username,
			College: user.College, Major: user.Major, Class: memberClass, Phone: member.Phone,
			Email: member.Email, IsLeader: member.IsLeader, Remark: req.Remark,
		})
	}
	if !includesApplicant {
		utils.BadRequest(c, "申报人必须是参赛成员，个人赛只能申报本人")
		return
	}
	if comp.ManagerID == 0 {
		var college models.College
		err := tx.Select("id").Where("name = ? AND is_valid = ?", projectCollege, true).Take(&college).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.BadRequest(c, "项目负责人所属学院无法匹配，请联系管理员核对学院资料后再提交")
			return
		}
		if err != nil {
			utils.InternalServerError(c, "查询项目负责人所属学院失败", err)
			return
		}
	}

	var candidates []models.Award
	if err := tx.Preload("Members").Where("comp_id = ? AND id <> ? AND status IN ?", req.CompID, req.AwardID,
		[]string{"draft", "approved", "1", "rejected", awardStatusWithdrawn}).
		Where("EXISTS (SELECT 1 FROM award_members WHERE award_members.award_id = awards.id AND award_members.student_id = ? AND award_members.delete_time IS NULL)", leaderID).
		Find(&candidates).Error; err != nil {
		utils.InternalServerError(c, "查询已有获奖申报失败", err)
		return
	}
	for _, candidate := range candidates {
		if !sameStudentAwardSubmission(candidate, req, memberIDs) {
			continue
		}
		switch candidate.Status {
		case "approved", "1":
			utils.ErrorWithType(c, http.StatusBadRequest, "award_record_exists", "这支队伍已有相同的获奖记录，请在我的获奖中查看")
		case "draft":
			utils.ErrorWithType(c, http.StatusBadRequest, "award_already_submitted", "这支队伍已提交相同的获奖申报，请在我的申报中查看")
		default:
			utils.ErrorWithType(c, http.StatusConflict, "award_submission_changed", "这支队伍已有相同的获奖申报，请从我的申报打开原记录后重新提交")
		}
		return
	}
	if req.AwardID == 0 {
		err := tx.Where("comp_id = ? AND leader_id = ?", req.CompID, leaderID).First(&existingReg).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			utils.InternalServerError(c, "查询报名信息失败", err)
			return
		}
		if err == nil {
			var count int64
			if err := tx.Model(&models.Award{}).Where("reg_id = ?", existingReg.ID).Count(&count).Error; err != nil {
				utils.InternalServerError(c, "查询报名关联奖项失败", err)
				return
			}
			if count == 0 {
				regID = existingReg.ID
			}
		}
	}

	previousProofs := existingAward.ProofAttachments()
	proofURLs, err := selectAwardProofs(req.ProofURL, req.ProofURLs, previousProofs, true)
	if err != nil {
		utils.ErrorWithType(c, http.StatusBadRequest, "award_proof_unusable", err.Error())
		return
	}
	if !checkStudentProofFiles(c, tx, leaderID, proofURLs, previousProofs) {
		return
	}
	if req.AwardID == 0 && existingReg.ID == 0 {
		now := time.Now()
		existingReg = models.Register{
			CompID: req.CompID, LeaderID: leaderID, TeamName: req.TeamName,
			Status: models.RegistrationSupplementPending, SupplementTime: &now, AdvisorInfo: "{}",
		}
		if err := tx.Create(&existingReg).Error; err != nil {
			utils.InternalServerError(c, "创建补录报名失败", err)
			return
		}
		regID = existingReg.ID
		for _, member := range req.Members {
			regMember := models.RegMember{
				RegID: existingReg.ID, Name: member.Name, StudentID: member.StudentID,
				Phone: member.Phone, Email: member.Email, College: member.College,
				IsLeader: member.IsLeader, Year: member.Year,
			}
			if err := tx.Create(&regMember).Error; err != nil {
				utils.InternalServerError(c, fmt.Sprintf("存储队员[%s]失败", member.Name), err)
				return
			}
		}
	}

	if req.Track != "" && !comp.AwardTracksEnabled {
		if err := tx.Model(&comp).Update("award_tracks_enabled", true).Error; err != nil {
			utils.InternalServerError(c, "启用赛事获奖赛道失败", err)
			return
		}
	}

	var awardTime *time.Time
	if req.AwardDate.Year() > 1 {
		awardTime = &req.AwardDate.Time
	}
	if req.AwardID != 0 {
		updates := map[string]interface{}{
			"award_category": req.AwardCategory, "participation_type": req.ParticipationType,
			"advisor_info": string(advisorJSON), "remark": req.Remark,
			"auditor_id": nil, "audit_time": nil,
			"project_name": req.TeamName, "project_key": nil, "track": req.Track,
			"award_time": awardTime, "award_level": req.AwardLevel,
			"award_name": req.AwardName, "status": "draft",
			"reject_reason": "", "submitted_by": leaderID,
		}
		updateAwardProofFields(updates, existingAward, proofURLs)
		update := tx.Model(&models.Award{}).Where("id = ? AND status = ? AND update_time = ?", req.AwardID, existingAward.Status, *req.UpdatedAt)
		result := update.Updates(updates)
		if result.Error != nil {
			utils.InternalServerError(c, "重新提交失败", result.Error)
			return
		}
		if result.RowsAffected == 0 {
			utils.ErrorWithType(c, http.StatusConflict, "award_submission_changed", "填报已被他人修改或审核，请刷新后重试")
			return
		}
		if err := saveStudentAwardAdvisors(tx, req.AwardID, resolvedAdvisors); err != nil {
			utils.InternalServerError(c, "保存指导教师失败", err)
			return
		}
		if err := saveStudentAwardMembers(tx, req.AwardID, regID, submittedMembers); err != nil {
			utils.InternalServerError(c, "保存获奖成员失败", err)
			return
		}
		if regID != 0 && existingReg.SupplementTime != nil {
			if err := updateSingleAwardSupplement(tx, regID, req.AwardID, models.RegistrationSupplementPending, ""); err != nil {
				utils.InternalServerError(c, "更新报名状态失败", err)
				return
			}
		}
		if err := tx.Commit().Error; err != nil {
			utils.InternalServerError(c, "事务提交失败", err)
			return
		}
		invalidateDashboard(c.Request.Context())
		utils.SuccessWithMessage(c, "重新申报成功，待审核", gin.H{"award_id": req.AwardID, "reg_id": regID})
		return
	}

	award := models.Award{
		ParticipationType: req.ParticipationType, AwardCategory: req.AwardCategory,
		AdvisorInfo: string(advisorJSON), Remark: req.Remark,
		ProjectName: req.TeamName, Track: req.Track,
		CompID: req.CompID, RegID: regID,
		AwardLevel: req.AwardLevel, AwardName: req.AwardName,
		AwardTime: awardTime, Status: "draft",
		ProofUrl: proofURLs[0], Source: "supplement", LevelRank: 99, SubmittedBy: &leaderID,
	}
	if len(proofURLs) > 1 {
		award.ProofURLs = proofURLs
	}
	if err := tx.Create(&award).Error; err != nil {
		utils.InternalServerError(c, "创建补录奖项失败", err)
		return
	}
	if err := saveStudentAwardAdvisors(tx, award.ID, resolvedAdvisors); err != nil {
		utils.InternalServerError(c, "保存指导教师失败", err)
		return
	}
	if err := saveStudentAwardMembers(tx, award.ID, regID, submittedMembers); err != nil {
		utils.InternalServerError(c, "保存获奖成员失败", err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		utils.InternalServerError(c, "补录申报失败，请重试", err)
		return
	}

	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "补录申报成功，待审核", gin.H{"award_id": award.ID, "reg_id": regID})
}

func sameStudentAwardSubmission(award models.Award, req studentAwardSubmission, members map[uint]bool) bool {
	if award.ProjectName != req.TeamName || award.Track != req.Track || len(award.Members) != len(members) {
		return false
	}
	if award.AwardLevel != req.AwardLevel {
		incomingCategory, incomingErr := normalizeAwardCategory(req.AwardCategory)
		existingCategory, existingErr := normalizeAwardCategory(award.AwardCategory)
		if incomingErr != nil || existingErr != nil || incomingCategory != existingCategory || req.AwardName != award.AwardName {
			return false
		}
	}
	if award.AwardTime == nil {
		if !req.AwardDate.IsZero() {
			return false
		}
	} else {
		layout := "2006-01-02"
		if award.Source == "import" {
			layout = "2006-01"
		}
		if award.AwardTime.Format(layout) != req.AwardDate.Format(layout) {
			return false
		}
	}
	for _, member := range award.Members {
		if !members[member.StudentID] {
			return false
		}
	}
	return true
}

func GetAwardAuditList(c *gin.Context) {
	pageSizeText := c.Query("page_size")
	if parsed, _ := strconv.Atoi(pageSizeText); parsed == 0 {
		pageSizeText = c.Query("pageSize")
	}
	page, pageSize := awardListPagination(c.Query("page"), pageSizeText)

	keyword := c.Query("keyword")
	statusStr := c.Query("status")
	awardLevel := c.Query("award_level")
	compName := c.Query("comp_name")
	source := c.DefaultQuery("source", "supplement")

	db := awardAuditQuery(database.DB.WithContext(c.Request.Context()))

	if source == "proof" {
		db = db.Where("awards.source = 'import' AND awards.status IN ? AND awards.proof_status IN ?", awardExportFilterStatus(), []string{"pending", "approved", "rejected"})
	} else if source != "all" {
		db = db.Where("awards.source = ?", source)
	}
	if statusStr != "" {
		statusInt, err := strconv.Atoi(statusStr)
		if err != nil || statusInt < 0 || statusInt > 3 || (source == "proof" && statusInt == 3) {
			utils.BadRequest(c, "审核状态无效")
			return
		}
		if source == "proof" {
			db = db.Where("awards.proof_status = ?", map[int]string{0: "pending", 1: "approved", 2: "rejected"}[statusInt])
		} else if statusInt == 1 {
			db = db.Where("awards.status IN ?", awardExportFilterStatus())
		} else {
			db = db.Where("awards.status = ?", mapAwardStatusFromInt(statusInt))
		}
	}
	if awardLevel != "" {
		category := awardCategoryPrefix("", awardLevel)
		db = filterAwardGrade(filterAwardCategory(db, category), awardExportGrade("", awardLevel))
	}
	if compName != "" {
		db = db.Where("comp_directories.comp_name LIKE ?", "%"+compName+"%")
	}

	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}
	if !scope.IsSchoolAdmin() && !scope.IsCollegeAdmin() && scope.RoleCode != "competition_manager" {
		utils.Forbidden(c, "没有获奖填报权限")
		return
	}
	db = applyAwardAuditScope(db, scope, "comp_directories")
	db = filterAwardAuditLeader(db, keyword)

	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		utils.InternalServerError(c, "查询审核记录总数失败", err)
		return
	}
	list := make([]AwardAuditListItem, 0, pageSize)
	if total == 0 || int64(page-1) > (total-1)/int64(pageSize) {
		utils.Success(c, gin.H{"list": list, "total": total})
		return
	}
	var awards []models.Award
	orderMembers := func(q *gorm.DB) *gorm.DB { return q.Order("id ASC") }
	if err := db.Preload("Members", orderMembers).Preload("Members.Student").
		Preload("Competition").Preload("Register.Leader").Preload("Register.Members", orderMembers).
		Order("awards.create_time DESC, awards.id DESC").Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&awards).Error; err != nil {
		utils.InternalServerError(c, "查询失败", err)
		return
	}

	for _, a := range awards {
		leaderName, leaderID, phone, _ := getLeaderMember(a.Register.Members, a.Register.Leader)
		if len(a.Members) > 0 {
			leaderName = a.Members[0].Name
			leaderID = a.Members[0].StudentNumber
			for _, m := range a.Members {
				if m.IsLeader {
					leaderName, leaderID, phone = m.Name, m.StudentNumber, m.Phone
				}
			}
		}

		submitTime := a.CreatedAt.Format("2006-01-02 15:04")
		if a.Register.SupplementTime != nil {
			submitTime = a.Register.SupplementTime.Format("2006-01-02 15:04")
		}

		listAwardDate := "-"
		if a.AwardTime != nil {
			listAwardDate = a.AwardTime.Format("2006-01-02")
		}

		item := AwardAuditListItem{
			ProjectName: a.ProjectName,
			UpdatedAt:   a.UpdatedAt,
			ID:          a.ID,
			StudentName: leaderName,
			StudentID:   leaderID,
			CompName:    a.Competition.CompName,
			Track:       a.Track,
			AwardLevel:  a.AwardLevel,
			AwardDate:   listAwardDate,
			Phone:       phone,
			SubmitTime:  submitTime,
			Status:      mapAwardStatusToInt(a.Status),
		}
		if source == "proof" {
			item.Status = mapAwardStatusToInt(a.ProofStatus)
			item.ProofURLs = a.ProofAttachments()
			item.ProofRejectReason = a.ProofRejectReason
			item.SubmitTime = a.UpdatedAt.Format("2006-01-02 15:04")
		}
		list = append(list, item)
	}

	utils.Success(c, gin.H{
		"list":  list,
		"total": total,
	})
}

func GetAwardAuditDetail(c *gin.Context) {
	idStr := c.Param("id")
	id, _ := strconv.Atoi(idStr)

	var award models.Award
	if err := database.DB.WithContext(c.Request.Context()).
		Preload("Members", func(db *gorm.DB) *gorm.DB {
			// 2026-11-30 修复：成员按插入顺序（证书顺序）排序，与 GetCompAwards 一致。
			// 旧实现无 Order 导致 MySQL 返回顺序不确定（被误认为年级/学号排序）。
			return db.Order("id ASC")
		}).Preload("Members.Student").Preload("Competition").Preload("Register").
		Preload("Register.Competition").
		Preload("Register.Members", func(db *gorm.DB) *gorm.DB {
			return db.Order("id ASC")
		}).
		Preload("Register.Leader").
		First(&award, id).Error; err != nil {
		utils.NotFound(c, "记录不存在")
		return
	}

	if _, ok := requireAwardAuditAccess(c, []uint{award.ID}); !ok {
		return
	}
	leaderName, leaderID, phone, email := getLeaderMember(award.Register.Members, award.Register.Leader)
	college := award.Register.Leader.College
	if college == "" {
		for _, m := range award.Register.Members {
			if m.IsLeader {
				college = m.College
				break
			}
		}
	}

	teammates := make([]gin.H, 0)
	for _, m := range award.Register.Members {
		teammates = append(teammates, gin.H{
			"name":       m.Name,
			"student_id": m.StudentID,
			"college":    m.College,
		})
	}

	if len(award.Members) > 0 {
		leaderName = award.Members[0].Name
		leaderID = award.Members[0].StudentNumber
		college = award.Members[0].College
		teammates = make([]gin.H, 0, len(award.Members))
		for _, m := range award.Members {
			teammates = append(teammates, gin.H{"name": m.Name, "student_id": m.StudentNumber, "college": m.College, "phone": m.Phone, "email": m.Email, "is_leader": m.IsLeader})
			if m.IsLeader {
				leaderName, leaderID, college, phone, email = m.Name, m.StudentNumber, m.College, m.Phone, m.Email
			}
		}
	}

	submitTime := award.CreatedAt.Format("2006-01-02 15:04:05")
	if award.Register.SupplementTime != nil {
		submitTime = award.Register.SupplementTime.Format("2006-01-02 15:04:05")
	}

	awardDate := "-"
	if award.AwardTime != nil {
		awardDate = award.AwardTime.Format("2006-01-02")
	}

	resp := AwardAuditDetailResp{
		UpdatedAt:         award.UpdatedAt,
		ID:                award.ID,
		StudentName:       leaderName,
		StudentID:         leaderID,
		College:           college,
		Phone:             phone,
		Email:             email,
		CompName:          award.Competition.CompName,
		AwardLevel:        award.AwardLevel,
		AwardSpecific:     award.AwardName,
		AwardDate:         awardDate,
		ParticipationType: award.ParticipationType, AwardCategory: award.AwardCategory,
		AdvisorInfo: award.AdvisorInfo, Remark: award.Remark,
		TeamName:     award.ProjectName,
		Track:        award.Track,
		Teammates:    teammates,
		CertImage:    award.ProofUrl,
		ProofURLs:    award.ProofAttachments(),
		SubmitTime:   submitTime,
		Status:       mapAwardStatusToInt(award.Status),
		RejectReason: award.RejectReason,
	}

	utils.Success(c, resp)
}

func PassAwardAudit(c *gin.Context) {
	idStr := c.Param("id")
	id, _ := strconv.Atoi(idStr)
	userIDVal, _ := c.Get("user_id")
	auditorID := userIDVal.(uint)

	var reqVersion struct {
		DuplicateToken string     `json:"duplicate_token"`
		UpdatedAt      *time.Time `json:"update_time"`
	}
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&reqVersion); err != nil {
			utils.BadRequest(c, "参数错误")
			return
		}
	}
	var award models.Award
	if err := database.DB.WithContext(c.Request.Context()).Preload("Register").First(&award, id).Error; err != nil {
		utils.NotFound(c, "记录不存在")
		return
	}

	if award.Status == awardStatusWithdrawn {
		studentAwardSubmissionConflict(c)
		return
	}
	if award.Status != "draft" {
		utils.BadRequest(c, "该记录已审核，无法重复操作")
		return
	}

	scope, ok := requireAwardAuditAccess(c, []uint{award.ID})
	if !ok {
		return
	}
	if reqVersion.UpdatedAt != nil && !award.UpdatedAt.Equal(*reqVersion.UpdatedAt) {
		awardEditConflict(c)
		return
	}

	now := time.Now()
	tx := database.DB.WithContext(c.Request.Context()).Begin()
	if tx.Error != nil {
		utils.InternalServerError(c, "开启审核事务失败", tx.Error)
		return
	}
	if !checkPassDuplicates(c, tx, scope, []uint{award.ID}, reqVersion.DuplicateToken, false) {
		return
	}
	update := tx.Model(&models.Award{}).Where("id = ? AND status = ? AND update_time = ?", award.ID, "draft", award.UpdatedAt)
	update = applyAwardAuditUpdateScope(update, tx, scope)
	result := update.Updates(map[string]interface{}{
		"status":        "approved",
		"auditor_id":    auditorID,
		"audit_time":    &now,
		"reject_reason": "",
	})
	if result.Error != nil {
		tx.Rollback()
		utils.InternalServerError(c, "审核更新失败", result.Error)
		return
	}
	if result.RowsAffected == 0 {
		tx.Rollback()
		awardEditConflict(c)
		return
	}

	if err := updateSingleAwardSupplement(tx, award.RegID, award.ID, 4, ""); err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "更新补录关联状态失败", err)
		return
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalServerError(c, "事务提交失败", err)
		return
	}
	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "审核已通过", nil)
}

func RejectAwardAudit(c *gin.Context) {
	idStr := c.Param("id")
	id, _ := strconv.Atoi(idStr)
	userIDVal, _ := c.Get("user_id")
	auditorID := userIDVal.(uint)

	var req struct {
		Reason    string     `json:"reason" binding:"required"`
		UpdatedAt *time.Time `json:"update_time"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "驳回原因必填")
		return
	}

	var award models.Award
	if err := database.DB.WithContext(c.Request.Context()).Preload("Register").First(&award, id).Error; err != nil {
		utils.NotFound(c, "记录不存在")
		return
	}

	if award.Status == awardStatusWithdrawn {
		studentAwardSubmissionConflict(c)
		return
	}
	if award.Status != "draft" {
		utils.BadRequest(c, "该记录已审核，无法重复操作")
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
	tx := database.DB.WithContext(c.Request.Context()).Begin()
	if tx.Error != nil {
		utils.InternalServerError(c, "开启审核事务失败", tx.Error)
		return
	}
	update := tx.Model(&models.Award{}).Where("id = ? AND status = ? AND update_time = ?", award.ID, "draft", award.UpdatedAt)
	update = applyAwardAuditUpdateScope(update, tx, scope)
	result := update.Updates(map[string]interface{}{
		"status":        "rejected",
		"auditor_id":    auditorID,
		"audit_time":    &now,
		"reject_reason": req.Reason,
	})
	if result.Error != nil {
		tx.Rollback()
		utils.InternalServerError(c, "审核更新失败", result.Error)
		return
	}
	if result.RowsAffected == 0 {
		tx.Rollback()
		awardEditConflict(c)
		return
	}

	if err := updateSingleAwardSupplement(tx, award.RegID, award.ID, 5, req.Reason); err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "更新补录关联状态失败", err)
		return
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalServerError(c, "事务提交失败", err)
		return
	}

	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "已驳回", nil)
}

func BatchPassAwardAudit(c *gin.Context) {
	var req struct {
		Versions map[uint]time.Time `json:"versions"`
		IDs      []uint             `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		utils.BadRequest(c, "ids 必填")
		return
	}
	userIDVal, _ := c.Get("user_id")
	auditorID := userIDVal.(uint)

	scope, ok := requireAwardAuditAccess(c, req.IDs)
	if !ok {
		return
	}

	now := time.Now()
	tx := database.DB.WithContext(c.Request.Context()).Begin()
	if tx.Error != nil {
		utils.InternalServerError(c, "开启审核事务失败", tx.Error)
		return
	}
	if !checkPassDuplicates(c, tx, scope, req.IDs, "", true) {
		return
	}
	if !requireAwardAuditVersions(c, tx, req.IDs, req.Versions) {
		return
	}
	update := tx.Model(&models.Award{}).Where("id IN ? AND status = ?", req.IDs, "draft")
	update = applyAwardAuditUpdateScope(update, tx, scope)
	result := update.Updates(map[string]interface{}{
		"status":        "approved",
		"auditor_id":    auditorID,
		"audit_time":    &now,
		"reject_reason": "",
	})
	if result.Error != nil {
		tx.Rollback()
		utils.InternalServerError(c, "批量更新失败", result.Error)
		return
	}
	if scope.IsCollegeAdmin() && result.RowsAffected != int64(len(req.IDs)) {
		tx.Rollback()
		awardEditConflict(c)
		return
	}
	if result.RowsAffected == 0 {
		tx.Rollback()
		utils.BadRequest(c, "没有可审核的记录（可能已审核或不存在）")
		return
	}

	var awards []models.Award
	if err := tx.Where("id IN ?", req.IDs).Find(&awards).Error; err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "查询关联报名失败", err)
		return
	}
	for _, a := range awards {
		if err := updateSingleAwardSupplement(tx, a.RegID, a.ID, 4, ""); err != nil {
			tx.Rollback()
			utils.InternalServerError(c, "更新补录关联状态失败", err)
			return
		}
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalServerError(c, "事务提交失败", err)
		return
	}
	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "批量通过成功", nil)
}

func BatchRejectAwardAudit(c *gin.Context) {
	var req struct {
		Versions map[uint]time.Time `json:"versions"`
		IDs      []uint             `json:"ids" binding:"required"`
		Reason   string             `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		utils.BadRequest(c, "ids 和 reason 必填")
		return
	}
	userIDVal, _ := c.Get("user_id")
	auditorID := userIDVal.(uint)

	scope, ok := requireAwardAuditAccess(c, req.IDs)
	if !ok {
		return
	}

	now := time.Now()
	tx := database.DB.WithContext(c.Request.Context()).Begin()
	if tx.Error != nil {
		utils.InternalServerError(c, "开启审核事务失败", tx.Error)
		return
	}
	if !requireAwardAuditVersions(c, tx, req.IDs, req.Versions) {
		return
	}
	update := tx.Model(&models.Award{}).Where("id IN ? AND status = ?", req.IDs, "draft")
	update = applyAwardAuditUpdateScope(update, tx, scope)
	result := update.Updates(map[string]interface{}{
		"status":        "rejected",
		"auditor_id":    auditorID,
		"audit_time":    &now,
		"reject_reason": req.Reason,
	})
	if result.Error != nil {
		tx.Rollback()
		utils.InternalServerError(c, "批量更新失败", result.Error)
		return
	}
	if scope.IsCollegeAdmin() && result.RowsAffected != int64(len(req.IDs)) {
		tx.Rollback()
		awardEditConflict(c)
		return
	}
	if result.RowsAffected == 0 {
		tx.Rollback()
		utils.BadRequest(c, "没有可审核的记录（可能已审核或不存在）")
		return
	}

	var awards []models.Award
	if err := tx.Where("id IN ?", req.IDs).Find(&awards).Error; err != nil {
		tx.Rollback()
		utils.InternalServerError(c, "查询关联报名失败", err)
		return
	}
	for _, a := range awards {
		if err := updateSingleAwardSupplement(tx, a.RegID, a.ID, 5, req.Reason); err != nil {
			tx.Rollback()
			utils.InternalServerError(c, "更新补录关联状态失败", err)
			return
		}
	}

	if err := tx.Commit().Error; err != nil {
		utils.InternalServerError(c, "事务提交失败", err)
		return
	}
	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "批量驳回成功", nil)
}

// Keep award participants separate from the original registration.
func saveStudentAwardMembers(tx *gorm.DB, awardID, regID uint, members []models.AwardMember) error {
	if err := tx.Unscoped().Where("award_id = ?", awardID).Delete(&models.AwardMember{}).Error; err != nil {
		return err
	}
	for i := range members {
		members[i].AwardID = awardID
		if regID != 0 {
			members[i].RegID = &regID
		}
	}
	if err := tx.Create(&members).Error; err != nil {
		return err
	}
	return tx.Model(&models.Award{}).Where("id = ?", awardID).Update("members_migrated", true).Error
}

func validStudentAwardCategory(category string) bool {
	switch category {
	case "校级", "省部级", "省级", "国家级", "国际级":
		return true
	default:
		return false
	}
}

func validateStudentAwardDetails(kind, category, level string, date time.Time, members []models.RegMemberInfo, advisors []models.AdvisorInfo, remark string) error {
	if kind != "individual" && kind != "team" {
		return errors.New("请选择个人赛或团队赛")
	}
	if kind == "individual" && len(members) != 1 {
		return errors.New("个人赛只能填写本人信息")
	}
	if kind == "team" && len(members) < 2 {
		return errors.New("团队赛必须填写队长和至少一名团队成员")
	}
	if !validStudentAwardCategory(category) {
		return errors.New("请选择有效的获奖类别")
	}
	if level != "特等奖" && level != "一等奖" && level != "二等奖" && level != "三等奖" {
		return errors.New("请选择有效的获奖等级")
	}
	if date.IsZero() {
		return errors.New("请选择获奖时间")
	}
	if len([]rune(remark)) > 2000 {
		return errors.New("备注不能超过2000字")
	}
	// 2026-11-30 修改：指导老师可为空（校外指导老师无法在系统选择）。
	// 只校验已填写的指导老师姓名非空（填了但没填姓名则报错）。
	for _, a := range advisors {
		if strings.TrimSpace(a.Name) == "" || len([]rune(a.Name)) > 100 || len([]rune(a.College)) > 255 {
			return errors.New("指导老师姓名不能为空且不能超过100字，单位不能超过255字")
		}
	}
	seen := map[string]bool{}
	for _, m := range members {
		if seen[m.StudentID] {
			return errors.New("参赛成员不能重复")
		}
		seen[m.StudentID] = true
	}
	return nil
}
