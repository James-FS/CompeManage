package controllers

import (
	"CompeManage_backend/models"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestFeedbackImageAccess(t *testing.T) {
	for _, tc := range []struct {
		role    string
		id      uint
		allowed bool
	}{
		{"student", 1, true}, {"student", 2, false}, {"college_admin", 3, false}, {"school_admin", 4, true},
	} {
		_, _, c := buildCompPOSTJSON(nil)
		c.Set("user_id", tc.id)
		c.Set("role_code", tc.role)
		require.Equal(t, tc.allowed, canAccessFile(t.Context(), c, "feedback", models.FileRecord{UploaderID: 1}), tc.role)
	}
}

func TestFeedbackInvalidInput(t *testing.T) {
	images := make([]string, 11)
	for i := range images {
		images[i] = "image.png"
	}
	for key, value := range map[string]any{"description": "  ", "module": " ", "location": strings.Repeat("a", 256), "images": images} {
		t.Run(key, func(t *testing.T) {
			body := map[string]any{"module": "首页", "location": "通知", "description": "无法查看"}
			body[key] = value
			_, w, c := buildCompPOSTJSON(body)
			c.Set("user_id", uint(1))
			CreateFeedback(c)
			require.Equal(t, 400, w.Code)
		})
	}
}
