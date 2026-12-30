package controllers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"CompeManage_backend/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestHomeCompetitionStatsMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	college := models.College{Name: "统计测试学院", IsValid: true}
	require.NoError(t, db.Create(&college).Error)
	managers := []models.User{{Username: "HOME-MANAGER", IdentityType: "staff"}, {Username: "HOME-OTHER", IdentityType: "staff"}}
	require.NoError(t, db.Create(&managers).Error)
	now := time.Now().Truncate(time.Second)
	past, cutoff, end := now.Add(-time.Minute), now.Add(time.Minute), now.Add(time.Hour)
	for i := range 101 {
		comp := models.CompDirectory{CompCode: fmt.Sprintf("HOME-%03d", i), CompName: fmt.Sprintf("赛事 %d", i+1), Year: now.Year(), ManagerID: managers[0].ID}
		regEnd := past
		if i == 0 {
			comp.ManagerID, comp.CollegeID, regEnd = managers[1].ID, &college.ID, cutoff
			comp.CreatedAt = now.Add(-time.Hour)
		}
		require.NoError(t, db.Create(&comp).Error)
		detail := models.CompDetail{CompID: comp.ID, CompStartTime: past.Add(-time.Hour), CompEndTime: end,
			RegStartTime: past.Add(-time.Hour), RegEndTime: regEnd, SubmitStartTime: past, SubmitEndTime: end,
			ReviewStartTime: end, ReviewEndTime: end, Track: "[]", AwardHierarchy: "[]"}
		require.NoError(t, db.Create(&detail).Error)
	}
	require.NoError(t, db.Create(&models.CompDirectory{CompCode: "NO-CONFIG", CompName: "未设置报名", Year: now.Year(), ManagerID: managers[1].ID, Status: 1}).Error)

	for _, tc := range []struct {
		role          string
		userID        uint
		managed       *uint
		open, ongoing int
	}{
		{"school_admin", 1, nil, 1, 101},
		{"student", 12, nil, 1, 101},
		{"college_admin", 12, &college.ID, 1, 1},
		{"competition_manager", managers[0].ID, nil, 0, 100},
	} {
		_, w, c := buildGET("/api/comp/home-stats")
		c.Set("user_id", tc.userID)
		c.Set("role_code", tc.role)
		if tc.managed != nil {
			c.Set("managed_college_id", tc.managed)
		}
		GetHomeCompetitionStats(c)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var result struct {
			Data struct {
				Open      int `json:"registration_open"`
				Ongoing   int
				Deadlines []struct{ ID uint }
			}
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		require.Equal(t, tc.open, result.Data.Open, tc.role)
		require.Equal(t, tc.ongoing, result.Data.Ongoing, tc.role)
		require.Len(t, result.Data.Deadlines, tc.open, tc.role)
		if tc.open > 0 {
			require.EqualValues(t, 1, result.Data.Deadlines[0].ID)
		}
	}
	_, w, c := buildGET("/api/comp/list?page=1&page_size=10&is_reg=true&status=ongoing")
	c.Set("user_id", uint(12))
	c.Set("role_code", "student")
	GetCompetitionList(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"total":1`)
}

func TestSummaryUniqueAwardStudentsMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Summary{}))
	manager := models.User{Username: "SUMMARY-MANAGER", IdentityType: "staff"}
	require.NoError(t, db.Create(&manager).Error)
	comp := models.CompDirectory{CompCode: "SUMMARY-P2", CompName: "赛事总结", Year: 2026, ManagerID: manager.ID}
	require.NoError(t, db.Create(&comp).Error)
	reg := models.Register{CompID: comp.ID, LeaderID: 1, Status: 4, AdvisorInfo: "[]"}
	require.NoError(t, db.Create(&reg).Error)
	students := []models.User{{Username: "1"}, {Username: "2"}, {Username: "3"}, {Username: "4"}, {Username: "5"}}
	require.NoError(t, db.Create(&students).Error)
	for _, student := range students {
		require.NoError(t, db.Create(&models.RegMember{RegID: reg.ID, StudentID: student.Username}).Error)
	}
	for i, grade := range []string{"一等奖", "二等奖"} {
		award := models.Award{CompID: comp.ID, ProjectName: "测试项目", AwardCategory: "省级",
			AwardName: grade, AwardLevel: "省级" + grade, Status: "approved", AdvisorInfo: "[]"}
		require.NoError(t, db.Create(&award).Error)
		for _, student := range students[:[]int{5, 2}[i]] {
			require.NoError(t, db.Create(&models.AwardMember{AwardID: award.ID, StudentID: student.ID, StudentNumber: student.Username}).Error)
		}
	}
	summary := func() string {
		_, w, c := buildGET("/api/summary/detail/1")
		c.Params = gin.Params{{Key: "id", Value: "1"}}
		c.Set("role_code", "school_admin")
		c.Set("user_id", uint(1))
		GetSummaryDetail(c)
		require.Equal(t, 200, w.Code, w.Body.String())
		return w.Body.String()
	}
	body := summary()
	require.Contains(t, body, `"award_total":2`)
	require.Contains(t, body, `"award_appearances":7`)
	require.Contains(t, body, `"award_student_count":5`)
	require.Contains(t, body, `"not_awarded_count":0`)
	require.NoError(t, db.Where("reg_id = ? AND username = '5'", reg.ID).Delete(&models.RegMember{}).Error)
	require.Contains(t, summary(), `"not_awarded_count":null`)
}

func TestReviewZeroScoreMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.ReviewTask{}, &models.ReviewRecord{}))
	task := models.ReviewTask{CompID: 100, ExpertID: 100}
	require.NoError(t, db.Create(&task).Error)
	for index, tc := range []struct {
		score string
		valid bool
	}{{"", false}, {"null", false}, {"-1", false}, {"0", true}, {"0.1", true}, {"100", true}, {"101", false}} {
		record := models.ReviewRecord{CompID: task.CompID, ExpertID: 100, TaskID: task.ID, RegID: uint(index + 1)}
		require.NoError(t, db.Create(&record).Error)
		invoke := func(handler gin.HandlerFunc, method string, expect int) {
			fields := fmt.Sprintf(`{"record_id":%d}`, record.ID)
			if tc.score != "" {
				fields = fmt.Sprintf(`{"record_id":%d,"score":%s}`, record.ID, tc.score)
			}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(method, "/api/review/submit", bytes.NewBufferString(fields))
			c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(record.ID)}}
			c.Set("user_id", uint(100))
			handler(c)
			require.Equal(t, expect, w.Code, "score=%q method=%s body=%s", tc.score, method, w.Body.String())
		}
		expect := http.StatusBadRequest
		if tc.valid {
			expect = http.StatusOK
		}
		invoke(SubmitReview, http.MethodPost, expect)
		require.NoError(t, db.First(&record, record.ID).Error)
		if tc.valid {
			require.Equal(t, tc.score, fmt.Sprint(*record.Score))
		} else {
			require.Nil(t, record.Score)
		}
		before := 89.0
		require.NoError(t, db.Model(&record).Updates(map[string]any{"status": 1, "score": before}).Error)
		invoke(UpdateReview, http.MethodPut, expect)
		require.NoError(t, db.First(&record, record.ID).Error)
		if tc.valid {
			require.Equal(t, tc.score, fmt.Sprint(*record.Score))
		} else {
			require.Equal(t, before, *record.Score)
		}
	}

	first := models.User{Username: "REVIEW-A", IdentityType: "staff"}
	second := models.User{Username: "REVIEW-B", IdentityType: "staff"}
	require.NoError(t, db.Create(&first).Error)
	require.NoError(t, db.Create(&second).Error)
	comp := models.CompDirectory{CompCode: "REVIEW-P2", CompName: "评分统计", Year: 2026, ManagerID: first.ID}
	require.NoError(t, db.Create(&comp).Error)
	work := models.Register{CompID: comp.ID, LeaderID: first.ID, TeamName: "作品", AdvisorInfo: "[]", Status: 1, WorkAttachmentUrl: "/static/work.pdf"}
	require.NoError(t, db.Create(&work).Error)
	tasks := []models.ReviewTask{{CompID: comp.ID, ExpertID: first.ID}, {CompID: comp.ID, ExpertID: second.ID}}
	require.NoError(t, db.Create(&tasks).Error)
	zero, hundred := 0.0, 100.0
	records := []models.ReviewRecord{
		{CompID: comp.ID, ExpertID: first.ID, TaskID: tasks[0].ID, RegID: work.ID, Score: &zero, Status: 1},
		{CompID: comp.ID, ExpertID: second.ID, TaskID: tasks[1].ID, RegID: work.ID},
	}
	require.NoError(t, db.Create(&records).Error)
	ranks, complete, err := rankedReviewWorks(db, comp.ID)
	require.NoError(t, err)
	require.False(t, complete)
	require.Equal(t, zero, *ranks[0].AvgScore)
	require.Len(t, ranks[0].Scores, 1)
	require.NoError(t, db.Model(&records[1]).Updates(map[string]any{"score": hundred, "status": 1}).Error)
	ranks, complete, err = rankedReviewWorks(db, comp.ID)
	require.NoError(t, err)
	require.True(t, complete)
	require.Equal(t, 50.0, *ranks[0].AvgScore)
}

func TestSupplementRegistrationIsolationMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	student := models.User{Username: "SUPPLEMENT", IdentityType: "student"}
	admin := models.User{Username: "ADMIN", IdentityType: "staff"}
	require.NoError(t, db.Create(&student).Error)
	require.NoError(t, db.Create(&admin).Error)
	comp := models.CompDirectory{CompCode: "FLOW-P2", CompName: "审核统计", Year: 2026, ManagerID: admin.ID}
	require.NoError(t, db.Create(&comp).Error)
	now := time.Now()
	ordinary := models.Register{CompID: comp.ID, LeaderID: admin.ID, AdvisorInfo: "[]"}
	supplement := models.Register{CompID: comp.ID, LeaderID: student.ID, AdvisorInfo: "[]", Status: 4, SupplementTime: &now}
	require.NoError(t, db.Create(&ordinary).Error)
	require.NoError(t, db.Create(&supplement).Error)
	require.NoError(t, db.Create(&models.RegMember{RegID: supplement.ID, StudentID: student.Username}).Error)
	awards := []models.Award{
		{CompID: comp.ID, RegID: supplement.ID, Status: "approved", Source: "supplement", AdvisorInfo: "[]"},
		{CompID: comp.ID, RegID: supplement.ID, Status: "draft", Source: "supplement", AdvisorInfo: "[]", SubmittedBy: &student.ID},
		{CompID: comp.ID, RegID: ordinary.ID, Status: "draft", Source: "supplement", AdvisorInfo: "[]"},
	}
	require.NoError(t, db.Create(&awards).Error)
	invoke := func(handler gin.HandlerFunc, fields any, id, actor uint, role string, status int) {
		payload, err := json.Marshal(fields)
		require.NoError(t, err)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/", bytes.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(id)}}
		c.Set("role_code", role)
		c.Set("user_id", actor)
		c.Set("permission_codes", []string{"reg:config:edit"})
		handler(c)
		require.Equal(t, status, w.Code, w.Body.String())
	}
	regStart, regEnd := now.Add(-time.Hour), now.Add(time.Hour)
	audit := 0
	invoke(SaveRegConfig, ConfigReq{CompID: comp.ID, NeedRegAudit: &audit, RegStartTime: &regStart, RegEndTime: &regEnd}, comp.ID, admin.ID, "school_admin", 200)
	require.NoError(t, db.First(&ordinary, ordinary.ID).Error)
	require.EqualValues(t, 1, ordinary.Status)
	require.NoError(t, db.First(&awards[1], awards[1].ID).Error)
	require.Equal(t, "draft", awards[1].Status)

	invoke(WithdrawStudentAward, gin.H{"update_time": awards[1].UpdatedAt}, awards[1].ID, student.ID, "student", 200)
	require.NoError(t, db.First(&awards[1], awards[1].ID).Error)
	require.Equal(t, awardStatusWithdrawn, awards[1].Status)
	require.NoError(t, db.First(&awards[0], awards[0].ID).Error)
	require.Equal(t, "approved", awards[0].Status)
	invoke(RevokeAwardAudit, gin.H{"reason": "核对", "update_time": awards[0].UpdatedAt}, awards[0].ID, admin.ID, "school_admin", 200)
	require.NoError(t, db.First(&supplement, supplement.ID).Error)
	require.EqualValues(t, 4, supplement.Status)

	invoke(RejectAwardAudit, gin.H{"reason": "核对"}, awards[2].ID, admin.ID, "school_admin", 200)
	require.NoError(t, db.First(&ordinary, ordinary.ID).Error)
	require.EqualValues(t, 1, ordinary.Status)
	invoke(SubmitWork, gin.H{"reg_id": supplement.ID, "work_attachment_url": "/static/work.pdf"}, 0, student.ID, "student", 400)
}
