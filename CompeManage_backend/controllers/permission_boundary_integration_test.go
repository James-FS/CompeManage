package controllers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"CompeManage_backend/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAttachmentPermissionBoundariesMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Role{}, &models.UserRole{}, &models.ReviewTask{}, &models.ReviewRecord{}))
	host := models.College{Name: "赛事所属学院", IsValid: true}
	other := models.College{Name: "外院", IsValid: true}
	require.NoError(t, db.Create(&host).Error)
	require.NoError(t, db.Create(&other).Error)
	expertRole := models.Role{RoleCode: "expert", RoleName: "专家"}
	adminRole := models.Role{RoleCode: "college_admin", RoleName: "院级管理员"}
	require.NoError(t, db.Create(&expertRole).Error)
	require.NoError(t, db.Create(&adminRole).Error)
	expert := models.User{Username: "reviewer", IdentityType: "staff"}
	advisor := models.User{Username: "advisor", IdentityType: "staff", ManagedCollegeID: &other.ID}
	hostAdmin := models.User{Username: "host-admin", IdentityType: "staff", ManagedCollegeID: &host.ID}
	student := models.User{Username: "participant", IdentityType: "student"}
	uploader := models.User{Username: "uploader", IdentityType: "student"}
	for _, user := range []*models.User{&expert, &advisor, &hostAdmin, &student, &uploader} {
		require.NoError(t, db.Create(user).Error)
	}
	require.NoError(t, db.Create(&[]models.UserRole{
		{UserID: expert.ID, RoleID: expertRole.ID}, {UserID: advisor.ID, RoleID: adminRole.ID}, {UserID: hostAdmin.ID, RoleID: adminRole.ID},
	}).Error)
	comp := models.CompDirectory{CompCode: "BOUNDARY-01", CompName: "附件权限赛事", CollegeID: &host.ID, ManagerID: hostAdmin.ID}
	require.NoError(t, db.Create(&comp).Error)

	newRequest := func(path string, userID uint, role string) (*gin.Context, *httptest.ResponseRecorder) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, path, nil)
		c.Set("user_id", userID)
		c.Set("role_code", role)
		return c, w
	}

	t.Run("作品列表按任务记录下载按赛事任务", func(t *testing.T) {
		work := models.FileRecord{BizType: "competition_work", FileHash: "11111111111111111111111111111111", OriginalName: "work.pdf", UploaderID: uploader.ID}
		work.StoragePath = "/static/competition_works/202601/" + work.FileHash + "_work.pdf"
		listed := models.Register{CompID: comp.ID, LeaderID: student.ID, Status: 1, TeamName: "已分配作品", AdvisorInfo: "[]"}
		unlisted := models.Register{CompID: comp.ID, LeaderID: uploader.ID, Status: 1, TeamName: "同赛事未分配作品", AdvisorInfo: "[]", WorkAttachmentUrl: buildDownloadURL(work.BizType, work.FileHash, work.OriginalName)}
		require.NoError(t, db.Create(&listed).Error)
		require.NoError(t, db.Create(&unlisted).Error)
		task := models.ReviewTask{CompID: comp.ID, ExpertID: expert.ID, AssignedBy: hostAdmin.ID}
		require.NoError(t, db.Create(&task).Error)
		require.NoError(t, db.Create(&models.ReviewRecord{TaskID: task.ID, RegID: listed.ID, ExpertID: expert.ID, CompID: comp.ID}).Error)

		c, w := newRequest(fmt.Sprintf("/?task_id=%d", task.ID), expert.ID, expertRole.RoleCode)
		GetMyReviewWorks(c)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), listed.TeamName)
		require.NotContains(t, w.Body.String(), unlisted.TeamName)
		require.True(t, canAccessFile(c.Request.Context(), c, work.BizType, work))
	})

	t.Run("指导记录按指导关系证明按所属学院", func(t *testing.T) {
		proof := models.FileRecord{BizType: "award_proof", FileHash: "22222222222222222222222222222222", OriginalName: "proof.pdf", UploaderID: uploader.ID}
		proof.StoragePath = "/static/award_proofs/202601/" + proof.FileHash + "_proof.pdf"
		award := models.Award{CompID: comp.ID, ProjectName: "外院指导项目", Status: "draft", Source: "supplement", AdvisorInfo: "[]", ProofUrl: buildDownloadURL(proof.BizType, proof.FileHash, proof.OriginalName)}
		require.NoError(t, db.Create(&award).Error)
		require.NoError(t, db.Create(&models.AwardAdvisor{AwardID: award.ID, Username: advisor.Username}).Error)

		c, w := newRequest("/", advisor.ID, adminRole.RoleCode)
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(award.ID)}}
		GetAdvisorAwardDetail(c)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), award.ProjectName)
		require.False(t, canAccessFile(c.Request.Context(), c, proof.BizType, proof))

		hostRequest, _ := newRequest("/", hostAdmin.ID, adminRole.RoleCode)
		require.True(t, canAccessFile(hostRequest.Request.Context(), hostRequest, proof.BizType, proof))
	})
}
