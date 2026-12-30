package controllers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"CompeManage_backend/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAwardMergeProofMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	ensureRedisForUserList(t)
	require.NoError(t, db.AutoMigrate(&models.Summary{}, &models.CompDeclaration{}))
	students := []models.User{{Username: "001", Realname: "甲", College: "学院", Major: "专业", IdentityType: "student"}, {Username: "002", Realname: "乙", College: "学院", Major: "专业", IdentityType: "student"}}
	require.NoError(t, db.Create(&students).Error)
	admin := models.User{Username: "admin", Realname: "管理员", IdentityType: "staff"}
	require.NoError(t, db.Create(&admin).Error)
	college := models.College{Name: "赛事所属学院", IsValid: true}
	require.NoError(t, db.Create(&college).Error)
	comp := models.CompDirectory{CollegeID: &college.ID, CompCode: "MERGE", CompName: "合并测试", ManagerID: admin.ID, Year: currentUnifiedAwardYear()}
	require.NoError(t, db.Create(&comp).Error)
	require.NoError(t, db.Model(&comp).UpdateColumn("manager_id", nil).Error)
	invoke := func(method, url, role string, userID uint, collegeID *uint, id uint, body any, handler gin.HandlerFunc) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(body)
		require.NoError(t, err)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, url, bytes.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role_code", role)
		c.Set("user_id", userID)
		c.Set("managed_college_id", collegeID)
		c.Set("permission_codes", []string{"award:audit"})
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(id)}}
		handler(c)
		return w
	}

	files := []string{}
	for i := 1; i <= 2; i++ {
		proof := models.FileRecord{BizType: "award_cert", FileHash: fmt.Sprintf("%032d", i), OriginalName: "proof.pdf", UploaderID: students[0].ID, StoragePath: "/static/temp/proof.pdf"}
		require.NoError(t, db.Create(&proof).Error)
		files = append(files, buildDownloadURL(proof.BizType, proof.FileHash, proof.OriginalName))
	}
	a := models.Award{CompID: comp.ID, ProjectName: "原项目", Track: "旧赛道", Source: "supplement", Status: "draft", SubmittedBy: &students[0].ID, ProofUrl: files[0], AdvisorInfo: "[]", MembersMigrated: true}
	require.NoError(t, db.Create(&a).Error)
	for i, u := range students {
		require.NoError(t, db.Create(&models.AwardMember{AwardID: a.ID, StudentID: u.ID, StudentNumber: u.Username, Name: u.Realname, IsLeader: i == 0}).Error)
	}
	reload := func() {
		id := a.ID
		a = models.Award{}
		require.NoError(t, db.First(&a, id).Error)
	}
	reload()
	save := func(user uint, urls []string, code int) {
		t.Helper()
		w := invoke("PUT", "/", "student", user, nil, a.ID, gin.H{"update_time": a.UpdatedAt, "proof_urls": urls}, UpdateStudentAwardProofs)
		require.Equal(t, code, w.Code, w.Body.String())
		reload()
	}
	save(students[1].ID, files, 403)
	save(students[0].ID, files, 200)
	members := "002,001"
	row := AwardImportRow{CompName: comp.CompName, MemberStudentIDs: &members, ProjectName: "确认项目", Track: "新赛道", AwardMonth: "2026-10", Category: "省级", AwardName: "一等奖", ImportRowKey: "merge"}
	run := func(handler gin.HandlerFunc) AwardImportRow {
		t.Helper()
		w := invoke("POST", "/", "school_admin", admin.ID, nil, 0, gin.H{"rows": []AwardImportRow{row}}, handler)
		require.Equal(t, 200, w.Code, w.Body.String())
		var r struct {
			Data struct{ Rows []AwardImportRow }
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &r))
		return r.Data.Rows[0]
	}
	preview := run(PreviewUnifiedAwardImport)
	require.Len(t, preview.PossibleDuplicates, 1, preview.Error)
	target := preview.PossibleDuplicates[0]
	require.True(t, target.CanMerge)
	require.Len(t, target.Members, 2)
	require.Equal(t, files, target.ProofURLs)
	row.DuplicateAwardIDs = []uint{target.ID}
	row.DuplicateDecision = "merge"
	row.MergeVersion = &target.UpdatedAt
	row.MergeAwardID = target.ID + 1
	require.Equal(t, "failed", run(ImportUnifiedAward).ImportStatus)
	row.MergeAwardID = target.ID
	denied := invoke("POST", "/", "college_admin", admin.ID, &college.ID, 0, gin.H{"rows": []AwardImportRow{row}}, ImportUnifiedAward)
	require.Equal(t, 200, denied.Code, denied.Body.String())
	require.Contains(t, denied.Body.String(), "无权合并")
	require.NotContains(t, denied.Body.String(), "原项目")
	require.NotContains(t, denied.Body.String(), files[0])
	require.NotContains(t, denied.Body.String(), `"members":`)
	members = "001"
	require.Equal(t, "failed", run(ImportUnifiedAward).ImportStatus)
	members = "002,001"
	save(students[0].ID, files[:1], 200)
	require.Equal(t, "failed", run(ImportUnifiedAward).ImportStatus)
	save(students[0].ID, files, 200)
	row.MergeVersion = &a.UpdatedAt
	require.Equal(t, "imported", run(ImportUnifiedAward).ImportStatus)
	require.Equal(t, "existing", run(ImportUnifiedAward).ImportStatus)
	reload()
	require.Equal(t, "import", a.Source)
	require.Equal(t, "pending", a.ProofStatus)
	require.Equal(t, files, a.ProofAttachments())
	require.Equal(t, "新赛道", a.Track)
	require.Equal(t, "省级一等奖", a.AwardLevel)
	scope := &UserAccessScope{RoleCode: "school_admin", UserID: admin.ID}
	projects, err := buildAwardProjectRows(t.Context(), scope, awardExportFilter{compID: comp.ID})
	require.NoError(t, err)
	require.Len(t, projects[comp.Year], 1)
	require.Equal(t, "确认项目", projects[comp.Year][0][3])
	people, err := buildAwardStudentRows(t.Context(), scope, awardExportFilter{compID: comp.ID})
	require.NoError(t, err)
	require.Len(t, people[comp.Year], 2)
	require.Equal(t, "确认项目", people[comp.Year][0][7])
	checkDashboard := func(pending int) {
		t.Helper()
		w := invoke("GET", "/?include_competition_stats=false", "school_admin", admin.ID, nil, 0, nil, GetStatisticsDashboard)
		require.Equal(t, 200, w.Code, w.Body.String())
		var out struct {
			Data struct{ Summary map[string]int }
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		require.Equal(t, pending, out.Data.Summary["pending_audits"])
		require.Equal(t, 1, out.Data.Summary["total_awards"])
		require.Equal(t, 2, out.Data.Summary["total_award_students"])
	}
	checkDashboard(1)
	save(admin.ID, files, 403)
	save(students[0].ID, []string{}, 200)
	checkDashboard(0)
	require.Empty(t, a.ProofAttachments())
	save(students[1].ID, files, 400)
	save(students[0].ID, files, 200)
	checkDashboard(1)
	w := invoke("GET", "/?source=proof&status=0", "school_admin", admin.ID, nil, 0, nil, GetAwardAuditList)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), files[1])
	audit := func(status string, version any, code int) {
		t.Helper()
		w := invoke("PUT", "/", "school_admin", admin.ID, nil, a.ID, gin.H{"update_time": version, "status": status, "reason": "补传"}, AuditAwardProofs)
		require.Equal(t, code, w.Code, w.Body.String())
		reload()
	}
	outside := college.ID + 1
	denied = invoke("PUT", "/", "college_admin", admin.ID, &outside, a.ID, gin.H{"update_time": a.UpdatedAt, "status": "approved"}, AuditAwardProofs)
	require.Equal(t, 403, denied.Code, denied.Body.String())
	old := a.UpdatedAt
	audit("rejected", old, 200)
	checkDashboard(0)
	require.Equal(t, "approved", a.Status)
	save(students[0].ID, files[1:], 200)
	checkDashboard(1)
	audit("approved", old, 409)
	audit("approved", a.UpdatedAt, 200)
	checkDashboard(0)
	save(students[0].ID, []string{}, 403)
	save(students[1].ID, files, 403)
	require.Equal(t, files[1:], a.ProofAttachments())

	// 另一项同队获奖已随学生申报通过。确认导入时不能解锁这份证明。
	a = models.Award{CompID: comp.ID, ProjectName: "另一项目", Source: "supplement", Status: "approved", SubmittedBy: &students[0].ID, ProofUrl: files[0], AdvisorInfo: "[]", MembersMigrated: true, AuditorID: &admin.ID}
	require.NoError(t, db.Create(&a).Error)
	require.NoError(t, db.Create(&models.AwardMember{AwardID: a.ID, StudentID: students[0].ID, StudentNumber: "001", IsLeader: true}).Error)
	reload()
	save(students[0].ID, files, 403)
	members = "001"
	row.ParticipationType = "individual"
	row.ImportRowKey = "second"
	row.ProjectName = "另一项目更正"
	row.MergeAwardID = a.ID
	row.DuplicateAwardIDs = []uint{a.ID}
	row.MergeVersion = &a.UpdatedAt
	require.Equal(t, "imported", run(ImportUnifiedAward).ImportStatus)
	reload()
	require.Equal(t, "approved", a.ProofStatus)
	require.Equal(t, files[:1], a.ProofAttachments())
	save(students[0].ID, files, 403)
	w = invoke("GET", "/?status=approved", "student", students[0].ID, nil, 0, nil, GetStudentMyAwardList)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "另一项目更正")
	require.NotContains(t, w.Body.String(), `"can_edit_proof":true`)
}
