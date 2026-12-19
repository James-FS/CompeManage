package controllers

import (
	"CompeManage_backend/models"
	"fmt"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestAwardWindowBounds(t *testing.T) {
	w := models.SubmissionWindow{Business: studentAwardBusiness, Start: 100, End: 200}
	for at, want := range map[int64]string{99: "upcoming", 100: "open", 199: "open", 200: "closed", 201: "closed"} {
		require.Equal(t, want, w.Status(at))
	}
	require.Equal(t, "unrestricted", models.SubmissionWindow{}.Status(200))
}

func TestAwardWindowMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SubmissionWindow{}))
	save := func(role string, start, end int64, want int) {
		_, w, c := buildCompPOSTJSON(map[string]any{"enabled": true, "start": start, "end": end})
		c.Set("role_code", role)
		SetAwardWindow(c)
		require.Equal(t, want, w.Code, w.Body.String())
	}
	check := func(status string, blocked bool) {
		_, w, c := buildCompPOSTJSON(nil)
		GetAwardWindow(c)
		require.Contains(t, w.Body.String(), fmt.Sprintf("\"status\":\"%s\"", status))
		_, w, c = buildCompPOSTJSON(nil)
		RequireAwardWindow(c)
		require.Equal(t, blocked, c.IsAborted())
		if blocked {
			require.Equal(t, 403, w.Code)
			require.Contains(t, w.Body.String(), "award_window_"+status)
		}
	}
	now := time.Now().Unix()
	check("unrestricted", false)
	for _, role := range []string{"student", "operations", "college_admin", "teacher", "competition_manager"} {
		save(role, now, now+300, 403)
	}
	save("school_admin", now, now, 400)
	save("school_admin", now, now-1, 400)
	save("school_admin", now+100, now+300, 200)
	check("upcoming", true)
	save("school_admin", now-300, now+300, 200)
	check("open", false)
	save("school_admin", now-300, now-1, 200)
	check("closed", true)
	save("school_admin", now-300, now+600, 200)
	check("open", false)
	_, w, c := buildCompPOSTJSON(map[string]any{"enabled": false})
	c.Set("role_code", "school_admin")
	SetAwardWindow(c)
	require.Equal(t, 200, w.Code)
	check("unrestricted", false)
}
