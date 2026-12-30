package controllers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const awardExportApprovedStatus = "approved"
const awardExportLegacyStatus = "1"

func awardExportProjectOrder(awardAlias string) string {
	return fmt.Sprintf("%s.award_time ASC, cd.comp_name ASC, %s.project_name ASC, %s.id ASC", awardAlias, awardAlias, awardAlias)
}

type awardExportMember struct {
	AwardID       uint
	Name, College string
}

func awardMergedLevel(level, category, name string) string {
	if level != "" {
		return level
	}
	return category + name
}

func awardParticipantLabel(pt *int8) string {
	if pt == nil {
		return ""
	}
	switch *pt {
	case 2:
		return "团体"
	case 1:
		return "个人"
	default:
		return ""
	}
}

func awardJoinMembers(members []awardExportMember) (names, collegesJoined string) {
	namesList, collegesList := []string{}, []string{}
	seen := map[string]bool{}
	for _, m := range members {
		if name := strings.TrimSpace(m.Name); name != "" {
			namesList = append(namesList, name)
		}
		college := strings.TrimSpace(m.College)
		if college != "" && !seen[college] {
			seen[college] = true
			collegesList = append(collegesList, college)
		}
	}
	return strings.Join(namesList, "、"), strings.Join(collegesList, "、")
}

// decodeAwardAdvisors 解析指导教师 JSON：兼容数组（奖项表）与单对象（报名表），空值返回 nil。
func decodeAwardAdvisors(raw string) []models.AdvisorInfo {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "[]" {
		return nil
	}
	var list []models.AdvisorInfo
	if err := json.Unmarshal([]byte(raw), &list); err == nil && len(list) > 0 {
		return list
	}
	var single models.AdvisorInfo
	if err := json.Unmarshal([]byte(raw), &single); err == nil && strings.TrimSpace(single.Name) != "" {
		return []models.AdvisorInfo{single}
	}
	return nil
}

// awardExportAdvisors 附件1的指导教师两列：优先奖项自身（导入/编辑写入），
// 为空时回退关联报名的指导教师；姓名按序拼接，学院按出现顺序去重拼接。
func awardExportAdvisors(awardJSON, regJSON string) (names, collegesJoined string) {
	advisors := decodeAwardAdvisors(awardJSON)
	if len(advisors) == 0 {
		advisors = decodeAwardAdvisors(regJSON)
	}
	nameList := []string{}
	seen := map[string]bool{}
	for _, adv := range advisors {
		if name := strings.TrimSpace(adv.Name); name != "" {
			nameList = append(nameList, name)
		}
		college := strings.TrimSpace(adv.College)
		if college != "" && !seen[college] {
			seen[college] = true
			if collegesJoined == "" {
				collegesJoined = college
			} else {
				collegesJoined += "、" + college
			}
		}
	}
	return strings.Join(nameList, "、"), collegesJoined
}

// awardExportAdvisorsFromRows 从多行指导教师数据拼接附件1两列：姓名按序、学院按出现顺序去重。
func awardExportAdvisorsFromRows(rows []models.AwardAdvisor) (names, collegesJoined string) {
	nameList := []string{}
	seen := map[string]bool{}
	for _, row := range rows {
		if name := strings.TrimSpace(row.Name); name != "" {
			nameList = append(nameList, name)
		}
		college := strings.TrimSpace(row.College)
		if college != "" && !seen[college] {
			seen[college] = true
			if collegesJoined == "" {
				collegesJoined = college
			} else {
				collegesJoined += "、" + college
			}
		}
	}
	return strings.Join(nameList, "、"), collegesJoined
}

// 历史学生补录仅保存合并等级；只补全其明确类别，不修改原数据或换算奖项等级。
func awardCategoryPrefix(category, level string) string {
	for _, value := range []string{strings.TrimSpace(category), strings.TrimSpace(level)} {
		for _, prefix := range []string{"国家级", "国际级", "省部级", "省级", "校赛", "校级"} {
			if strings.HasPrefix(value, prefix) {
				return prefix
			}
		}
	}
	return ""
}

func awardExportCategory(category, level string) string {
	prefix := awardCategoryPrefix(category, level)
	switch prefix {
	case "国际级":
		return "国家级"
	case "校级":
		return "校赛"
	}
	return prefix
}

func isReportableAward(category string) bool {
	return category == "国家级" || category == "省部级" || category == "省级"
}

func awardExportGrade(name, level string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	for _, prefix := range []string{"国家级", "国际级", "省部级", "省级", "校赛", "校级"} {
		if strings.HasPrefix(level, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(level, prefix))
		}
	}
	return level
}

func awardExportScope(c *gin.Context) (*UserAccessScope, bool) {
	scope, ok := requireUserAccessScope(c)
	if !ok {
		return nil, false
	}
	switch {
	case scope.IsSchoolAdmin(), scope.IsCollegeAdmin():
		// 校级导全校，院级按提交学院过滤（见导出查询）
	case scope.RoleCode == "competition_manager":
		// 赛事负责人：用于线下盖章上报，仅导出本人所属单位的数据
		var college string
		if err := database.DB.WithContext(c.Request.Context()).Table("users").
			Where("id = ? AND delete_time IS NULL", scope.UserID).
			Pluck("college", &college).Error; err != nil || college == "" {
			utils.Forbidden(c, "赛事负责人未配置所属单位，无法导出")
			return nil, false
		}
		scope.College = college
	default:
		utils.Forbidden(c, "仅校级/院级管理员或赛事负责人可导出")
		return nil, false
	}
	return scope, true
}

// year 按 awards.award_time 的实际获奖年份筛选，留空查全部。
func awardYear(c *gin.Context) (string, bool) {
	return readAwardYear(c, "year")
}

func readAwardYear(c *gin.Context, key string) (string, bool) {
	year := c.Query(key)
	if year == "" {
		return "", true
	}
	valid := len(year) == 4
	for _, r := range year {
		if r < '0' || r > '9' {
			valid = false
		}
	}
	n, err := strconv.Atoi(year)
	if !valid || err != nil || n < 1000 || n > 9999 {
		utils.BadRequest(c, key+" 参数须为4位获奖年份，留空查全部年份")
		return "", false
	}
	return year, true
}

// awardExportUnit 导出人所属单位（附件"单位名称（公章）"自动填写）：
// 优先取本人 users.college；未填写时，赛事负责人复用 scope.College，
// 院级管理员回落其管理学院名称。
func awardExportUnit(c *gin.Context, scope *UserAccessScope) string {
	if scope.IsCollegeAdmin() && scope.ManagedCollegeID != nil {
		var college models.College
		if err := database.DB.WithContext(c.Request.Context()).
			First(&college, *scope.ManagedCollegeID).Error; err == nil {
			return strings.TrimSpace(college.Name)
		}
	}
	var unit string
	_ = database.DB.WithContext(c.Request.Context()).Table("users").
		Where("id = ? AND delete_time IS NULL", scope.UserID).
		Pluck("college", &unit).Error
	unit = strings.TrimSpace(unit)
	if unit == "" {
		unit = strings.TrimSpace(scope.College)
	}
	if unit == "" && scope.ManagedCollegeID != nil {
		var college models.College
		if err := database.DB.WithContext(c.Request.Context()).
			First(&college, *scope.ManagedCollegeID).Error; err == nil {
			unit = college.Name
		}
	}
	return unit
}

func awardExportFilterStatus() []string {
	return []string{awardExportApprovedStatus, awardExportLegacyStatus}
}

// applyAwardExportCompetitionScope keeps downloaded rows within the competitions
// visible to the same role on the award list page.
func applyAwardExportCompetitionScope(q *gorm.DB, scope *UserAccessScope) *gorm.DB {
	if scope == nil {
		return q.Where("1 = 0")
	}
	switch scope.RoleCode {
	case "school_admin":
		return q
	case "college_admin", "competition_manager":
		return applyCompetitionScope(q, scope, "cd")
	default:
		return q.Where("1 = 0")
	}
}

func applyAwardAttachmentScope(q *gorm.DB, scope *UserAccessScope, awardAlias string) *gorm.DB {
	if scope.IsCollegeAdmin() {
		return applyAwardCollegeScope(q, scope, "cd", awardAlias, true)
	}
	return applyAwardExportCompetitionScope(q, scope)
}

// 附件按获奖时保存的姓名和学院填表，人员身份从关联账号核实。
const undergraduateMember = "EXISTS (SELECT 1 FROM users student WHERE student.id = am.student_id AND student.identity_type = 'student')"

func listAwardExportCompetitions(c *gin.Context, scope *UserAccessScope) {
	year, ok := awardYear(c)
	if !ok {
		return
	}
	q := database.DB.WithContext(c.Request.Context()).Table("awards").
		Joins("JOIN comp_directories cd ON cd.id = awards.comp_id AND cd.delete_time IS NULL").
		Where("awards.delete_time IS NULL AND awards.status IN ?", awardExportFilterStatus())
	q = applyAwardAttachmentScope(q, scope, "awards").
		Where("EXISTS (SELECT 1 FROM award_members am WHERE am.award_id = awards.id AND am.delete_time IS NULL AND " + undergraduateMember + ")")
	if year != "" {
		q = q.Where("YEAR(awards.award_time) = ?", year)
	}
	var candidates []struct {
		ID                                  uint
		CompName, AwardCategory, AwardLevel string
	}
	if err := q.Distinct("cd.id, cd.comp_name, awards.award_category, awards.award_level").Order("cd.id DESC").Find(&candidates).Error; err != nil {
		utils.InternalServerError(c, "查询可导出赛事失败", err)
		return
	}
	list := make([]gin.H, 0)
	var lastID uint
	for _, row := range candidates {
		category := awardExportCategory(row.AwardCategory, row.AwardLevel)
		if row.ID == lastID || !isReportableAward(category) {
			continue
		}
		list = append(list, gin.H{"id": row.ID, "comp_name": row.CompName})
		lastID = row.ID
	}
	utils.Success(c, gin.H{"list": list})
}

func awardExportWorkbook(c *gin.Context, kind, year, unit string, rowsByYear map[int][][]interface{}) {
	f, err := buildAwardExportWorkbook(kind, year, unit, rowsByYear)
	if err != nil {
		utils.InternalServerError(c, "生成附件失败", err)
		return
	}
	defer f.Close()
	buffer, err := f.WriteToBuffer()
	if err != nil {
		utils.InternalServerError(c, "生成Excel失败", err)
		return
	}
	label := "获奖项目"
	if kind == "students" {
		label = "获奖学生"
	}
	suffix := "全部获奖年份"
	if year != "" {
		suffix = year + "年"
	}
	filename := url.PathEscape(suffix + "大学生参加省级以上各类竞赛" + label + "一览表（本科生获奖统计）.xlsx")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="award_export_%d.xlsx"; filename*=UTF-8''%s`, time.Now().UnixNano(), filename))
	c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buffer.Bytes())
}

type awardExportFilter struct {
	year   string
	compID uint
	competitionFilters
}

// 先在当前账号可见的获奖记录中去重，再展开为项目和成员。
func (f awardExportFilter) attachmentQuery(q *gorm.DB, scope *UserAccessScope, alias string) *gorm.DB {
	ids := countedAwardIDs(q, f.year).Joins("JOIN comp_directories cd ON cd.id = src.comp_id AND cd.delete_time IS NULL")
	ids = applyAwardAttachmentScope(ids, scope, "src")
	return f.apply(q, ids, alias)
}

func (f awardExportFilter) apply(q, ids *gorm.DB, alias string) *gorm.DB {
	if f.compID != 0 {
		ids = ids.Where("src.comp_id = ?", f.compID)
	}
	return f.competitionFilters.apply(q.Where(alias+".id IN (?)", ids), "cd")
}

// 学院是项目属性。先按整支队伍汇总，再筛本科生，保留研究生队长或成员已确认的归属。
func awardReportingCollegeJoin(alias string) string {
	return `LEFT JOIN (
		SELECT m.award_id, COUNT(DISTINCT m.submitted_college_id) AS confirmed_count, MIN(sc.name) AS confirmed_name,
		       COUNT(DISTINCT lc.id) AS leader_count, MIN(lc.name) AS leader_college
		FROM award_members m
		LEFT JOIN colleges sc ON sc.id = m.submitted_college_id
		LEFT JOIN colleges lc ON m.is_leader AND lc.name = m.college AND lc.is_valid = TRUE
		WHERE m.delete_time IS NULL GROUP BY m.award_id
	) reporting ON reporting.award_id = ` + alias + ".id"
}

func awardReportingCollege(alias string) string {
	return fmt.Sprintf(`CASE WHEN reporting.confirmed_count > 0 THEN reporting.confirmed_name
		WHEN %[1]s.source = 'supplement' AND COALESCE(cd.manager_id,0) = 0 THEN reporting.leader_college
		ELSE comp_manager.college END AS comp_college,
		(reporting.confirmed_count > 1 OR (reporting.confirmed_count = 0 AND %[1]s.source = 'supplement'
		 AND COALESCE(cd.manager_id,0) = 0 AND reporting.leader_count > 1)) AS college_conflict`, alias)
}

type awardCollegeConflict uint

func (id awardCollegeConflict) Error() string {
	return fmt.Sprintf("奖项 #%d 存在多个上报学院，请先核对归属", id)
}

func awardExportQueryError(c *gin.Context, message string, err error) {
	if _, ok := err.(awardCollegeConflict); ok {
		utils.Conflict(c, err.Error())
		return
	}
	utils.InternalServerError(c, message, err)
}

// buildAwardProjectRows 查询并构造附件1数据行（按获奖年份分组）。
func buildAwardProjectRows(ctx context.Context, scope *UserAccessScope, filter awardExportFilter) (map[int][][]interface{}, error) {
	managedCollege, err := collegeNameForAwardScope(database.DB.WithContext(ctx), scope)
	if err != nil {
		return nil, err
	}
	q := database.DB.WithContext(ctx).Table("awards").
		Select(`awards.id, awards.project_name, awards.track, awards.award_level, awards.award_category, awards.award_name,
			awards.award_time, awards.advisor_info, r.advisor_info AS reg_advisor_info, cd.comp_name, cd.organizer,
			YEAR(awards.award_time) AS award_year, CASE awards.participation_type
				WHEN 'team' THEN 2 WHEN 'individual' THEN 1
			END AS participant_type, ` + awardReportingCollege("awards")).
		Joins("JOIN comp_directories cd ON cd.id = awards.comp_id AND cd.delete_time IS NULL").
		Joins(awardReportingCollegeJoin("awards")).
		Joins("LEFT JOIN registers r ON r.id = awards.reg_id AND r.delete_time IS NULL").
		Joins("LEFT JOIN users comp_manager ON comp_manager.id = cd.manager_id AND comp_manager.delete_time IS NULL").
		Order(awardExportProjectOrder("awards"))
	q = filter.attachmentQuery(q, scope, "awards")
	var projects []struct {
		ID                                                       uint
		CollegeConflict                                          bool
		ProjectName, Track, AwardLevel, AwardCategory, AwardName string
		AwardTime                                                *time.Time
		CompName, Organizer, CompCollege                         string
		AdvisorInfo, RegAdvisorInfo                              string
		AwardYear                                                int
		ParticipantType                                          *int8
	}
	if err := q.Find(&projects).Error; err != nil {
		return nil, err
	}
	ids := []uint{}
	for _, p := range projects {
		category := awardExportCategory(p.AwardCategory, p.AwardLevel)
		if isReportableAward(category) {
			ids = append(ids, p.ID)
		}
	}
	var advisorRows []models.AwardAdvisor
	if len(ids) > 0 {
		advisorQuery := database.DB.WithContext(ctx).Where("award_id IN ?", ids)
		if err := advisorQuery.Order("award_id ASC, sort ASC, id ASC").Find(&advisorRows).Error; err != nil {
			return nil, err
		}
	}
	advisorsByAward := map[uint][]models.AwardAdvisor{}
	for _, adv := range advisorRows {
		advisorsByAward[adv.AwardID] = append(advisorsByAward[adv.AwardID], adv)
	}

	var members []awardExportMember
	if len(ids) > 0 {
		memberQuery := database.DB.WithContext(ctx).Table("award_members am").
			Select("am.award_id, am.name, am.college").
			Where("am.award_id IN ? AND am.delete_time IS NULL", ids).Where(undergraduateMember)
		if err := memberQuery.Order("am.id ASC").Find(&members).Error; err != nil {
			return nil, err
		}
	}
	membersByAward := map[uint][]awardExportMember{}
	for _, m := range members {
		membersByAward[m.AwardID] = append(membersByAward[m.AwardID], m)
	}
	rows := map[int][][]interface{}{}
	for _, p := range projects {
		category := awardExportCategory(p.AwardCategory, p.AwardLevel)
		if len(membersByAward[p.ID]) == 0 {
			continue
		}
		names, colleges := awardJoinMembers(membersByAward[p.ID])
		month := ""
		if p.AwardTime != nil {
			month = p.AwardTime.Format("2006-01")
		}
		advNames, advColleges := awardExportAdvisorsFromRows(advisorsByAward[p.ID])
		if advNames == "" {
			advNames, advColleges = awardExportAdvisors(p.AdvisorInfo, p.RegAdvisorInfo)
		}
		if p.CollegeConflict {
			return nil, awardCollegeConflict(p.ID)
		}
		reportCollege := strings.TrimSpace(p.CompCollege)
		if scope.IsCollegeAdmin() {
			reportCollege = managedCollege
		}
		rows[p.AwardYear] = append(rows[p.AwardYear], []interface{}{len(rows[p.AwardYear]) + 1, reportCollege, p.CompName, p.ProjectName, p.Organizer, category + awardExportGrade(p.AwardName, p.AwardLevel), names, colleges, advNames, advColleges, month, awardParticipantLabel(p.ParticipantType), awardExportTrack{AwardID: p.ID, Name: p.Track}})
	}
	return rows, nil
}

// buildAwardStudentRows 查询并构造附件2数据行（按获奖年份分组）。
func buildAwardStudentRows(ctx context.Context, scope *UserAccessScope, filter awardExportFilter) (map[int][][]interface{}, error) {
	managedCollege, err := collegeNameForAwardScope(database.DB.WithContext(ctx), scope)
	if err != nil {
		return nil, err
	}
	q := database.DB.WithContext(ctx).Table("award_members am").
		Select("am.student_number, am.name, am.college, am.major, am.remark, a.id AS award_id, a.project_name, a.track, a.award_level, a.award_category, a.award_name, a.award_time, cd.comp_name, YEAR(a.award_time) AS award_year, " + awardReportingCollege("a")).
		Joins("JOIN awards a ON a.id = am.award_id AND a.delete_time IS NULL").
		Joins("JOIN comp_directories cd ON cd.id = a.comp_id AND cd.delete_time IS NULL").
		Joins(awardReportingCollegeJoin("a")).
		Joins("LEFT JOIN users comp_manager ON comp_manager.id = cd.manager_id AND comp_manager.delete_time IS NULL").
		Where("am.delete_time IS NULL").Where(undergraduateMember).
		Order(awardExportProjectOrder("a") + ", am.id ASC")
	q = filter.attachmentQuery(q, scope, "a")
	var list []struct {
		AwardID                                                                                        uint
		Track                                                                                          string
		StudentNumber, Name, College, Major, Remark, ProjectName, AwardLevel, AwardCategory, AwardName string
		AwardTime                                                                                      *time.Time
		CompName                                                                                       string
		AwardYear                                                                                      int
		CollegeConflict                                                                                bool
		CompCollege                                                                                    string
	}
	if err := q.Find(&list).Error; err != nil {
		return nil, err
	}
	rows := map[int][][]interface{}{}
	for _, s := range list {
		category := awardExportCategory(s.AwardCategory, s.AwardLevel)
		if !isReportableAward(category) {
			continue
		}
		month := ""
		if s.AwardTime != nil {
			month = s.AwardTime.Format("2006-01")
		}
		if s.CollegeConflict {
			return nil, awardCollegeConflict(s.AwardID)
		}
		reportCollege := strings.TrimSpace(s.CompCollege)
		if scope.IsCollegeAdmin() {
			reportCollege = managedCollege
		}
		rows[s.AwardYear] = append(rows[s.AwardYear], []interface{}{len(rows[s.AwardYear]) + 1, reportCollege, s.StudentNumber, s.Name, s.College, s.Major, s.CompName, s.ProjectName, month, category, awardExportGrade(s.AwardName, s.AwardLevel), s.Remark, awardExportTrack{AwardID: s.AwardID, Name: s.Track}})
	}
	return rows, nil
}

func ExportAwardProjects(c *gin.Context) {
	scope, ok := awardExportScope(c)
	if !ok {
		return
	}
	year, ok := awardYear(c)
	if !ok {
		return
	}
	// 2026-12-02 方案A：按赛事筛选（一个赛事一个附件）
	compIDStr := c.Query("comp_id")
	compID := uint(0)
	if compIDStr != "" {
		id, err := strconv.ParseUint(compIDStr, 10, 32)
		if err != nil || id == 0 {
			utils.BadRequest(c, "赛事ID无效")
			return
		}
		compID = uint(id)
	}
	unit := awardExportUnit(c, scope)
	rows, err := buildAwardProjectRows(c.Request.Context(), scope, awardExportFilter{year: year, compID: compID})
	if err != nil {
		awardExportQueryError(c, "查询获奖项目失败", err)
		return
	}
	awardExportWorkbook(c, "projects", year, unit, rows)
}

func ExportAwardStudents(c *gin.Context) {
	scope, ok := awardExportScope(c)
	if !ok {
		return
	}
	year, ok := awardYear(c)
	if !ok {
		return
	}
	// 2026-12-02 方案A：按赛事筛选（一个赛事一个附件）
	compIDStr := c.Query("comp_id")
	compID := uint(0)
	if compIDStr != "" {
		id, err := strconv.ParseUint(compIDStr, 10, 32)
		if err != nil || id == 0 {
			utils.BadRequest(c, "赛事ID无效")
			return
		}
		compID = uint(id)
	}
	unit := awardExportUnit(c, scope)
	rows, err := buildAwardStudentRows(c.Request.Context(), scope, awardExportFilter{year: year, compID: compID})
	if err != nil {
		awardExportQueryError(c, "查询获奖学生失败", err)
		return
	}
	awardExportWorkbook(c, "students", year, unit, rows)
}
