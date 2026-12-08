package controllers

import (
	"CompeManage_backend/models"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 2026-12-08：已通过记录撤回审核（驳回），退回申报人修改后重新提交。
func TestRevokeAwardAuditMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)

	college := models.College{Name: "撤回审核测试学院", IsValid: true}
	require.NoError(t, db.Create(&college).Error)
	admin := models.User{Username: "RV001", Realname: "校管理员", College: college.Name, IdentityType: "staff"}
	require.NoError(t, db.Create(&admin).Error)

	comp := models.CompDirectory{CompName: "撤回审核测试赛事", CompLevel: "国家级", CollegeID: &college.ID, ManagerID: admin.ID, Year: 2026}
	require.NoError(t, db.Create(&comp).Error)

	makeAward := func(status string) models.Award {
		key := fmt.Sprintf("revoke-%s-%d", status, time.Now().UnixNano())
		a := models.Award{
			CompID: comp.ID, ProjectName: "撤回测试项目-" + status,
			ProjectKey: &key, Status: status, Source: "supplement",
			AwardCategory: "国家级", AwardLevel: "国家级一等奖", AwardName: "一等奖",
			LevelRank: 99, AdvisorInfo: "[]",
		}
		require.NoError(t, db.Create(&a).Error)
		return a
	}

	invoke := func(role string, userID uint, awardID uint, body map[string]interface{}) *httptest.ResponseRecorder {
		var raw []byte
		if body != nil {
			var err error
			raw, err = json.Marshal(body)
			require.NoError(t, err)
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/award/audit/x/revoke", bytes.NewReader(raw))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(awardID)}}
		c.Set("role_code", role)
		c.Set("user_id", userID)
		RevokeAwardAudit(c)
		return w
	}

	t.Run("已通过记录撤回成功并写入驳回原因", func(t *testing.T) {
		award := makeAward("approved")
		w := invoke("school_admin", admin.ID, award.ID, map[string]interface{}{"reason": "审核有误，请修改"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var got models.Award
		require.NoError(t, db.First(&got, award.ID).Error)
		require.Equal(t, "rejected", got.Status)
		require.Equal(t, "审核有误，请修改", got.RejectReason)
		require.NotNil(t, got.AuditorID)
		require.Equal(t, admin.ID, *got.AuditorID)
		require.NotNil(t, got.AuditTime)

		var changes int64
		require.NoError(t, db.Model(&models.AwardChange{}).Where("award_id = ?", award.ID).Count(&changes).Error)
		require.Equal(t, int64(1), changes, "应记录一条变更历史")
	})

	t.Run("驳回理由必填", func(t *testing.T) {
		award := makeAward("approved")
		w := invoke("school_admin", admin.ID, award.ID, map[string]interface{}{"reason": ""})
		require.Equal(t, http.StatusBadRequest, w.Code)

		var got models.Award
		require.NoError(t, db.First(&got, award.ID).Error)
		require.Equal(t, "approved", got.Status, "校验失败不应改变状态")
	})

	t.Run("待审核记录不能撤回", func(t *testing.T) {
		award := makeAward("draft")
		w := invoke("school_admin", admin.ID, award.ID, map[string]interface{}{"reason": "测试"})
		require.Equal(t, http.StatusBadRequest, w.Code)

		var got models.Award
		require.NoError(t, db.First(&got, award.ID).Error)
		require.Equal(t, "draft", got.Status)
	})

	t.Run("已驳回记录不能重复撤回", func(t *testing.T) {
		award := makeAward("rejected")
		w := invoke("school_admin", admin.ID, award.ID, map[string]interface{}{"reason": "重复操作"})
		require.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("记录不存在", func(t *testing.T) {
		w := invoke("school_admin", admin.ID, 999999, map[string]interface{}{"reason": "测试"})
		require.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("撤回后不再计入导出状态", func(t *testing.T) {
		award := makeAward("approved")
		w := invoke("school_admin", admin.ID, award.ID, map[string]interface{}{"reason": "撤回用于导出验证"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		statuses := awardExportFilterStatus()
		var got models.Award
		require.NoError(t, db.First(&got, award.ID).Error)
		require.NotContains(t, statuses, got.Status, "驳回后应被导出口径排除")
	})
}
