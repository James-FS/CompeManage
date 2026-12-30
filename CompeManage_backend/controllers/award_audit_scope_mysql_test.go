package controllers

import (
	"CompeManage_backend/models"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUnassignedCompetitionAwardAuditMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.CompDeclaration{}, &models.Summary{}))
	colleges := []models.College{
		{Name: "提交人学院", IsValid: true},
		{Name: "项目队长学院", IsValid: true},
		{Name: "赛事所属学院", IsValid: true},
	}
	require.NoError(t, db.Create(&colleges).Error)
	applicant := models.User{Username: "AUDIT01", Realname: "提交学生", College: colleges[0].Name, IdentityType: "student"}
	captain := models.User{Username: "AUDIT02", Realname: "项目队长", College: colleges[1].Name, IdentityType: "student"}
	unmapped := models.User{Username: "AUDIT03", Realname: "学院资料待补正", College: "未登记的学院", IdentityType: "student"}
	auditor := models.User{Username: "AUDIT04", Realname: "审核员", IdentityType: "staff"}
	for _, user := range []*models.User{&applicant, &captain, &unmapped, &auditor} {
		require.NoError(t, db.Create(user).Error)
	}
	comp := models.CompDirectory{CompCode: "AUDIT", CompName: "无负责人赛事", ManagerID: auditor.ID, CollegeID: &colleges[2].ID, Year: 2026}
	require.NoError(t, db.Create(&comp).Error)
	require.NoError(t, db.Model(&comp).UpdateColumn("manager_id", nil).Error)
	proof := models.FileRecord{BizType: "award_cert", FileHash: "0123456789abcdef0123456789abcdef", OriginalName: "proof.pdf", UploaderID: applicant.ID, StoragePath: "/static/temp/proof.pdf"}
	require.NoError(t, db.Create(&proof).Error)
	proofURL := buildDownloadURL(proof.BizType, proof.FileHash, proof.OriginalName)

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
	bodyFor := func(project, participation string, roster ...models.User) gin.H {
		members := make([]gin.H, 0, len(roster))
		for i, member := range roster {
			// A client-provided college must not determine audit ownership.
			members = append(members, gin.H{"name": member.Realname, "student_id": member.Username, "college": colleges[2].Name, "phone": "13800000000", "is_leader": i == 0})
		}
		return gin.H{"comp_id": comp.ID, "team_name": project, "participation_type": participation, "award_category": "省级", "award_name": "一等奖", "award_level": "省级一等奖", "award_date": "2026-10-12", "proof_url": proofURL, "members": members}
	}
	submit := func(body gin.H) *httptest.ResponseRecorder {
		return invoke("POST", "/", "student", applicant.ID, nil, 0, body, SubmitStudentAwardSupplement)
	}
	pending := func(project string, body gin.H) models.Award {
		t.Helper()
		w := submit(body)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var award models.Award
		require.NoError(t, db.Where("project_name = ?", project).First(&award).Error)
		return award
	}
	teamBody := bodyFor("跨学院团队", "team", captain, applicant)
	team := pending("跨学院团队", teamBody)
	individual := pending("个人项目", bodyFor("个人项目", "individual", applicant))
	w := submit(bodyFor("无法分配的项目", "team", unmapped, applicant))
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "项目负责人所属学院无法匹配")

	for i, expected := range []struct {
		total int
		name  string
	}{
		{1, applicant.Realname},
		{1, captain.Realname},
		{0, ""},
	} {
		collegeID := &colleges[i].ID
		w = invoke("GET", "/?status=0", "college_admin", auditor.ID, collegeID, 0, nil, GetAwardAuditList)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), fmt.Sprintf(`"total":%d`, expected.total))
		require.Contains(t, w.Body.String(), expected.name)
		w = invoke("GET", "/", "college_admin", auditor.ID, collegeID, 0, nil, GetStatisticsDashboard)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), fmt.Sprintf(`"title":"获奖待审核","value":%d`, expected.total))
	}
	audit := func(method string, college int, id uint, body any, handler gin.HandlerFunc, want int) {
		t.Helper()
		w := invoke(method, "/", "college_admin", auditor.ID, &colleges[college].ID, id, body, handler)
		require.Equal(t, want, w.Code, w.Body.String())
	}
	audit("GET", 1, team.ID, nil, GetAwardAuditDetail, http.StatusOK)
	audit("GET", 0, team.ID, nil, GetAwardAuditDetail, http.StatusForbidden)
	audit("GET", 2, team.ID, nil, GetAwardAuditDetail, http.StatusForbidden)

	// Use a proof linked solely to the team to isolate project-level authorization.
	teamProof := proof
	teamProof.FileHash = "1123456789abcdef0123456789abcdef"
	teamProof.StoragePath = "/static/temp/team-proof.pdf"
	teamProofURL := buildDownloadURL(teamProof.BizType, teamProof.FileHash, teamProof.OriginalName)
	require.NoError(t, db.Model(&team).Updates(map[string]any{"proof_url": teamProofURL, "proof_urls": nil}).Error)
	_, _, c := buildGET("/")
	c.Set("permission_codes", []string{"award:audit"})
	for i := range colleges {
		scope := &UserAccessScope{UserID: auditor.ID, RoleCode: "college_admin", ManagedCollegeID: &colleges[i].ID}
		require.Equal(t, i == 1, canAccessAwardProof(t.Context(), c, auditor.ID, scope, teamProof))
	}

	mixed := gin.H{"ids": []uint{team.ID, individual.ID}, "reason": "材料需要补正"}
	for _, handler := range []gin.HandlerFunc{BatchPassAwardAudit, BatchRejectAwardAudit} {
		audit("PUT", 1, 0, mixed, handler, http.StatusForbidden)
	}
	require.NoError(t, db.First(&team, team.ID).Error)
	require.NoError(t, db.First(&individual, individual.ID).Error)
	require.Equal(t, "draft", team.Status)
	require.Equal(t, "draft", individual.Status)
	audit("PUT", 1, 0, gin.H{"ids": []uint{team.ID}}, BatchPassAwardAudit, http.StatusOK)
	reason := gin.H{"reason": "材料需要补正"}
	audit("PUT", 2, team.ID, reason, RevokeAwardAudit, http.StatusForbidden)
	audit("PUT", 1, team.ID, reason, RevokeAwardAudit, http.StatusOK)
	audit("GET", 1, team.ID, nil, GetAwardChanges, http.StatusOK)
	audit("GET", 2, team.ID, nil, GetAwardChanges, http.StatusForbidden)
	audit("PUT", 0, individual.ID, reason, RejectAwardAudit, http.StatusOK)

	require.NoError(t, db.First(&team, team.ID).Error)
	invalidResubmit := bodyFor("跨学院团队", "team", unmapped, applicant)
	invalidResubmit["award_id"], invalidResubmit["update_time"] = team.ID, team.UpdatedAt
	w = submit(invalidResubmit)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "项目负责人所属学院无法匹配")
	teamBody["award_id"], teamBody["update_time"] = team.ID, team.UpdatedAt
	w = submit(teamBody)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	legacy := models.Award{CompID: comp.ID, ProjectName: "历史项目", AwardCategory: "省级", Source: "supplement", Status: "draft", AdvisorInfo: "[]"}
	require.NoError(t, db.Create(&legacy).Error)
	audit("GET", 1, legacy.ID, nil, GetAwardAuditDetail, http.StatusForbidden)
	audit("GET", 2, legacy.ID, nil, GetAwardAuditDetail, http.StatusForbidden)
	w = invoke("PUT", "/", "school_admin", auditor.ID, nil, legacy.ID, nil, PassAwardAudit)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// Once assigned, the managed competition scope applies again.
	require.NoError(t, db.Model(&comp).UpdateColumn("manager_id", auditor.ID).Error)
	audit("GET", 1, team.ID, nil, GetAwardAuditDetail, http.StatusForbidden)
	audit("GET", 2, team.ID, nil, GetAwardAuditDetail, http.StatusOK)
	w = invoke("PUT", "/", "competition_manager", auditor.ID, nil, team.ID, nil, PassAwardAudit)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// 无成员的历史项目没有符合本科生附件要求的人员，仍计入看板和汇总表。
	checkExport := func(index int, compID uint, projects, students []string) {
		t.Helper()
		scope := &UserAccessScope{RoleCode: "college_admin", UserID: auditor.ID, ManagedCollegeID: &colleges[index].ID}
		rows, err := buildAwardProjectRows(t.Context(), scope, awardExportFilter{year: "2026", compID: compID})
		require.NoError(t, err)
		var names []string
		for _, row := range rows[2026] {
			require.Equal(t, colleges[index].Name, row[1])
			names = append(names, row[3].(string))
			if row[3] == team.ProjectName {
				require.Contains(t, row[6], captain.Realname)
				require.Contains(t, row[6], applicant.Realname)
			}
		}
		require.ElementsMatch(t, projects, names)
		rows, err = buildAwardStudentRows(t.Context(), scope, awardExportFilter{year: "2026", compID: compID})
		require.NoError(t, err)
		names = nil
		for _, row := range rows[2026] {
			require.Equal(t, colleges[index].Name, row[1])
			names = append(names, row[3].(string))
			if row[3] == applicant.Realname {
				require.Equal(t, applicant.College, row[4])
			}
		}
		require.ElementsMatch(t, students, names)
		w := invoke("GET", "/?export_only=1&year=2026", "college_admin", auditor.ID, scope.ManagedCollegeID, 0, nil, GetAwardCompList)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		if len(projects) == 0 {
			require.NotContains(t, w.Body.String(), comp.CompName)
		} else {
			require.Contains(t, w.Body.String(), comp.CompName)
		}
	}
	teamStudents := []string{captain.Realname, applicant.Realname}
	checkExport(1, comp.ID, nil, nil)
	checkExport(2, comp.ID, []string{team.ProjectName}, teamStudents)
	require.NoError(t, db.Model(&comp).UpdateColumn("manager_id", nil).Error)
	require.NoError(t, db.Model(&individual).UpdateColumn("status", "approved").Error)
	checkExport(2, 0, nil, nil)
	checkExport(1, 0, []string{team.ProjectName}, teamStudents)
	t.Run("校级上报学院按无负责人的项目队长归属，保留学生本院", func(t *testing.T) {
		scope := &UserAccessScope{RoleCode: "school_admin", UserID: auditor.ID}
		filter := awardExportFilter{year: "2026", compID: comp.ID}
		summary, err := buildAwardSummaryRows(t.Context(), scope, filter)
		require.NoError(t, err)
		require.Len(t, summary, 1)
		require.Equal(t, colleges[2].Name, summary[0][1])
		projects, err := buildAwardProjectRows(t.Context(), scope, filter)
		require.NoError(t, err)
		require.Len(t, projects[2026], 2)
		for _, row := range projects[2026] {
			if row[3] == team.ProjectName {
				require.Equal(t, captain.College, row[1])
			} else {
				require.Equal(t, applicant.College, row[1])
			}
		}
		students, err := buildAwardStudentRows(t.Context(), scope, filter)
		require.NoError(t, err)
		require.Len(t, students[2026], 3)
		for _, row := range students[2026] {
			if row[7] != team.ProjectName {
				continue
			}
			require.Equal(t, captain.College, row[1])
			if row[3] == applicant.Realname {
				require.Equal(t, applicant.College, row[4])
			}
		}
		require.NoError(t, db.Model(&captain).Update("identity_type", "postgraduate").Error)
		t.Cleanup(func() { require.NoError(t, db.Model(&captain).Update("identity_type", "student").Error) })
		students, err = buildAwardStudentRows(t.Context(), scope, filter)
		require.NoError(t, err)
		require.Len(t, students[2026], 2)
		for _, row := range students[2026] {
			if row[7] == team.ProjectName {
				require.Equal(t, captain.College, row[1])
			}
		}
		// 只有研究生队长已确认归属，仍应覆盖项目及全部本科生成员。
		setCollege := func(student, college uint) {
			t.Helper()
			require.NoError(t, db.Model(&models.AwardMember{}).Where("award_id=? AND student_id=?", team.ID, student).Update("submitted_college_id", college).Error)
		}
		t.Cleanup(func() {
			require.NoError(t, db.Model(&models.AwardMember{}).Where("award_id=?", team.ID).Update("submitted_college_id", nil).Error)
		})
		setCollege(captain.ID, colleges[2].ID)
		projects, err = buildAwardProjectRows(t.Context(), scope, filter)
		require.NoError(t, err)
		students, err = buildAwardStudentRows(t.Context(), scope, filter)
		require.NoError(t, err)
		for _, row := range projects[2026] {
			if row[3] == team.ProjectName {
				require.Equal(t, colleges[2].Name, row[1])
			}
		}
		for _, row := range students[2026] {
			if row[7] == team.ProjectName {
				require.Equal(t, colleges[2].Name, row[1])
				require.Equal(t, applicant.College, row[4])
			}
		}
		setCollege(applicant.ID, colleges[0].ID)
		_, err = buildAwardProjectRows(t.Context(), scope, filter)
		require.ErrorIs(t, err, awardCollegeConflict(team.ID))
		_, err = buildAwardStudentRows(t.Context(), scope, filter)
		require.ErrorIs(t, err, awardCollegeConflict(team.ID))
	})
	require.NoError(t, db.Model(&comp).UpdateColumn("college_id", nil).Error)
	checkExport(1, comp.ID, []string{team.ProjectName}, teamStudents)
	checkExport(0, comp.ID, []string{individual.ProjectName}, []string{applicant.Realname})

	imported := models.Award{CompID: comp.ID, ProjectName: "导入项目", AwardTime: team.AwardTime, AwardCategory: "省级", Source: "import", Status: "approved", AdvisorInfo: "[]"}
	require.NoError(t, db.Create(&imported).Error)
	require.NoError(t, db.Model(&comp).Updates(map[string]any{"manager_id": auditor.ID, "college_id": colleges[2].ID}).Error)
	require.NoError(t, db.Create(&models.AwardMember{AwardID: imported.ID, StudentID: applicant.ID, StudentNumber: applicant.Username, Name: applicant.Realname, College: applicant.College}).Error)
	checkExport(1, comp.ID, []string{imported.ProjectName}, []string{applicant.Realname})
}
