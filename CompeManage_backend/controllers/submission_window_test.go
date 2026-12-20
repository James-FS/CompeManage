package controllers

import (
	"encoding/json"
	"testing"
	"time"

	"CompeManage_backend/models"
	"github.com/stretchr/testify/require"
)

func TestAwardWindowBounds(t *testing.T) {
	w := models.SubmissionWindow{Business: studentAwardBusiness, Start: 100, End: 200}
	for at, want := range map[int64]bool{99: false, 100: true, 199: true, 200: false, 201: false} {
		require.Equal(t, want, w.IsOpen(at))
	}
	require.True(t, models.SubmissionWindow{}.IsOpen(200))
}

func TestAwardWindowMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SubmissionWindow{}))
	save := func(role string, open bool, want int) {
		_, w, c := buildCompPOSTJSON(map[string]any{"open": open})
		c.Set("role_code", role)
		SetAwardWindow(c)
		require.Equal(t, want, w.Code, w.Body.String())
	}
	check := func(open, scheduled bool) {
		_, w, c := buildCompPOSTJSON(nil)
		GetAwardWindow(c)
		var res struct {
			Data struct{ Open, Scheduled bool }
		}
		require.Equal(t, 200, w.Code)
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		require.Equal(t, open, res.Data.Open)
		require.Equal(t, scheduled, res.Data.Scheduled)
		_, w, c = buildCompPOSTJSON(nil)
		RequireAwardWindow(c)
		require.Equal(t, !open, c.IsAborted())
		if !open {
			require.Equal(t, 403, w.Code)
			require.Contains(t, w.Body.String(), "award_window_closed")
		}
	}
	check(true, false)
	for _, role := range []string{"student", "operations", "college_admin", "teacher", "competition_manager"} {
		save(role, false, 403)
	}
	now := time.Now().Unix()
	require.NoError(t, db.Create(&models.SubmissionWindow{Business: studentAwardBusiness, Start: now - 300, End: now + 300}).Error)
	check(true, true)
	save("school_admin", false, 200)
	check(false, false)
	_, w, c := buildCompPOSTJSON(map[string]any{"enabled": false})
	c.Set("role_code", "school_admin")
	SetAwardWindow(c)
	require.Equal(t, 400, w.Code)
	check(false, false)
	save("school_admin", false, 200)
	check(false, false)
	save("school_admin", true, 200)
	check(true, false)
}
