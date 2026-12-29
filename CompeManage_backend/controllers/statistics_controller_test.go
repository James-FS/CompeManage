package controllers

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"CompeManage_backend/database"
	"CompeManage_backend/middleware"
	"CompeManage_backend/models"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestCacheInvalidationAfterCommitMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Notice{}, &models.CacheInvalidationEvent{}))
	require.NoError(t, database.InstallCacheInvalidationOutbox(db))
	ensureRedisForUserList(t)
	ctx := database.WithCacheEvents(t.Context())
	other := database.WithCacheEvents(t.Context())
	key := middleware.VersionedCacheKey(ctx, middleware.NoticeListCache, "latest")
	require.NoError(t, db.WithContext(ctx).Create(&models.Notice{Title: "first"}).Error)
	require.NoError(t, db.WithContext(other).Create(&models.Notice{Title: "second"}).Error)
	middleware.InvalidateCaches(ctx, middleware.NoticeListCache)
	next := middleware.VersionedCacheKey(ctx, middleware.NoticeListCache, "latest")
	require.NotEqual(t, key, next)
	var events []models.CacheInvalidationEvent
	require.NoError(t, db.Find(&events).Error)
	require.Len(t, events, 1)
	// 模拟后台任务先领取并发布第二条事件，随后同步路径不应再刷新。
	require.NoError(t, db.Delete(&events).Error)
	middleware.InvalidateCaches(other, middleware.NoticeListCache)
	require.Equal(t, next, middleware.VersionedCacheKey(ctx, middleware.NoticeListCache, "latest"))
}

func TestDashboardCompetitionConcurrentCacheMiss(t *testing.T) {
	ensureRedisForUserList(t)
	previous := database.DB
	t.Cleanup(func() { database.DB = previous })
	mock := setupUserManageDBMock(t)
	mock.ExpectQuery("SELECT count").WillDelayFor(100 * time.Millisecond).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	var wg sync.WaitGroup
	for range 8 {
		_, w, c := buildGET("/api/statistics/dashboard/competitions")
		c.Set("user_id", uint(5))
		c.Set("role_code", "school_admin")
		wg.Go(func() {
			GetDashboardCompetitionStats(c)
			assert.Equal(t, http.StatusOK, w.Code)
			assert.Contains(t, w.Body.String(), `"total":0`)
		})
	}
	wg.Wait()
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDashboardCompetitionCache(t *testing.T) {
	ensureRedisForUserList(t)
	previous := database.DB
	t.Cleanup(func() { database.DB = previous })
	mock := setupUserManageDBMock(t)
	request := func(query, name string) {
		t.Helper()
		_, w, c := buildGET("/api/statistics/dashboard/competitions?" + query)
		c.Set("user_id", uint(5))
		c.Set("role_code", "school_admin")
		GetDashboardCompetitionStats(c)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var response struct {
			Data competitionStatsPage `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		require.Equal(t, int64(22), response.Data.Total)
		require.Len(t, response.Data.List, 1)
		require.Equal(t, name, response.Data.List[0].CompName)
	}
	expectQuery := func(name string) {
		mock.ExpectQuery("SELECT count").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(22))
		mock.ExpectQuery("SELECT .*").WillReturnRows(sqlmock.NewRows([]string{"id", "comp_name"}).AddRow(1, name))
	}
	for _, query := range []string{
		"page=1", "page_size=1", "page=2&page_size=1", "ranking=true",
		"year=2025", "year=2026", "college=A", "name=A", "level=A", "sort=reg_count", "sort=reg_count&order=ascending",
	} {
		expectQuery(query)
		request(query, query)
		request(query, query)
	}
	middleware.InvalidateCaches(t.Context(), middleware.DashboardCache)
	expectQuery("updated")
	request("page=1", "updated")
	require.NoError(t, mock.ExpectationsWereMet())
}

func setupStatsDBMock(t *testing.T) sqlmock.Sqlmock {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	assert.NoError(t, err)
	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	assert.NoError(t, err)
	database.DB = gormDB
	return mock
}

// ===================== calcPercent =====================

func TestCalcPercent(t *testing.T) {
	tests := []struct {
		name        string
		numerator   int64
		denominator int64
		expected    float64
	}{
		{name: "zero denominator", numerator: 10, denominator: 0, expected: 0},
		{name: "both zero", numerator: 0, denominator: 0, expected: 0},
		{name: "100 percent", numerator: 100, denominator: 100, expected: 100},
		{name: "50 percent", numerator: 1, denominator: 2, expected: 50},
		{name: "33.33 percent", numerator: 1, denominator: 3, expected: 33.33},
		{name: "0 percent", numerator: 0, denominator: 100, expected: 0},
		{name: "small fraction", numerator: 1, denominator: 3, expected: 33.33},
		{name: "large numbers", numerator: 12345, denominator: 100000, expected: 12.34},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := calcPercent(tt.numerator, tt.denominator)
			assert.InDelta(t, tt.expected, result, 0.01)
		})
	}
}

// ===================== maxInt64 =====================

func TestMaxInt64(t *testing.T) {
	tests := []struct {
		name     string
		a        int64
		b        int64
		expected int64
	}{
		{name: "a greater", a: 10, b: 5, expected: 10},
		{name: "b greater", a: 3, b: 7, expected: 7},
		{name: "equal", a: 5, b: 5, expected: 5},
		{name: "both negative", a: -3, b: -7, expected: -3},
		{name: "negative and positive", a: -1, b: 1, expected: 1},
		{name: "both zero", a: 0, b: 0, expected: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, maxInt64(tt.a, tt.b))
		})
	}
}

// ===================== GetStatisticsDashboard =====================

func TestGetStatisticsDashboard_Unauthorized(t *testing.T) {
	mock := setupStatsDBMock(t)
	defer mock.ExpectationsWereMet()

	_, w, c := buildGET("/api/statistics/dashboard")
	GetStatisticsDashboard(c)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), "未登录")
}
