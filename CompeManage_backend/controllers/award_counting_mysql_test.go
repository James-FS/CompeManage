package controllers

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"CompeManage_backend/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func TestAwardCountingMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Summary{}, &models.CompDeclaration{}))
	students := []models.User{{Username: "001", Realname: "甲", College: "甲院", IdentityType: "student"}, {Username: "002", Realname: "乙", College: "乙院", IdentityType: "student"}}
	require.NoError(t, db.Create(&students).Error)
	comp := models.CompDirectory{Year: 2026, CompCode: "COUNT1", CompName: "计数赛", CompLevel: "国家级", ManagerID: students[0].ID}
	require.NoError(t, db.Create(&comp).Error)
	month := time.Date(2026, 5, 1, 0, 0, 0, 0, time.Local)
	add := func(cat, grade, status string, members ...int) models.Award {
		t.Helper()
		date := month
		a := models.Award{CompID: comp.ID, ProjectName: "同项目", Track: "创新", AwardCategory: cat, AwardName: grade, AwardLevel: cat + grade, AwardTime: &date, Status: status, AdvisorInfo: "[]"}
		require.NoError(t, db.Create(&a).Error)
		for _, i := range members {
			s := students[i]
			require.NoError(t, db.Create(&models.AwardMember{AwardID: a.ID, StudentID: s.ID, Name: s.Realname, StudentNumber: s.Username, College: s.College}).Error)
		}
		return a
	}
	get := func(h gin.HandlerFunc, path string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", path, nil)
		c.Set("user_id", students[0].ID)
		c.Set("role_code", "school_admin")
		h(c)
		require.Equal(t, 200, w.Code, w.Body.String())
		return w.Body.Bytes()
	}
	report := func(query string) *excelize.File {
		t.Helper()
		f, err := excelize.OpenReader(bytes.NewReader(get(ExportAwardReport, "/api/award/export/report?year=2026"+query)))
		require.NoError(t, err)
		t.Cleanup(func() { f.Close() })
		return f
	}
	add("国家级", "一等奖", "approved", 0, 1)
	add("省级", "一等奖", "approved", 0, 1)
	legacy := add("省级", "二等奖", "1", 0, 1)
	require.NoError(t, db.Model(&legacy).Updates(map[string]any{"award_category": "", "award_name": ""}).Error)
	add("省级", "二等奖", "approved", 1, 0)
	for _, status := range []string{"withdrawn", "rejected", "draft", "pending"} {
		add("国家级", "三等奖", status, 0)
	}
	deleted := add("国家级", "特等奖", "approved", 0)
	require.NoError(t, db.Delete(&deleted).Error)
	t.Run("每个奖项按实际类别统计一次", func(t *testing.T) {
		f := report("")
		for cell, want := range map[string]string{"G3": "1", "H3": "0", "K3": "1", "L3": "1", "U3": "3"} {
			require.Equal(t, want, exportCell(t, f, "汇总表", cell), cell)
		}
		require.Equal(t, "3", exportCell(t, f, "附件1", "A6"))
		require.Empty(t, exportCell(t, f, "附件1", "A7"))
		require.Equal(t, "6", exportCell(t, f, "附件2", "A8"))
		require.Empty(t, exportCell(t, f, "附件2", "A9"))
		require.Contains(t, exportCell(t, f, "附件1", "A16"), "逐项")
		require.Equal(t, "3", exportCell(t, f, "赛道明细", "C4"))
	})
	t.Run("看板和趋势", func(t *testing.T) {
		var overview struct {
			Data struct {
				Summary map[string]int64
				Trend   struct{ Awards []int }
			}
		}
		require.NoError(t, json.Unmarshal(get(GetStatisticsDashboard, "/api/statistics/dashboard?include_competition_stats=false"), &overview))
		require.EqualValues(t, 3, overview.Data.Summary["total_awards"])
		require.EqualValues(t, 6, overview.Data.Summary["total_award_students"])
		want := 0
		if time.Now().Format("2006-01") == month.Format("2006-01") {
			want = 3
		}
		require.Equal(t, want, overview.Data.Trend.Awards[len(overview.Data.Trend.Awards)-1])
		for _, ranking := range []string{"false", "true"} {
			var page struct{ Data competitionStatsPage }
			require.NoError(t, json.Unmarshal(get(GetDashboardCompetitionStats, "/api/statistics/dashboard/competitions?ranking="+ranking), &page))
			require.Len(t, page.Data.List, 1)
			require.EqualValues(t, 6, page.Data.List[0].AwardCount)
		}
	})
	t.Run("筛选三张表", func(t *testing.T) {
		for _, q := range []string{"&name=" + url.QueryEscape("别的赛"), "&level=" + url.QueryEscape("省级"), "&college=" + url.QueryEscape("乙院")} {
			f := report(q)
			require.Empty(t, exportCell(t, f, "附件1", "A4"))
			require.Empty(t, exportCell(t, f, "附件2", "A3"))
			require.Empty(t, exportCell(t, f, "汇总表", "C3"))
		}
	})
	t.Run("附件按本科生过滤，汇总保留全部学生和级别", func(t *testing.T) {
		require.NoError(t, db.Model(&students[1]).Update("identity_type", "postgraduate").Error)
		t.Cleanup(func() { require.NoError(t, db.Model(&students[1]).Update("identity_type", "student").Error) })
		grad := add("省级", "三等奖", "approved", 1)
		school := add("校级", "一等奖", "approved", 0)
		t.Cleanup(func() { require.NoError(t, db.Delete(&[]models.Award{grad, school}).Error) })
		f := report("")
		require.Equal(t, "5", exportCell(t, f, "汇总表", "U3"))
		require.Equal(t, "1", exportCell(t, f, "汇总表", "M3"))
		require.Equal(t, "1", exportCell(t, f, "汇总表", "R3"))
		require.Equal(t, "甲", exportCell(t, f, "附件1", "G4"))
		require.Empty(t, exportCell(t, f, "附件1", "A7"))
		require.Equal(t, "001", exportCell(t, f, "附件2", "C5"))
		require.Empty(t, exportCell(t, f, "附件2", "A6"))
	})
	t.Run("按获奖时间跨届统计并区分省部级", func(t *testing.T) {
		past := add("省级", "三等奖", "approved", 0)
		require.NoError(t, db.Model(&past).Update("award_time", month.AddDate(-1, 0, 0)).Error)
		priorComp := models.CompDirectory{Year: 2025, CompCode: "COUNT3", CompName: "A上届赛事", CompLevel: "省级", ManagerID: students[0].ID}
		require.NoError(t, db.Create(&priorComp).Error)
		ministerial := add("省部级", "特等奖", "approved", 1)
		require.NoError(t, db.Model(&ministerial).Update("comp_id", priorComp.ID).Error)
		t.Cleanup(func() {
			require.NoError(t, db.Delete(&[]models.Award{past, ministerial}).Error)
			require.NoError(t, db.Delete(&priorComp).Error)
		})
		f := report("")
		require.Equal(t, "获奖年份", exportCell(t, f, "赛道明细", "A1"))
		require.Equal(t, "省部级特等奖", exportCell(t, f, "汇总表", "N2"))
		require.Equal(t, "A上届赛事", exportCell(t, f, "汇总表", "C3"))
		require.Equal(t, "1", exportCell(t, f, "汇总表", "N3"))
		require.Equal(t, "0", exportCell(t, f, "汇总表", "J3"))
		require.Equal(t, "3", exportCell(t, f, "汇总表", "U4"))
		require.Equal(t, "省部级特等奖", exportCell(t, f, "附件1", "F4"))
		require.Equal(t, "省部级", exportCell(t, f, "附件2", "J3"))
		require.Equal(t, "7", exportCell(t, f, "附件2", "A9"))
		var data struct {
			Data struct {
				Summary    map[string]int64
				Categories map[string]struct{ Teams, Students int64 } `json:"award_categories"`
			}
		}
		require.NoError(t, json.Unmarshal(get(GetStatisticsDashboard, "/api/statistics/dashboard?year=2026"), &data))
		require.EqualValues(t, 4, data.Data.Summary["total_awards"])
		require.EqualValues(t, 7, data.Data.Summary["total_award_students"])
		require.EqualValues(t, 1, data.Data.Categories["省部级"].Students)
		require.EqualValues(t, 2, data.Data.Categories["省级"].Teams)
		var page struct{ Data competitionStatsPage }
		require.NoError(t, json.Unmarshal(get(GetDashboardCompetitionStats, "/api/statistics/dashboard/competitions?year=2025&ranking=true"), &page))
		require.Len(t, page.Data.List, 1)
		require.Equal(t, comp.ID, page.Data.List[0].ID)
		require.EqualValues(t, 1, page.Data.List[0].AwardCount)
		for _, tc := range []struct {
			handler     gin.HandlerFunc
			sheet, cell string
		}{{ExportAwardProjects, "获奖项目", "F4"}, {ExportAwardStudents, "获奖学生", "J3"}} {
			book, err := excelize.OpenReader(bytes.NewReader(get(tc.handler, "/?year=2026")))
			require.NoError(t, err)
			require.Contains(t, exportCell(t, book, tc.sheet, tc.cell), "省部级")
			require.NoError(t, book.Close())
		}
	})
	t.Run("同名不同团队和赛道分别统计", func(t *testing.T) {
		add("国家级", "一等奖", "approved", 0)
		other := add("国家级", "一等奖", "approved", 0, 1)
		require.NoError(t, db.Model(&other).Update("track", "创意").Error)
		f := report("")
		require.Equal(t, "5", exportCell(t, f, "汇总表", "U3"))
		require.Equal(t, "9", exportCell(t, f, "附件2", "A11"))
		require.Equal(t, "3", exportCell(t, f, "汇总表", "G3"))
	})
	t.Run("同名同级别的不同届次独立汇总", func(t *testing.T) {
		other := models.CompDirectory{Year: 2025, CompCode: "COUNT2", CompName: comp.CompName, CompLevel: comp.CompLevel, ManagerID: comp.ManagerID}
		require.NoError(t, db.Create(&other).Error)
		award := add("省级", "三等奖", "approved", 0)
		require.NoError(t, db.Model(&award).Update("comp_id", other.ID).Error)
		f, err := excelize.OpenReader(bytes.NewReader(get(ExportAwardReport, "/api/award/export/report")))
		require.NoError(t, err)
		defer f.Close()
		require.Equal(t, "1", exportCell(t, f, "汇总表", "U3"))
		require.Equal(t, comp.CompName, exportCell(t, f, "汇总表", "C4"))
		require.Equal(t, "2", exportCell(t, f, "附件1", "A5"))
		require.Equal(t, "2", exportCell(t, f, "赛道明细", "C3"))
	})
}

func TestAwardReviewMembersMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	users := []models.User{{Username: "001", Realname: "甲", IdentityType: "student"}, {Username: "002", Realname: "乙", IdentityType: "student"}}
	require.NoError(t, db.Create(&users).Error)
	comp := models.CompDirectory{Year: 2026, CompCode: "REVIEW", CompName: "评审赛", CompLevel: "国家级", ManagerID: users[0].ID}
	require.NoError(t, db.Create(&comp).Error)

	require.NoError(t, db.AutoMigrate(&models.ReviewRecord{}))
	now := time.Now().Add(-time.Hour)
	require.NoError(t, db.Create(&models.CompDetail{CompID: comp.ID, CompStartTime: now, CompEndTime: now, RegStartTime: now, RegEndTime: now, SubmitStartTime: now, SubmitEndTime: now, ReviewStartTime: now, ReviewEndTime: now, Track: "[]", AwardHierarchy: `["一等奖"]`, ParticipantType: 2}).Error)
	reg := models.Register{CompID: comp.ID, LeaderID: users[0].ID, TeamName: "获奖团队", AdvisorInfo: "[]"}
	require.NoError(t, db.Create(&reg).Error)
	for i, u := range users {
		require.NoError(t, db.Create(&models.RegMember{RegID: reg.ID, Name: u.Realname, StudentID: u.Username, College: u.College, IsLeader: i == 0}).Error)
	}
	score := 95.0
	require.NoError(t, db.Create(&models.ReviewRecord{CompID: comp.ID, RegID: reg.ID, TaskID: 1, ExpertID: users[1].ID, Status: 1, Score: &score}).Error)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/review/result/confirm", bytes.NewBufferString(`{"comp_id":`+strconv.Itoa(int(comp.ID))+`,"award_counts":[{"level":"一等奖","count":1}]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("role_code", "school_admin")
	c.Set("user_id", users[0].ID)
	ConfirmReviewResult(c)
	require.Equal(t, 200, w.Code)

	var award models.Award
	require.NoError(t, db.Preload("Members").First(&award).Error)
	require.Len(t, award.Members, 2)
	require.Equal(t, "获奖团队", award.ProjectName)
	require.Equal(t, "国家级", award.AwardCategory)
	require.Equal(t, "一等奖", award.AwardName)
}

func TestAwardBatchDuplicateMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	require.NoError(t, db.Create(&[]models.User{{Username: "001", IdentityType: "student"}, {Username: "002", IdentityType: "student"}}).Error)
	comp := models.CompDirectory{CompCode: "DUP", CompName: "导入赛", ManagerID: 1, Year: currentUnifiedAwardYear()}
	require.NoError(t, db.Create(&comp).Error)
	row := func(key, ids, category, grade string) AwardImportRow {
		return AwardImportRow{CompName: comp.CompName, ImportRowKey: key, MemberStudentIDs: &ids, ProjectName: "同项目", Track: "创新", AwardMonth: "2026-05", Category: category, AwardName: grade}
	}
	input := []AwardImportRow{row("a", "001、002", "省级", "一等奖"), row("b", "002,001", "省级", "金奖"), row("c", "001、002", "国家级", "一等奖"), row("d", "001、002", "省级", "二等奖")}
	body, err := json.Marshal(gin.H{"rows": input})
	require.NoError(t, err)
	for _, handler := range []gin.HandlerFunc{PreviewUnifiedAwardImport, ImportUnifiedAward} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/award/import/unified", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("user_id", uint(1))
		c.Set("role_code", "school_admin")
		handler(c)
		require.Equal(t, 200, w.Code, w.Body.String())
		var result struct {
			Data struct{ Rows []AwardImportRow }
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		require.Len(t, result.Data.Rows, 4)
		require.True(t, result.Data.Rows[1].Duplicate)
		require.False(t, result.Data.Rows[2].Duplicate)
		require.False(t, result.Data.Rows[3].Duplicate)
	}
	var count int64
	require.NoError(t, db.Model(&models.Award{}).Count(&count).Error)
	require.EqualValues(t, 3, count)
}
