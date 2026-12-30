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
	t.Run("赛事总结只计整届有效且去重的奖项", func(t *testing.T) {
		// 普通报名在导入获奖后也会标为 4，应保留参赛人数。补录报名单独排除。
		regs := []models.Register{
			{CompID: comp.ID, LeaderID: students[0].ID, Status: 4, AdvisorInfo: "[]"},
			{CompID: comp.ID, LeaderID: students[1].ID, Status: 4, AdvisorInfo: "[]", SupplementTime: &month},
		}
		require.NoError(t, db.Create(&regs).Error)
		for i, r := range regs {
			require.NoError(t, db.Create(&models.RegMember{RegID: r.ID, StudentID: students[i].Username, Name: students[i].Realname}).Error)
		}
		t.Cleanup(func() { require.NoError(t, db.Delete(&regs).Error) })
		var out struct {
			Data struct {
				Participants int             `json:"participant_count"`
				Total        int             `json:"award_total"`
				Stats        []AwardStatItem `json:"award_stats"`
			}
		}
		body := get(func(c *gin.Context) {
			c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(comp.ID))}}
			c.Set("permission_codes", []string{"summary:detail"})
			GetSummaryDetail(c)
		}, "/")
		require.NoError(t, json.Unmarshal(body, &out))
		require.Equal(t, 3, out.Data.Total)
		require.Equal(t, 1, out.Data.Participants)
		got := map[string]int64{}
		for _, s := range out.Data.Stats {
			got[s.Level] = s.Count
		}
		require.Equal(t, map[string]int64{"国家级一等奖": 1, "省级一等奖": 1, "省级二等奖": 1}, got)
	})
	t.Run("看板下钻按获奖年份去重，管理名单保留原记录", func(t *testing.T) {
		require.NoError(t, db.Model(&comp).Update("award_tracks_enabled", true).Error)
		old := add("国家级", "三等奖", "approved", 0)
		require.NoError(t, db.Model(&old).Updates(map[string]any{"award_time": month.AddDate(-1, 0, 0), "track": "往年"}).Error)
		t.Cleanup(func() { require.NoError(t, db.Delete(&old).Error) })
		for _, tc := range []struct {
			query               string
			teams, people, rows int
			tracks              []string
		}{
			{"&award_year=2026&page=1&page_size=2", 3, 6, 2, []string{"创新"}},
			{"&award_year=2026", 3, 6, 3, []string{"创新"}},
			{"&award_year=2025", 1, 1, 1, []string{"往年"}},
			{"&award_year=2026&category=省级&level=二等奖", 1, 2, 1, []string{"创新"}},
			{"&award_year=", 4, 7, 4, []string{"创新", "往年"}},
			{"&award_year=2027", 0, 0, 0, nil},
			{"", 5, 9, 5, []string{"创新", "往年"}},
		} {
			var out struct {
				Data struct {
					TeamCount    int `json:"team_count"`
					StudentCount int `json:"student_count"`
					List         []struct {
						Category string `json:"award_category"`
						Grade    string `json:"award_name"`
					}
					Tracks []string `json:"award_tracks"`
				}
			}
			body := get(GetCompAwards, "/?comp_id="+strconv.Itoa(int(comp.ID))+tc.query)
			require.NoError(t, json.Unmarshal(body, &out))
			require.Equal(t, tc.teams, out.Data.TeamCount, tc.query)
			require.Equal(t, tc.people, out.Data.StudentCount, tc.query)
			require.Len(t, out.Data.List, tc.rows, tc.query)
			for _, row := range out.Data.List {
				require.NotEmpty(t, row.Category)
				require.NotEmpty(t, row.Grade)
			}
			require.ElementsMatch(t, tc.tracks, out.Data.Tracks, tc.query)
		}
		// 每条获奖挂一份测试中不存在的证明，按归档清单核对取到的奖项数。
		require.NoError(t, db.Model(&models.Award{}).Where("comp_id=?", comp.ID).Update("proof_url", "/static/qa-year-missing.pdf").Error)
		t.Cleanup(func() {
			require.NoError(t, db.Model(&models.Award{}).Where("comp_id=?", comp.ID).Update("proof_url", "").Error)
		})
		for _, tc := range []struct {
			query   string
			code    int
			skipped string
		}{
			{"&award_year=2026", 200, "3"}, {"&award_year=2025", 200, "1"}, {"&award_year=", 200, "4"}, {"", 200, "5"}, {"&award_year=2026x", 400, ""},
		} {
			_, w, c := buildGET("/api/award/attachments/download?comp_id=" + strconv.Itoa(int(comp.ID)) + tc.query)
			c.Set("user_id", students[0].ID)
			c.Set("role_code", "school_admin")
			DownloadAwardAttachments(c)
			require.Equal(t, tc.code, w.Code, tc.query)
			require.Equal(t, tc.skipped, w.Header().Get("X-Attachment-Skipped"), tc.query)
		}
	})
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
	require.NoError(t, db.AutoMigrate(&models.ReviewTask{}, &models.ReviewRecord{}))
	users := []models.User{{Username: "001", Realname: "甲", IdentityType: "student"}, {Username: "002", Realname: "乙", IdentityType: "student"}, {Username: "003", Realname: "丙", IdentityType: "student"}, {Username: "004", Realname: "老师", IdentityType: "teacher"}}
	require.NoError(t, db.Create(&users).Error)
	comp := models.CompDirectory{Year: 2026, CompCode: "REVIEW", CompName: "评审赛", CompLevel: "校级", ManagerID: users[3].ID}
	require.NoError(t, db.Create(&comp).Error)
	now := time.Now().Add(-time.Hour)
	require.NoError(t, db.Create(&models.CompDetail{CompID: comp.ID, CompStartTime: now, CompEndTime: now, RegStartTime: now, RegEndTime: now, SubmitStartTime: now, SubmitEndTime: now, ReviewStartTime: now, ReviewEndTime: now, NeedReview: 1, Track: "[]", AwardHierarchy: `["特等奖","一等奖","二等奖"]`, ParticipantType: 2}).Error)
	regs := []models.Register{
		{CompID: comp.ID, LeaderID: users[0].ID, TeamName: "获奖团队", AdvisorInfo: "[]", Track: "A", Status: 1, WorkAttachmentUrl: "a.pdf"},
		{CompID: comp.ID, LeaderID: users[2].ID, TeamName: "其他团队", AdvisorInfo: "[]", Track: "B", Status: 1, WorkAttachmentUrl: "b.pdf"},
	}
	require.NoError(t, db.Create(&regs).Error)
	for i, u := range users[:2] {
		require.NoError(t, db.Create(&models.RegMember{RegID: regs[0].ID, Name: u.Realname, StudentID: u.Username, IsLeader: i == 0}).Error)
	}
	task := models.ReviewTask{CompID: comp.ID, ExpertID: users[3].ID}
	require.NoError(t, db.Create(&task).Error)
	score1, score2 := 95.0, 88.5
	records := []models.ReviewRecord{
		{CompID: comp.ID, RegID: regs[0].ID, TaskID: task.ID, ExpertID: task.ExpertID, Status: 1, Score: &score1},
		{CompID: comp.ID, RegID: regs[1].ID, TaskID: task.ID, ExpertID: task.ExpertID, Status: 1, Score: &score2},
	}
	require.NoError(t, db.Create(&records[0]).Error)
	confirm := func(counts []gin.H) *httptest.ResponseRecorder {
		_, w, c := buildReviewPOSTJSON(gin.H{"comp_id": comp.ID, "award_date": "2025-12-23", "award_category": "国家级", "award_counts": counts})
		c.Set("role_code", "school_admin")
		c.Set("user_id", users[3].ID)
		ConfirmReviewResult(c)
		return w
	}
	plan := []gin.H{{"level": "二等奖", "count": 1}, {"level": "特等奖", "count": 0}, {"level": "一等奖", "count": 1}}
	// 初始化之后补交的作品没有评分记录，仍要阻止发奖。
	w := confirm(plan)
	require.Equal(t, 400, w.Code, w.Body.String())
	require.NoError(t, db.Create(&records[1]).Error)
	for _, counts := range [][]gin.H{
		{}, {{"level": "一等奖", "count": 0}}, {{"level": "一等奖", "count": -1}},
		{{"level": "省级一等奖", "count": 1}}, {{"level": "一等奖", "count": 1}, {"level": "一等奖", "count": 1}},
		{{"level": "一等奖", "count": 3}}, {{"level": "一等奖", "count": 0.5}}, {{"level": "一等奖"}, {"level": "二等奖", "count": 1}},
	} {
		w := confirm(counts)
		require.Equal(t, 400, w.Code, w.Body.String())
	}
	var count int64
	require.NoError(t, db.Model(&models.Award{}).Count(&count).Error)
	require.Zero(t, count)

	_, w, c := buildGET("/api/review/result/list?comp_id=" + strconv.Itoa(int(comp.ID)))
	GetReviewResultList(c)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"all_reviewed":true`)
	require.Contains(t, w.Body.String(), `"award_hierarchy":["特等奖","一等奖","二等奖"]`)

	// 一个成员无法匹配时，整份名单都不能落库。
	missing := models.RegMember{RegID: regs[1].ID, Name: "未匹配", StudentID: "missing"}
	require.NoError(t, db.Create(&missing).Error)
	w = confirm(plan)
	require.Equal(t, 400, w.Code, w.Body.String())
	require.NoError(t, db.Model(&models.Award{}).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Delete(&missing).Error)

	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(3)
	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- confirm(plan).Code }()
	}
	require.ElementsMatch(t, []int{200, 409}, []int{<-codes, <-codes})
	var awards []models.Award
	require.NoError(t, db.Preload("Members").Order("level_rank").Find(&awards).Error)
	require.Len(t, awards, 2)
	require.Len(t, awards[0].Members, 2)
	require.Len(t, awards[1].Members, 1)
	require.Equal(t, "获奖团队", awards[0].ProjectName)
	require.Equal(t, "国家级", awards[0].AwardCategory)
	require.Equal(t, "一等奖", awards[0].AwardName)
	require.Equal(t, 2, awards[0].LevelRank)
	require.Equal(t, "A", awards[0].Track)
	require.Equal(t, "2025-12-23", awards[0].AwardTime.Format(time.DateOnly))
	require.Equal(t, "国家级二等奖", awards[1].AwardLevel)
	require.Equal(t, "B", awards[1].Track)
	require.Equal(t, "team", awards[1].ParticipationType)
	for _, tc := range []struct {
		year string
		want int64
	}{{"2025", 2}, {"2026", 0}} {
		require.NoError(t, db.Table("(?) AS valid", countedAwardIDs(db, tc.year)).Count(&count).Error)
		require.Equal(t, tc.want, count)
	}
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
