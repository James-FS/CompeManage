package controllers

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
)

// 补录 body：去掉 advisors（覆盖 req.Advisors == nil 分支）
func supplementBodyNoAdvisors() map[string]interface{} {
	body := supplementBody()
	delete(body, "advisors")
	return body
}

func TestSubmitSupplement_RequiresProjectName(t *testing.T) {
	for _, projectName := range []string{"", " \t\n "} {
		body := supplementBody()
		body["team_name"] = projectName
		_, w, c := buildAuthPOSTJSON(body)
		c.Set("user_id", uint(11))
		SubmitStudentAwardSupplement(c)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "请填写获奖项目名称")
	}
}

// advisors 为 nil + 赛事查询失败
func TestSubmitSupplement_AdvisorsNilCompQueryError(t *testing.T) {
	mock := setupRegDBMock(t)
	defer mock.ExpectationsWereMet()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `comp_directories`").
		WillReturnError(fmt.Errorf("db error"))
	mock.ExpectRollback()

	_, w, c := buildAuthPOSTJSON(supplementBodyNoAdvisors())
	c.Set("user_id", uint(11))
	SubmitStudentAwardSupplement(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestSubmitSupplement_MemberLookup(t *testing.T) {
	for _, test := range []struct {
		name          string
		rows          *sqlmock.Rows
		databaseError error
		status        int
		message       string
	}{
		{name: "not found", rows: sqlmock.NewRows([]string{"id"}), status: http.StatusBadRequest, message: "参赛成员学号不存在"},
		{name: "query failed", databaseError: fmt.Errorf("conn lost"), status: http.StatusInternalServerError, message: "服务器内部错误"},
		{name: "applicant missing from roster", rows: sqlmock.NewRows([]string{"id", "username"}).AddRow(99, "S001"), status: http.StatusBadRequest, message: "申报人必须是参赛成员"},
	} {
		t.Run(test.name, func(t *testing.T) {
			mock := setupRegDBMock(t)
			defer func() { assert.NoError(t, mock.ExpectationsWereMet()) }()
			mock.ExpectBegin()
			expectCompLockOK(mock)
			expectTeacherFound(mock)
			query := mock.ExpectQuery("SELECT .* FROM `users`.*identity_type")
			if test.databaseError != nil {
				query.WillReturnError(test.databaseError)
			} else {
				query.WillReturnRows(test.rows)
			}
			mock.ExpectRollback()
			_, w, c := buildAuthPOSTJSON(supplementBody())
			c.Set("user_id", uint(11))
			SubmitStudentAwardSupplement(c)
			assert.Equal(t, test.status, w.Code)
			assert.Contains(t, w.Body.String(), test.message)
		})
	}
}
