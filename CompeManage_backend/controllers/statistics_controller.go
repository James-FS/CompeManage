// statistics_controller.go
package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/logger"
	"CompeManage_backend/middleware"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type competitionStatItem struct {
	ID                uint   `json:"id"`
	CompName          string `json:"comp_name"`
	CompLevel         string `json:"comp_level"`
	CollegeName       string `json:"college_name"`
	RegCount          int64  `json:"reg_count"`           // 普通报名记录数
	AwardCount        int64  `json:"award_count"`         // 获奖人次
	AwardStudentCount int64  `json:"award_student_count"` // 去重获奖学生
	AwardTeamCount    int64  `json:"award_team_count"`
	SummaryStatus     int8   `json:"summary_status"` // 总结状态：0未归档 1已归档
}

type levelDistributionItem struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
}

type collegeRankItem struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
}

type funnelItem struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
}

type todoItem struct {
	Title string `json:"title"`
	Value int64  `json:"value"`
	Path  string `json:"path"`
}

func calcPercent(numerator int64, denominator int64) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(int((float64(numerator)/float64(denominator))*10000)) / 100
}

// GetStatisticsDashboard 统计看板数据聚合接口
func GetStatisticsDashboard(c *gin.Context) {
	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}
	year, ok := awardYear(c)
	if !ok {
		return
	}
	managedCollegeID := uint(0)
	if scope.ManagedCollegeID != nil {
		managedCollegeID = *scope.ManagedCollegeID
	}
	months, _ := strconv.Atoi(c.DefaultQuery("months", "6"))
	if months <= 0 || months > 24 {
		months = 6
	}
	ctx := c.Request.Context()
	includeCompetitionStats := c.Query("include_competition_stats") != "false"
	var cache middleware.CacheRead
	if !scope.IsCollegeAdmin() {
		suffix := fmt.Sprintf("v9:%d:%s:%d:m%d:y%s", scope.UserID, scope.RoleCode, managedCollegeID, months, year)
		if !includeCompetitionStats {
			suffix += ":overview"
		}
		cache = middleware.BeginCacheRead(ctx, middleware.DashboardCache, suffix)
		defer cache.Finish()
	}
	if cache.Value != "" {
		var cachedResp gin.H
		if json.Unmarshal([]byte(cache.Value), &cachedResp) == nil {
			logger.Info("统计看板缓存命中", "cache_key", cache.Key)
			c.JSON(http.StatusOK, cachedResp)
			return
		}
	}
	newCompBase := func() *gorm.DB {
		q := database.DB.WithContext(ctx).Model(&models.CompDirectory{})
		return applyCompetitionScope(q, scope, "comp_directories")
	}

	newRegBase := func() *gorm.DB {
		q := database.DB.WithContext(ctx).Model(&models.Register{}).
			Joins("JOIN comp_directories ON comp_directories.id = registers.comp_id AND comp_directories.delete_time IS NULL")
		return applyCompetitionScope(q, scope, "comp_directories")
	}
	ordinaryRegistrations := func() *gorm.DB {
		return newRegBase().Where("registers.supplement_time IS NULL")
	}

	newAwardBase := func(awardYear string) *gorm.DB {
		q := awardAuditQuery(database.DB.WithContext(ctx)).Where("awards.id IN (?)", countedAwardIDs(database.DB, awardYear))
		return applyCompetitionScope(q, scope, "comp_directories")
	}

	newDeclareBase := func() *gorm.DB {
		q := database.DB.WithContext(ctx).Model(&models.CompDeclaration{})
		switch scope.RoleCode {
		case "school_admin":
			return q
		case "college_admin":
			return q.Where("college_id = ?", *scope.ManagedCollegeID)
		default:
			return q.Where("created_by = ?", scope.UserID)
		}
	}

	var totalCompetitions int64
	if err := newCompBase().Count(&totalCompetitions).Error; err != nil {
		utils.InternalServerError(c, "查询赛事总数失败", err)
		return
	}

	var registrations struct{ Total, Pending, Passed, Supplements int64 }
	if err := newRegBase().Select(`COUNT(CASE WHEN registers.supplement_time IS NULL THEN 1 END) AS total,
		COUNT(CASE WHEN registers.status = 0 AND registers.supplement_time IS NULL THEN 1 END) AS pending,
		COUNT(CASE WHEN registers.status IN (1, 4) AND registers.supplement_time IS NULL THEN 1 END) AS passed,
		COUNT(CASE WHEN registers.supplement_time IS NOT NULL THEN 1 END) AS supplements`).Scan(&registrations).Error; err != nil {
		utils.InternalServerError(c, "查询报名总数失败", err)
		return
	}
	var registrationPassRate *float64
	if registrations.Total > 0 && registrations.Pending == 0 {
		rate := calcPercent(registrations.Passed, registrations.Total)
		registrationPassRate = &rate
	}

	var declarations struct{ Total, Pending int64 }
	type awardCounts struct {
		Teams    int64 `json:"teams"`
		Students int64 `json:"students"`
	}
	var groups []struct {
		AwardCategory, AwardLevel string
		Teams, Students           int64
	}
	var pending struct{ Claims, Proofs int64 }
	var uniqueStudents int64
	var summaries struct{ Ended, Archived int64 }
	if err := errors.Join(
		newDeclareBase().Select("COUNT(*) AS total, COUNT(CASE WHEN declare_status = 1 THEN 1 END) AS pending").Scan(&declarations).Error,
		applyAwardAuditScope(awardAuditQuery(database.DB.WithContext(ctx)), scope, "comp_directories").
			Select(`COUNT(CASE WHEN awards.source='supplement' AND awards.status='draft' THEN 1 END) AS claims,
				COUNT(CASE WHEN awards.source='import' AND awards.status IN ? AND awards.proof_status='pending' THEN 1 END) AS proofs`,
				awardExportFilterStatus()).Scan(&pending).Error,
		newAwardBase(year).Joins(dashboardMemberJoin).
			Select(dashboardAwardCounts+", awards.award_category, awards.award_level").
			Group("awards.award_category, awards.award_level").Scan(&groups).Error,
		newAwardBase(year).Joins(dashboardMemberJoin).Distinct("award_members.student_id").Count(&uniqueStudents).Error,
		newCompBase().Where("comp_directories.status = 2").
			Select(`COUNT(*) AS ended, COUNT(CASE WHEN EXISTS (
				SELECT 1 FROM summaries s WHERE s.comp_id=comp_directories.id AND s.delete_time IS NULL AND s.status=1
			) THEN 1 END) AS archived`).Scan(&summaries).Error,
	); err != nil {
		utils.InternalServerError(c, "查询看板指标失败", err)
		return
	}
	var approved awardCounts
	categories := map[string]awardCounts{"国家级": {}, "省部级": {}, "省级": {}, "校级": {}}
	for _, g := range groups {
		name := awardCategoryPrefix(g.AwardCategory, g.AwardLevel)
		switch name {
		case "校赛":
			name = "校级"
		case "":
			name = "未分类"
		}
		total := categories[name]
		total.Teams += g.Teams
		total.Students += g.Students
		categories[name] = total
		approved.Teams += g.Teams
		approved.Students += g.Students
	}
	partial := false

	pendingAudits := declarations.Pending + registrations.Pending + pending.Claims + pending.Proofs

	levelRows := make([]levelDistributionItem, 0)
	if err := newCompBase().Select("COALESCE(NULLIF(TRIM(comp_level), ''), '未分类') as name, COUNT(*) as value").
		Group("name").
		Order("value desc").
		Scan(&levelRows).Error; err != nil {
		partial = true
		logger.Error("查询赛事分布失败", "error", err)
		levelRows = []levelDistributionItem{}
	}

	collegeRows := make([]collegeRankItem, 0)
	if err := ordinaryRegistrations().
		Joins("LEFT JOIN users ON users.id = registers.leader_id").
		Select("COALESCE(users.college, '未知学院') as name, COUNT(*) as value").
		Group("users.college").
		Order("value desc").
		Limit(8).
		Scan(&collegeRows).Error; err != nil {
		partial = true
		logger.Error("查询学院报名分布失败", "error", err)
		collegeRows = []collegeRankItem{}
	}

	monthLabels := make([]string, 0, months)
	monthStartMap := make(map[string]time.Time, months)
	now := time.Now()
	firstMonth := time.Date(now.Year(), now.Month()-time.Month(months-1), 1, 0, 0, 0, 0, time.Local)
	nextMonth := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.Local)
	for i := months - 1; i >= 0; i-- {
		m := time.Date(now.Year(), now.Month()-time.Month(i), 1, 0, 0, 0, 0, time.Local)
		key := m.Format("2006-01")
		monthLabels = append(monthLabels, key)
		monthStartMap[key] = m
	}

	regMonthMap := map[string]int64{}
	awardMonthMap := map[string]int64{}

	type monthCount struct {
		Month string `json:"month"`
		Value int64  `json:"value"`
	}

	var regMonthRows []monthCount
	regTrendQuery := ordinaryRegistrations().Select("DATE_FORMAT(registers.create_time, '%Y-%m') as month, COUNT(*) as value").
		Where("registers.create_time >= ? AND registers.create_time < ?", firstMonth, nextMonth).
		Group("DATE_FORMAT(registers.create_time, '%Y-%m')")
	if err := regTrendQuery.Scan(&regMonthRows).Error; err != nil {
		partial = true
		logger.Error("查询报名趋势失败", "error", err)
	}
	for _, item := range regMonthRows {
		if _, ok := monthStartMap[item.Month]; ok {
			regMonthMap[item.Month] = item.Value
		}
	}

	var awardMonthRows []monthCount
	// 趋势与报名共用滚动月份范围，按实际获奖月份统计。
	awardTrendQuery := newAwardBase("").Select("DATE_FORMAT(awards.award_time, '%Y-%m') as month, COUNT(*) as value").
		Where("awards.award_time >= ? AND awards.award_time < ?", firstMonth, nextMonth).
		Group("DATE_FORMAT(awards.award_time, '%Y-%m')")
	if err := awardTrendQuery.Scan(&awardMonthRows).Error; err != nil {
		partial = true
		logger.Error("查询获奖趋势失败", "error", err)
	}
	for _, item := range awardMonthRows {
		if _, ok := monthStartMap[item.Month]; ok {
			awardMonthMap[item.Month] = item.Value
		}
	}

	regSeries := make([]int64, 0, len(monthLabels))
	awardSeries := make([]int64, 0, len(monthLabels))
	for _, month := range monthLabels {
		regSeries = append(regSeries, regMonthMap[month])
		awardSeries = append(awardSeries, awardMonthMap[month])
	}

	funnel := []funnelItem{
		{Name: "已申报", Value: declarations.Total},
		{Name: "已报名", Value: registrations.Total},
		{Name: "已获奖", Value: approved.Teams},
		{Name: "已归档总结", Value: summaries.Archived},
	}

	todos := []todoItem{
		{Title: "赛事申报待审核", Value: declarations.Pending, Path: "/competition/audit"},
		{Title: "报名待审核", Value: registrations.Pending, Path: "/register/audit?status=0"},
		{Title: "获奖待审核", Value: pending.Claims, Path: "/award/audit?source=supplement&status=0"},
		{Title: "导入证明待审核", Value: pending.Proofs, Path: "/award/audit?source=proof&status=0"},
		{Title: "总结待归档", Value: summaries.Ended - summaries.Archived, Path: "/summary/summary-list?summary_status=0"},
	}

	responseData := gin.H{
		"code": 200,
		"msg":  "获取成功",
		"data": gin.H{
			"summary": gin.H{
				"total_competitions":             totalCompetitions,
				"total_registrations":            registrations.Total,
				"total_supplement_registrations": registrations.Supplements,
				"pending_registrations":          registrations.Pending,
				"pending_audits":                 pendingAudits,
				"total_awards":                   approved.Teams,
				"total_award_students":           approved.Students,
				"unique_award_students":          uniqueStudents,
				"registration_pass_rate":         registrationPassRate,
				"ended_competitions":             summaries.Ended,
				"summary_archive_rate":           calcPercent(summaries.Archived, summaries.Ended),
			},
			"award_categories": categories,
			"distributions": gin.H{
				"level":   levelRows,
				"college": collegeRows,
			},
			"trend": gin.H{
				"months":        monthLabels,
				"registrations": regSeries,
				"awards":        awardSeries,
			},
			"funnel": funnel,
			"todos":  todos,
		},
	}
	if includeCompetitionStats {
		compStats := make([]competitionStatItem, 0)
		if err := dashboardCompetitionStats(newCompBase().
			Joins("LEFT JOIN users comp_manager ON comp_manager.id = comp_directories.manager_id AND comp_manager.delete_time IS NULL"), year).Scan(&compStats).Error; err != nil {
			partial = true
			logger.Error("查询单项赛事统计失败", "error", err)
			compStats = []competitionStatItem{}
		}
		responseData["data"].(gin.H)["competition_stats"] = compStats
	} else {
		colleges := make([]string, 0)
		if err := newCompBase().Joins("LEFT JOIN users comp_manager ON comp_manager.id = comp_directories.manager_id AND comp_manager.delete_time IS NULL").
			Distinct("COALESCE(NULLIF(TRIM(comp_manager.college), ''), '未知学院')").
			Pluck("COALESCE(NULLIF(TRIM(comp_manager.college), ''), '未知学院')", &colleges).Error; err != nil {
			partial = true
			logger.Error("查询赛事所属单位失败", "error", err)
		}
		responseData["data"].(gin.H)["competition_colleges"] = colleges
	}

	if partial {
		responseData["data"].(gin.H)["partial"] = true
	} else {
		cache.Store(ctx, responseData, time.Minute)
	}

	// responseData 已经是完整响应信封。与 Redis 缓存命中时直接返回的结构保持一致，
	// 避免缓存未命中时被 utils.Success 再包一层，导致前端读不到 data.summary。
	c.JSON(http.StatusOK, responseData)
}

// 先按赛事汇总再排序。没有有效成员的奖项仍计入项目数，学生人次为零。
const dashboardMemberJoin = "LEFT JOIN award_members ON award_members.award_id = awards.id AND award_members.delete_time IS NULL"
const dashboardAwardCounts = "COUNT(DISTINCT awards.id) AS teams, COUNT(award_members.id) AS students"

func dashboardAwardJoin(q *gorm.DB, year string) *gorm.DB {
	counts := q.Session(&gorm.Session{NewDB: true}).Table("awards").
		Select("awards.comp_id, "+dashboardAwardCounts+", COUNT(DISTINCT award_members.student_id) AS unique_students").
		Joins(dashboardMemberJoin).
		Where("awards.id IN (?)", countedAwardIDs(q, year)).Group("awards.comp_id")
	return q.Joins("LEFT JOIN (?) award_counts ON award_counts.comp_id = comp_directories.id", counts)
}

const dashboardRegistrationCount = `(SELECT COUNT(*) FROM registers
	WHERE registers.comp_id = comp_directories.id AND registers.delete_time IS NULL AND registers.supplement_time IS NULL)`

func dashboardCompetitionStats(q *gorm.DB, year string) *gorm.DB {
	return dashboardAwardJoin(q, year).Select(`comp_directories.id, comp_directories.comp_name, comp_directories.comp_level,
		COALESCE(NULLIF(TRIM(comp_manager.college), ''), '未知学院') AS college_name,
		` + dashboardRegistrationCount + ` AS reg_count,
		COALESCE(award_counts.students, 0) AS award_count,
		COALESCE(award_counts.unique_students, 0) AS award_student_count,
		COALESCE(award_counts.teams, 0) AS award_team_count,
		COALESCE((SELECT status FROM summaries WHERE summaries.comp_id = comp_directories.id
			AND summaries.delete_time IS NULL LIMIT 1), 0) AS summary_status`)
}

type competitionStatsPage struct {
	List  []competitionStatItem `json:"list"`
	Total int64                 `json:"total"`
}

func GetDashboardCompetitionStats(c *gin.Context) {
	scope, ok := requireUserAccessScope(c)
	if !ok {
		return
	}
	page, size := awardListPagination(c.Query("page"), c.Query("page_size"))
	sortColumn := "award_count"
	switch c.Query("sort") {
	case "reg_count":
		sortColumn = "reg_count"
	case "award_team_count":
		sortColumn = "award_team_count"
	case "award_student_count":
		sortColumn = "award_student_count"
	}
	direction := " DESC"
	if c.Query("order") == "ascending" {
		direction = " ASC"
	}

	ctx := c.Request.Context()
	year, ok := awardYear(c)
	if !ok {
		return
	}
	filter := readCompetitionFilters(c)
	ranking := c.Query("ranking") == "true"
	if ranking {
		sortColumn, direction = "award_count", " DESC"
	}
	var cache middleware.CacheRead
	if scope.IsSchoolAdmin() {
		// 校级管理员共享全校统计，其他范围不读写此缓存。
		filters, _ := json.Marshal([]string{filter.name, filter.level, filter.college, year, sortColumn, direction})
		suffix := fmt.Sprintf("competitions:v2:school:%t:%d:%d:%x", ranking, page, size, sha256.Sum256(filters))
		cache = middleware.BeginCacheRead(ctx, middleware.DashboardCache, suffix)
		defer cache.Finish()
		var result competitionStatsPage
		if cache.Value != "" && json.Unmarshal([]byte(cache.Value), &result) == nil {
			utils.Success(c, result)
			return
		}
	}
	db := database.DB.WithContext(ctx).Model(&models.CompDirectory{}).
		Joins("LEFT JOIN users comp_manager ON comp_manager.id = comp_directories.manager_id AND comp_manager.delete_time IS NULL")
	db = applyCompetitionScope(db, scope, "comp_directories")
	db = filter.apply(db, "comp_directories")
	if ranking {
		db = dashboardAwardJoin(db, year).Where("award_counts.students > 0")
	}

	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		utils.InternalServerError(c, "查询赛事统计总数失败", err)
		return
	}
	list := make([]competitionStatItem, 0, size)
	if total > 0 && int64(page-1) <= (total-1)/int64(size) {
		offset := (page - 1) * size
		var query *gorm.DB
		if ranking {
			query = db.Select("comp_directories.id, comp_directories.comp_name, award_counts.students AS award_count")
		} else {
			query = dashboardCompetitionStats(db, year)
		}
		if err := query.Order(sortColumn + direction + ", comp_directories.id ASC").Offset(offset).Limit(size).Scan(&list).Error; err != nil {
			utils.InternalServerError(c, "查询赛事统计失败", err)
			return
		}
	}
	result := competitionStatsPage{List: list, Total: total}
	cache.Store(ctx, result, time.Minute)
	utils.Success(c, result)
}

func invalidateDashboard(ctx context.Context) {
	middleware.InvalidateCaches(ctx, middleware.DashboardCache)
}
