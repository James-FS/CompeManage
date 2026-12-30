package controllers

import (
	"net/http"
	"testing"
	"time"

	"encoding/json"
	"github.com/stretchr/testify/assert"
)

// 多行结果覆盖排序三分支（均分高者前 / 同分早交者前 / 同分同时间小 reg_id 前）+ 分差异常
func TestGetReviewResultList_SortBranches(t *testing.T) {
	mock := setupReviewDBMock(t)
	early := time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local)
	late := early.Add(time.Hour)
	expectReviewReady(mock, false)
	expectReviewWorks(mock, scoredWork{105, "队五", late, 75.0, 75.0}, scoredWork{101, "队一", late, 75.0, 75.0}, scoredWork{102, "队二", late, 80.0, 80.0}, scoredWork{103, "队三", early, 75.0, 75.0})
	_, w, c := buildGET("/api/review/result/list?comp_id=1")
	GetReviewResultList(c)
	assert.NoError(t, mock.ExpectationsWereMet())
	assert.Equal(t, http.StatusOK, w.Code)
	var out struct {
		Data reviewResult `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	var ids []uint
	for i, work := range out.Data.List {
		ids = append(ids, work.RegID)
		assert.Equal(t, i+1, work.Rank)
	}
	assert.Equal(t, []uint{102, 103, 101, 105}, ids)
}
