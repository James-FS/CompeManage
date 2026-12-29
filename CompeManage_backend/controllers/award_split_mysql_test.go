package controllers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"CompeManage_backend/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAwardSplitMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	users := []models.User{
		{Username: "A01", IdentityType: "student"}, {Username: "A02", IdentityType: "student"},
		{Username: "A03", IdentityType: "student"}, {Username: "T01", IdentityType: "staff"}, {Username: "T02", IdentityType: "staff"},
	}
	require.NoError(t, db.Create(&users).Error)
	comp := models.CompDirectory{CompName: "测试赛事", CompCode: "SPLIT", Year: currentUnifiedAwardYear(), ManagerID: users[3].ID}
	require.NoError(t, db.Create(&comp).Error)
	now := time.Date(2026, 8, 15, 0, 0, 0, 0, time.Local)
	add := func(name, status, source, grade, track string, people ...int) models.Award {
		t.Helper()
		a := models.Award{CompID: comp.ID, ProjectName: name, Track: track, AwardCategory: "国家级", AwardName: grade, AwardLevel: "国家级" + grade, Status: status, Source: source, AwardTime: &now, AdvisorInfo: "[]", MembersMigrated: true}
		require.NoError(t, db.Create(&a).Error)
		for _, i := range people {
			u := users[i]
			require.NoError(t, db.Create(&models.AwardMember{AwardID: a.ID, StudentID: u.ID, StudentNumber: u.Username}).Error)
		}
		require.NoError(t, db.First(&a, a.ID).Error)
		return a
	}
	invoke := func(handler gin.HandlerFunc, id uint, body any) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(body)
		require.NoError(t, err)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", fmt.Sprintf("/?comp_id=%d", comp.ID), bytes.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(id)}}
		c.Set("user_id", users[3].ID)
		c.Set("role_code", "school_admin")
		handler(c)
		return w
	}
	row := func(name, number string) AwardImportRow {
		return AwardImportRow{CompName: comp.CompName, ProjectName: name, MemberStudentIDs: &number, Track: comp.CompName, Category: "国家级", AwardName: "二等奖", AwardMonth: "2026-08", AdvisorUsernames: "T01 T02"}
	}
	run := func(h gin.HandlerFunc, rows ...AwardImportRow) []AwardImportRow {
		t.Helper()
		w := invoke(h, 0, gin.H{"rows": rows})
		require.Equal(t, 200, w.Code, w.Body.String())
		var r struct {
			Data struct{ Rows []AwardImportRow }
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &r))
		return r.Data.Rows
	}
	t.Run("拆行须确认并可合并到原申报", func(t *testing.T) {
		target := add("拆行", "draft", "supplement", "二等奖", "", 0, 1)
		a, b := row("拆行", "A01"), row("拆行", "A02")
		b.AdvisorUsernames = "T02 T01"
		result := run(ImportUnifiedAward, a, b, row("单独项目", "A03"))
		require.Contains(t, result[0].Error, "团队")
		require.NotEmpty(t, result[1].Error)
		require.Equal(t, "imported", result[2].ImportStatus)
		var n int64
		require.NoError(t, db.Model(&models.Award{}).Where("project_name=?", "拆行").Count(&n).Error)
		require.EqualValues(t, 1, n)
		single := run(PreviewAwardImport, a)[0]
		require.Len(t, single.PossibleDuplicates, 1)
		require.False(t, single.PossibleDuplicates[0].CanMerge)
		combined := row("拆行", "A01、A02")
		full := run(PreviewUnifiedAwardImport, combined)[0]
		require.Len(t, full.PossibleDuplicates, 1)
		require.True(t, full.PossibleDuplicates[0].CanMerge)
		combined.DuplicateDecision = "merge"
		combined.MergeVersion = &target.UpdatedAt
		combined.MergeAwardID = target.ID
		combined.DuplicateAwardIDs = []uint{target.ID}
		require.Equal(t, "imported", run(ImportUnifiedAward, combined)[0].ImportStatus)
		require.NoError(t, db.Model(&models.Award{}).Where("project_name=?", "拆行").Count(&n).Error)
		require.EqualValues(t, 1, n)
	})
	t.Run("个人赛按组确认，人员变化需要重新核对", func(t *testing.T) {
		a, b := row("个人组", "A01"), row("个人组", "A02")
		preview := run(PreviewAwardImport, a, b)
		token := preview[0].SplitGroup
		require.NotEmpty(t, token)
		require.Equal(t, token, preview[1].SplitGroup)
		a.SeparateGroup = token
		b.SeparateGroup = token
		changed := row("个人组", "A03")
		changed.SeparateGroup = token
		res := run(ImportAward, a, b, changed)
		for _, r := range res {
			require.Equal(t, "failed", r.ImportStatus)
		}
		res = run(ImportAward, a, b)
		for _, r := range res {
			require.Equal(t, "imported", r.ImportStatus)
		}
		var count int64
		require.NoError(t, db.Model(&models.Award{}).Where("project_name=? AND participation_type=?", "个人组", "individual").Count(&count).Error)
		require.EqualValues(t, 2, count)
	})
	t.Run("区分不同奖项和老师并保留团队", func(t *testing.T) {
		a, b, c, d := row("奖项组", "A01"), row("奖项组", "A02"), row("奖项组", "A03"), row("奖项组", "A01、A02")
		a.Track, b.Track, c.Track = "个人赛道", "个人赛道", "个人赛道"
		b.Category = "省部级"
		c.AdvisorUsernames = "T02"
		d.Track = "另一赛道"
		res := run(ImportUnifiedAward, a, b, c, d)
		for _, r := range res {
			require.Equal(t, "imported", r.ImportStatus, r.Error)
		}
		var team models.Award
		require.NoError(t, db.Preload("Members").Where("project_name=? AND track=?", "奖项组", d.Track).First(&team).Error)
		require.Equal(t, "team", team.ParticipationType)
		require.Len(t, team.Members, 2)
	})
	t.Run("同批个人行不能重复计入已列团队的成员", func(t *testing.T) {
		single, team := row("同表", "A02"), row("同表", "A01、A02")
		single.Track, team.Track = "", "团队赛道"
		single.AwardMonth, team.AwardMonth = "2026-09", "2026-09"
		res := run(ImportUnifiedAward, single, team)
		require.Contains(t, res[0].Error, "本批团队")
		require.Equal(t, "imported", res[1].ImportStatus, res[1].Error)
	})
	t.Run("同批待审重复时整批暂停", func(t *testing.T) {
		a := add("批次", "draft", "supplement", "二等奖", "A", 0, 1)
		b := add("批次", "draft", "supplement", "二等奖", "A", 0, 1)
		w := invoke(BatchPassAwardAudit, 0, gin.H{"ids": []uint{a.ID, b.ID}})
		require.Equal(t, 409, w.Code, w.Body.String())
		require.NoError(t, db.First(&a, a.ID).Error)
		require.Equal(t, "draft", a.Status)
	})
	t.Run("审核阻止已导入的多条单人记录重计", func(t *testing.T) {
		a := add("审核", "draft", "supplement", "二等奖", "", 0, 1)
		other := add("另一项", "draft", "supplement", "一等奖", "", 2)
		add("审核", "approved", "import", "二等奖", comp.CompName, 0)
		add("审核", "1", "import", "二等奖", comp.CompName, 1)
		batch := invoke(BatchPassAwardAudit, 0, gin.H{"ids": []uint{a.ID, other.ID}})
		require.Equal(t, 409, batch.Code, batch.Body.String())
		require.NoError(t, db.First(&other, other.ID).Error)
		require.Equal(t, "draft", other.Status)
		check := invoke(PassAwardAudit, a.ID, gin.H{"update_time": a.UpdatedAt})
		require.Equal(t, 409, check.Code, check.Body.String())
		var conflict struct{ Data struct{ Token string } }
		require.NoError(t, json.Unmarshal(check.Body.Bytes(), &conflict))
		require.NotEmpty(t, conflict.Data.Token)
		add("审核", "approved", "import", "二等奖", "", 0, 1)
		answer := gin.H{"update_time": a.UpdatedAt, "duplicate_token": conflict.Data.Token}
		changed := invoke(PassAwardAudit, a.ID, answer)
		require.Equal(t, 409, changed.Code)
		require.NoError(t, json.Unmarshal(changed.Body.Bytes(), &conflict))
		answer["duplicate_token"] = conflict.Data.Token
		require.Equal(t, 200, invoke(PassAwardAudit, a.ID, answer).Code)
	})
	t.Run("不同等级和赛道以及撤回记录不拦截", func(t *testing.T) {
		a := add("不同奖", "draft", "supplement", "二等奖", "甲", 0, 1)
		add("不同奖", "approved", "import", "一等奖", "甲", 0)
		add("不同奖", "approved", "import", "二等奖", "乙", 0)
		add("不同奖", "withdrawn", "supplement", "二等奖", "甲", 0)
		add("不同奖", "rejected", "supplement", "二等奖", "甲", 0)
		require.Equal(t, 200, invoke(PassAwardAudit, a.ID, gin.H{"update_time": a.UpdatedAt}).Code)
	})
}
