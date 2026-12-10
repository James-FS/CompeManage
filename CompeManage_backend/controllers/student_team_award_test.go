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

func TestStudentTeamAwardSubmissionMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	var students []models.User
	for i := 1; i <= 5; i++ {
		students = append(students, models.User{Username: fmt.Sprintf("%05d", i), Realname: fmt.Sprintf("参赛学生%d", i), College: "学院", IdentityType: "student"})
	}
	require.NoError(t, db.Create(&students).Error)
	comp := models.CompDirectory{CompCode: "STA001", CompName: "获奖申报赛", Year: 2026, ManagerID: students[0].ID}
	require.NoError(t, db.Create(&comp).Error)
	proof := models.FileRecord{BizType: "award_cert", FileHash: "0123456789abcdef0123456789abcdef", OriginalName: "团队证明.pdf", UploaderID: students[0].ID, StoragePath: "/static/temp/team-award.pdf"}
	require.NoError(t, db.Create(&proof).Error)
	proofURL := buildDownloadURL(proof.BizType, proof.FileHash, proof.OriginalName)
	makeBody := func(project, track string, roster ...models.User) gin.H {
		members := make([]gin.H, 0, len(roster))
		for i, member := range roster {
			members = append(members, gin.H{"name": member.Realname, "student_id": member.Username, "college": member.College, "phone": "13800000000", "is_leader": i == 0})
		}
		return gin.H{"comp_id": comp.ID, "team_name": project, "track": track, "participation_type": "team", "award_category": "省级", "award_name": "一等奖", "award_level": "省级一等奖", "award_date": "2026-10-12", "proof_url": proofURL, "members": members}
	}
	invoke := func(handler gin.HandlerFunc, actor models.User, method, path string, body gin.H) *httptest.ResponseRecorder {
		payload, err := json.Marshal(body)
		require.NoError(t, err)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, path, bytes.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role_code", "student")
		c.Set("user_id", actor.ID)
		handler(c)
		return w
	}
	submit := func(actor models.User, body gin.H, want int) uint {
		w := invoke(SubmitStudentAwardSupplement, actor, "POST", "/api/award/student/supplement", body)
		require.Equal(t, want, w.Code, w.Body.String())
		if want != http.StatusOK {
			return 0
		}
		var response struct {
			Data struct {
				AwardID uint `json:"award_id"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		return response.Data.AwardID
	}
	blank := makeBody("", "", students[1], students[0])
	submit(students[0], blank, http.StatusBadRequest)
	whitespace := makeBody(" \t\n ", "", students[1], students[0])
	whitespaceResponse := invoke(SubmitStudentAwardSupplement, students[0], "POST", "/api/award/student/supplement", whitespace)
	require.Equal(t, http.StatusBadRequest, whitespaceResponse.Code, whitespaceResponse.Body.String())
	require.Contains(t, whitespaceResponse.Body.String(), "请填写获奖项目名称")
	require.NoError(t, db.First(&comp, comp.ID).Error)
	require.False(t, comp.AwardTracksEnabled)
	invalid := makeBody("同名项目", "无效赛道", students[1], students[2])
	submit(students[0], invalid, http.StatusBadRequest)
	require.NoError(t, db.First(&comp, comp.ID).Error)
	require.False(t, comp.AwardTracksEnabled)
	first := makeBody("同名项目", "创新赛道", students[1], students[0])
	second := makeBody("同名项目", "创新赛道", students[2], students[0])
	firstID := submit(students[0], first, http.StatusOK)
	secondID := submit(students[0], second, http.StatusOK)
	require.NotEqual(t, firstID, secondID)
	submit(students[1], first, http.StatusBadRequest)
	require.NoError(t, db.First(&comp, comp.ID).Error)
	require.True(t, comp.AwardTracksEnabled)
	var award models.Award
	require.NoError(t, db.Preload("Members").First(&award, firstID).Error)
	require.Equal(t, "创新赛道", award.Track)
	require.NotZero(t, award.RegID, "a valid first supplement should be associated with its newly created registration")
	require.Len(t, award.Members, 2)

	myList := func(actor models.User, status string) []models.Award {
		w := invoke(GetStudentMyAwardList, actor, "GET", fmt.Sprintf("/api/award/student/my-awards?comp_id=%d&status=%s", comp.ID, status), nil)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var response struct {
			Data struct {
				List []models.Award `json:"list"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		return response.Data.List
	}
	visible := myList(students[1], "draft")
	require.Len(t, visible, 1)
	require.Empty(t, myList(students[4], "draft"))
	require.NoError(t, db.Model(&models.Award{}).Where("id = ?", secondID).Update("status", "approved").Error)
	approved := myList(students[2], "approved")
	require.Len(t, approved, 1)
	require.Equal(t, secondID, approved[0].ID)

	require.NoError(t, db.Model(&models.Award{}).Where("id = ?", firstID).Update("status", "rejected").Error)
	award = models.Award{}
	require.NoError(t, db.First(&award, firstID).Error)
	submit(students[0], first, http.StatusConflict)
	outsider := makeBody("修正项目", "", students[1], students[4])
	outsider["award_id"], outsider["update_time"] = firstID, award.UpdatedAt
	submit(students[4], outsider, http.StatusNotFound)
	first["award_id"], first["update_time"] = firstID, award.UpdatedAt.Add(-time.Second)
	submit(students[1], first, http.StatusConflict)
	first["update_time"], first["team_name"] = award.UpdatedAt, "修正后的项目"
	require.Equal(t, firstID, submit(students[1], first, http.StatusOK))
	award = models.Award{}
	require.NoError(t, db.First(&award, secondID).Error)
	require.Equal(t, "同名项目", award.ProjectName)
}
