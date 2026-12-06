package controllers

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

// 补录请求最小合法载荷
func supplementBody() map[string]interface{} {
	return map[string]interface{}{
		"comp_id":     1,
		"team_name":   "补录项目",
		"award_level": "省级一等奖",
		"award_name":  "一等奖",
		"award_date":  "2026-05-01",
		"proof_url":   "/api/file/download/award_proof/0123456789abcdef0123456789abcdef_proof.pdf",
		"advisors":    []map[string]string{{"username": "T003", "name": "王指导", "college": "计算机学院"}},
		"members": []map[string]interface{}{{
			"name": "张三", "student_id": "S001", "phone": "13800000000",
			"college": "计算机学院", "is_leader": true,
		}},
	}
}

// 常用期望：事务内赛事锁定查询
func expectCompLockOK(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT .* FROM `comp_directories`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "manager_id", "college_id"}).AddRow(1, 1, 1))
}

// 常用期望：指导教师工号回查命中
func expectTeacherFound(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT .* FROM `users`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "username", "realname", "college", "identity_type"}).
			AddRow(3, "T003", "王指导", "计算机学院", "staff"))
}

// ===================== SubmitStudentAwardSupplement =====================

func TestSubmitSupplement_UserIDTypeError(t *testing.T) {
	mock := setupRegDBMock(t)
	defer mock.ExpectationsWereMet()

	_, w, c := buildAuthPOSTJSON(supplementBody())
	c.Set("user_id", "not-a-uint")
	SubmitStudentAwardSupplement(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "用户ID格式错误")
}

func TestSubmitSupplement_MemberStudentIDBlank(t *testing.T) {
	mock := setupRegDBMock(t)
	defer mock.ExpectationsWereMet()

	body := supplementBody()
	body["members"] = []map[string]interface{}{{
		"name": "张三", "student_id": "   ", "phone": "13800000000",
		"college": "计算机学院", "is_leader": true,
	}}
	_, w, c := buildAuthPOSTJSON(body)
	c.Set("user_id", uint(11))
	SubmitStudentAwardSupplement(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "不能为空")
}

func TestSubmitSupplement_ProjectNameTooLong(t *testing.T) {
	body := supplementBody()
	body["team_name"] = strings.Repeat("赛", 256)
	_, w, c := buildAuthPOSTJSON(body)
	c.Set("user_id", uint(11))
	SubmitStudentAwardSupplement(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "不能超过255字")
}

func TestSubmitSupplement_BeginError(t *testing.T) {
	mock := setupRegDBMock(t)
	defer mock.ExpectationsWereMet()

	mock.ExpectBegin().WillReturnError(fmt.Errorf("begin failed"))

	_, w, c := buildAuthPOSTJSON(supplementBody())
	c.Set("user_id", uint(11))
	SubmitStudentAwardSupplement(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), "服务器内部错误")
}

func TestSubmitSupplement_CompNotFound(t *testing.T) {
	mock := setupRegDBMock(t)
	defer mock.ExpectationsWereMet()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `comp_directories`").
		WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectRollback()

	_, w, c := buildAuthPOSTJSON(supplementBody())
	c.Set("user_id", uint(11))
	SubmitStudentAwardSupplement(c)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "赛事不存在")
}

func TestSubmitSupplement_TeacherNotFound(t *testing.T) {
	mock := setupRegDBMock(t)
	defer mock.ExpectationsWereMet()

	mock.ExpectBegin()
	expectCompLockOK(mock)
	mock.ExpectQuery("SELECT .* FROM `users`").
		WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectRollback()

	_, w, c := buildAuthPOSTJSON(supplementBody())
	c.Set("user_id", uint(11))
	SubmitStudentAwardSupplement(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "不存在或不是教职工")
}

func TestSubmitSupplement_RegQueryError(t *testing.T) {
	mock := setupRegDBMock(t)
	defer func() { assert.NoError(t, mock.ExpectationsWereMet()) }()
	mock.ExpectBegin()
	expectCompLockOK(mock)
	expectTeacherFound(mock)
	expectSupplementMember(mock, 11)
	mock.ExpectQuery("SELECT .* FROM `awards`").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery("SELECT .* FROM `registers`").WillReturnError(fmt.Errorf("db error"))
	mock.ExpectRollback()
	_, w, c := buildAuthPOSTJSON(supplementBody())
	c.Set("user_id", uint(11))
	SubmitStudentAwardSupplement(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSubmitSupplement_AlreadyApproved(t *testing.T) {
	mock := setupRegDBMock(t)
	defer func() { assert.NoError(t, mock.ExpectationsWereMet()) }()
	mock.ExpectBegin()
	expectCompLockOK(mock)
	expectTeacherFound(mock)
	expectSupplementMember(mock, 11)
	date := time.Date(2026, 5, 1, 0, 0, 0, 0, time.Local)
	mock.ExpectQuery("SELECT .* FROM `awards`").WillReturnRows(sqlmock.NewRows([]string{"id", "status", "project_name", "award_level", "award_time"}).AddRow(9, "approved", "补录项目", "省级一等奖", date))
	mock.ExpectQuery("SELECT .* FROM `award_members`").WillReturnRows(sqlmock.NewRows([]string{"award_id", "student_id"}).AddRow(9, 11))
	mock.ExpectRollback()
	_, w, c := buildAuthPOSTJSON(supplementBody())
	c.Set("user_id", uint(11))
	SubmitStudentAwardSupplement(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "已有相同的获奖记录")
}

func TestSubmitSupplement_AwardQueryError(t *testing.T) {
	mock := setupRegDBMock(t)
	defer func() { assert.NoError(t, mock.ExpectationsWereMet()) }()
	mock.ExpectBegin()
	expectCompLockOK(mock)
	expectTeacherFound(mock)
	expectSupplementMember(mock, 11)
	mock.ExpectQuery("SELECT .* FROM `awards`").WillReturnError(fmt.Errorf("db error"))
	mock.ExpectRollback()
	_, w, c := buildAuthPOSTJSON(supplementBody())
	c.Set("user_id", uint(11))
	SubmitStudentAwardSupplement(c)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func expectSupplementMember(mock sqlmock.Sqlmock, actorID uint) {
	mock.ExpectQuery("SELECT .* FROM `users`.*identity_type").WillReturnRows(sqlmock.NewRows([]string{"id", "username", "realname", "college", "major"}).AddRow(actorID, "S001", "张三", "计算机学院", "软件工程"))
}
