package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"github.com/gin-gonic/gin"
	driver "github.com/go-sql-driver/mysql"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Build the frontend first and supply a local MySQL DSN without a database name.
func runBrowserMySQL(t *testing.T, env, script string) *gorm.DB {
	t.Helper()
	dsn := os.Getenv(env + "_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires " + env + "_MYSQL_DSN and Playwright Chromium")
	}
	cfg, err := driver.ParseDSN(dsn)
	require.NoError(t, err)
	require.Empty(t, cfg.DBName)
	require.Equal(t, "tcp", cfg.Net)
	require.Regexp(t, "^127[.]0[.]0[.]1:[0-9]+$", cfg.Addr)
	open := func() *gorm.DB {
		db, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{})
		require.NoError(t, err)
		pool, err := db.DB()
		require.NoError(t, err)
		t.Cleanup(func() { pool.Close() })
		return db
	}
	admin := open()
	cfg.DBName = fmt.Sprintf("feedback_test_%d", time.Now().UnixNano())
	cfg.ParseTime = true
	require.NoError(t, admin.Exec("CREATE DATABASE "+cfg.DBName+" CHARACTER SET utf8mb4").Error)
	t.Cleanup(func() { require.NoError(t, admin.Exec("DROP DATABASE "+cfg.DBName).Error) })
	db := open()
	old := database.DB
	database.DB = db
	defer func() { database.DB = old }()
	require.NoError(t, db.AutoMigrate(&models.Permission{}, &models.Role{}, &models.UserRole{}, &models.RolePermission{}, &models.User{}, &models.Feedback{}, &models.FileRecord{}, &models.College{}, &models.ReviewTask{}))
	require.NoError(t, db.AutoMigrate(&models.SubmissionWindow{}))
	frontend, err := filepath.Abs("../../CompeManage_frontend/CompeManage")
	require.NoError(t, err)
	t.Chdir(t.TempDir())
	viper.SetDefault("jwt.secret", "isolated-feedback-browser-test-secret")
	tokens := map[string]string{}
	for i, key := range []string{"student", "other", "college_admin", "school_admin", "operations"} {
		code, identity := key, "teacher"
		if i < 2 {
			code, identity = "student", "student"
		}
		role := models.Role{RoleCode: code, RoleName: code}
		require.NoError(t, db.Where("role_code = ?", code).FirstOrCreate(&role).Error)
		user := models.User{Username: fmt.Sprintf("F00%d", i), Realname: "测试" + key, College: "测试学院", IdentityType: identity}
		require.NoError(t, db.Create(&user).Error)
		require.NoError(t, db.Create(&models.UserRole{UserID: user.ID, RoleID: role.ID}).Error)
		tokens[key], err = utils.GenerateToken(user.ID, user.Username, code)
		require.NoError(t, err)
	}
	mode := gin.Mode()
	gin.SetMode(gin.ReleaseMode)
	defer gin.SetMode(mode)
	router := gin.New()
	router.Use(gin.Recovery())
	SetupRoutes(router)
	mux := http.NewServeMux()
	mux.Handle("/api/", router)
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join(frontend, "dist"))))
	server := httptest.NewServer(mux)
	defer server.Close()
	fixture, err := json.Marshal(gin.H{"url": server.URL, "tokens": tokens})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script)
	cmd.Dir = frontend
	cmd.Env = append(os.Environ(), env+"_FIXTURE="+string(fixture), "NO_PROXY=127.0.0.1,localhost")
	output, err := cmd.CombinedOutput()
	t.Log(string(output))
	require.NoError(t, err)
	return db
}

func TestAwardWindowBrowserMySQL(t *testing.T) {
	runBrowserMySQL(t, "COMPE_WINDOW", "e2e/award/window-live.mjs")
}

func TestFeedbackBrowserMySQL(t *testing.T) {
	db := runBrowserMySQL(t, "COMPE_FEEDBACK", "e2e/misc/feedback-live.mjs")
	var rows []models.Feedback
	require.NoError(t, db.Order("id").Find(&rows).Error)
	require.Len(t, rows, 2)
	require.Equal(t, "feedback", rows[0].Kind)
	require.Equal(t, "feedback", rows[1].Kind)
	require.Len(t, rows[0].Images, 3)
	require.Equal(t, "resolved", rows[0].Status)
	require.Equal(t, uint(1), rows[0].Revision)
	require.NotEmpty(t, rows[0].Location)
	require.Empty(t, rows[1].Location)
	require.Empty(t, rows[1].Images)
}
