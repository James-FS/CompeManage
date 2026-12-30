package controllers

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"CompeManage_backend/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTeamAwardImportMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	for _, number := range []string{"0001", "0002", "0003", "0004", "0005"} {
		require.NoError(t, db.Create(&models.User{Username: number, Realname: "学生" + number, College: "学院", Major: "专业", IdentityType: "student"}).Error)
	}
	comp := models.CompDirectory{CompCode: "TEAM1", CompName: "团队导入", Year: currentUnifiedAwardYear(), ManagerID: 1}
	require.NoError(t, db.Create(&comp).Error)
	makeRow := func(key, members, project, track string) AwardImportRow {
		return AwardImportRow{CompName: comp.CompName, ImportRowKey: key, MemberStudentIDs: &members, ProjectName: project, Track: track, AwardMonth: "2026-10", Category: "省级", AwardName: "一等奖"}
	}
	rows := []AwardImportRow{
		makeRow("first", "0001、0002", "同名", "创新赛道"),
		makeRow("second", "0003,0004", "同名", "创新赛道"),
		makeRow("blank", "0005", "", ""),
		makeRow("invalid", "0005，9999", "", "无效赛道"),
	}
	type result struct {
		Rows     []AwardImportRow `json:"rows"`
		Success  int              `json:"success_count"`
		Existing int              `json:"existing_count"`
	}
	invoke := func(handler gin.HandlerFunc, input []AwardImportRow) result {
		body, err := json.Marshal(gin.H{"rows": input})
		require.NoError(t, err)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/award/import?comp_id=1", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role_code", "school_admin")
		c.Set("user_id", uint(1))
		handler(c)
		require.Equal(t, 200, w.Code, w.Body.String())
		var envelope struct {
			Data result `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
		return envelope.Data
	}
	preview := invoke(PreviewAwardImport, rows)
	require.Len(t, preview.Rows[0].TeamMembers, 2)
	require.Equal(t, "学生0001", preview.Rows[0].TeamMembers[0].Name)
	require.Contains(t, preview.Rows[3].StudentError, "9999")
	require.Contains(t, preview.Rows[2].Error, "请选择团体或个人赛")
	conflicting := rows[0]
	conflicting.ParticipationType = "individual"
	require.Contains(t, invoke(PreviewAwardImport, []AwardImportRow{conflicting}).Rows[0].Error, "恰好有一名")
	rows[2].ParticipationType = "team"
	require.NoError(t, db.First(&comp, comp.ID).Error)
	require.False(t, comp.AwardTracksEnabled)
	failed := invoke(ImportAward, rows[3:])
	require.Zero(t, failed.Success)
	require.NoError(t, db.First(&comp, comp.ID).Error)
	require.False(t, comp.AwardTracksEnabled)
	imported := invoke(ImportAward, rows)
	require.Equal(t, 3, imported.Success)
	require.Equal(t, "failed", imported.Rows[3].ImportStatus)
	require.NoError(t, db.First(&comp, comp.ID).Error)
	require.True(t, comp.AwardTracksEnabled)
	var awards []models.Award
	require.NoError(t, db.Preload("Members").Where("comp_id = ?", comp.ID).Order("id").Find(&awards).Error)
	require.Len(t, awards, 3)
	require.Equal(t, "同名", awards[0].ProjectName)
	require.Equal(t, "同名", awards[1].ProjectName)
	require.Equal(t, "创新赛道", awards[1].Track)
	require.Empty(t, awards[2].ProjectName)
	require.Empty(t, awards[2].Track)
	require.Equal(t, "team", awards[2].ParticipationType)
	for i, expected := range [][]string{{"0001", "0002"}, {"0003", "0004"}, {"0005"}} {
		var actual []string
		for _, member := range awards[i].Members {
			actual = append(actual, member.StudentNumber)
		}
		require.ElementsMatch(t, expected, actual)
	}
	retried := invoke(ImportUnifiedAward, rows)
	require.Equal(t, 0, retried.Success)
	require.Equal(t, 2, retried.Existing)
	require.Contains(t, retried.Rows[2].Error, "参赛项目名称不能为空")
	newUpload := makeRow("new-upload", "0002，0001", "同名", "创新赛道")
	duplicate := invoke(PreviewUnifiedAwardImport, []AwardImportRow{newUpload})
	require.Len(t, duplicate.Rows[0].PossibleDuplicates, 1)
	require.Equal(t, awards[0].ID, duplicate.Rows[0].PossibleDuplicates[0].ID)
	newUpload.DuplicateDecision = "keep"
	newUpload.DuplicateAwardIDs = []uint{awards[0].ID}
	require.Equal(t, 1, invoke(ImportUnifiedAward, []AwardImportRow{newUpload}).Existing)

	pending := models.Award{CompID: comp.ID, ProjectName: awards[0].ProjectName, Track: awards[0].Track, AwardCategory: awards[0].AwardCategory, AwardName: awards[0].AwardName, AwardTime: awards[0].AwardTime, Status: "draft", Source: "supplement", AdvisorInfo: "[]", MembersMigrated: true}
	require.NoError(t, db.Create(&pending).Error)
	for _, member := range awards[0].Members {
		require.NoError(t, db.Create(&models.AwardMember{AwardID: pending.ID, StudentID: member.StudentID, StudentNumber: member.StudentNumber}).Error)
	}
	stale := invoke(ImportUnifiedAward, []AwardImportRow{newUpload})
	require.Zero(t, stale.Success)
	require.Contains(t, stale.Rows[0].Error, "相似获奖记录已变化")
	require.Len(t, stale.Rows[0].PossibleDuplicates, 2)
	newUpload.DuplicateAwardIDs = []uint{awards[0].ID, pending.ID}
	require.Equal(t, 1, invoke(ImportUnifiedAward, []AwardImportRow{newUpload}).Existing)
	require.NoError(t, db.First(&pending, pending.ID).Error)
	require.Equal(t, "draft", pending.Status)
	require.NoError(t, db.Create(&models.Award{CompID: comp.ID, Track: "待审核赛道", Status: "draft", Source: "supplement", AdvisorInfo: "[]"}).Error)
	var listResponse struct {
		Data struct {
			AwardTracks []string `json:"award_tracks"`
			TeamCount   int      `json:"team_count"`
		} `json:"data"`
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/award/comp-awards?comp_id=1&page=1&track=%E5%88%9B%E6%96%B0%E8%B5%9B%E9%81%93", nil)
	c.Set("role_code", "school_admin")
	c.Set("user_id", uint(1))
	GetCompAwards(c)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listResponse))
	require.Equal(t, []string{"创新赛道"}, listResponse.Data.AwardTracks)
	require.Equal(t, 2, listResponse.Data.TeamCount)
}
