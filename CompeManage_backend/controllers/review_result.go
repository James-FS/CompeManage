package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"cmp"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type reviewWork struct {
	Rank        int       `json:"rank"`
	RegID       uint      `json:"reg_id"`
	TeamName    string    `json:"team_name"`
	Track       string    `json:"track"`
	Members     []string  `json:"members"`
	AvgScore    *float64  `json:"avg_score"`
	Scores      []gin.H   `json:"scores"`
	IsAbnormal  bool      `json:"is_abnormal"`
	SubmittedAt time.Time `json:"submitted_at"`
	reg         *models.Register
}

// 初始化时每名专家评审所有已提交作品。以当前作品和任务为准，防止漏掉后补交或尚未分配的作品。
func rankedReviewWorks(db *gorm.DB, compID uint) ([]reviewWork, bool, error) {
	var regs []models.Register
	if err := db.Where("comp_id = ? AND status IN (1,4) AND work_attachment_url <> ''", compID).
		Preload("Members").Preload("Leader", func(q *gorm.DB) *gorm.DB { return q.Select("id, username, realname") }).
		Find(&regs).Error; err != nil {
		return nil, false, err
	}
	if len(regs) == 0 {
		return []reviewWork{}, false, nil
	}

	var experts []struct {
		ID, ExpertID uint
		Realname     string
	}
	if err := db.Model(&models.ReviewTask{}).Select("review_tasks.id, review_tasks.expert_id, u.realname").
		Joins("LEFT JOIN users u ON u.id = review_tasks.expert_id AND u.delete_time IS NULL").
		Where("review_tasks.comp_id = ?", compID).Find(&experts).Error; err != nil {
		return nil, false, err
	}
	var records []models.ReviewRecord
	if err := db.Where("comp_id = ? AND status = 1 AND score IS NOT NULL", compID).Find(&records).Error; err != nil {
		return nil, false, err
	}
	byWorkTask := make(map[[2]uint]models.ReviewRecord, len(records))
	for _, r := range records {
		byWorkTask[[2]uint{r.RegID, r.TaskID}] = r
	}

	complete := len(experts) > 0
	list := make([]reviewWork, len(regs))
	for i := range regs {
		reg := &regs[i]
		item := reviewWork{RegID: reg.ID, TeamName: reg.TeamName, Track: reg.Track, SubmittedAt: reg.UpdatedAt, reg: reg}
		if strings.TrimSpace(item.TeamName) == "" {
			item.TeamName = reg.Leader.Realname
		}
		hasLeader := false
		for _, m := range reg.Members {
			item.Members = append(item.Members, m.Name)
			if m.StudentID == reg.Leader.Username {
				hasLeader = true
			}
		}
		if !hasLeader && reg.Leader.ID != 0 {
			item.Members = append(item.Members, reg.Leader.Realname)
			reg.Members = append(reg.Members, models.RegMember{StudentID: reg.Leader.Username, Name: reg.Leader.Realname})
		}
		var sum float64
		low, high := 100.0, 0.0
		for _, expert := range experts {
			r, ok := byWorkTask[[2]uint{reg.ID, expert.ID}]
			if !ok || r.ExpertID != expert.ExpertID {
				complete = false
				continue
			}
			score := *r.Score
			sum += score
			low, high = min(low, score), max(high, score)
			item.Scores = append(item.Scores, gin.H{"expert_name": expert.Realname, "score": score, "comment": r.Comment})
		}
		if len(item.Scores) > 0 {
			average := math.Round(sum*10/float64(len(item.Scores))) / 10
			item.AvgScore = &average
		}
		item.IsAbnormal = high-low >= 30
		list[i] = item
	}
	slices.SortFunc(list, func(a, b reviewWork) int {
		var scoreOrder int
		if a.AvgScore != nil && b.AvgScore != nil {
			scoreOrder = cmp.Compare(*b.AvgScore, *a.AvgScore)
		} else {
			scoreOrder = cmp.Compare(len(b.Scores), len(a.Scores))
		}
		return cmp.Or(scoreOrder, a.SubmittedAt.Compare(b.SubmittedAt), cmp.Compare(a.RegID, b.RegID))
	})
	for i := range list {
		list[i].Rank = i + 1
	}
	return list, complete, nil
}

type reviewResult struct {
	CompID          uint         `json:"comp_id"`
	CompName        string       `json:"comp_name"`
	ReviewEndTime   time.Time    `json:"review_end_time"`
	AllReviewed     bool         `json:"all_reviewed"`
	HasAward        bool         `json:"has_award"`
	AwardHierarchy  []string     `json:"award_hierarchy"`
	List            []reviewWork `json:"list"`
	Total           int          `json:"total"`
	participantType int8
}

// 确认时先按权限锁定赛事，再读取配置、名单和排名，串行化同一赛事的两次确认。
func loadReviewResult(c *gin.Context, db *gorm.DB, compID uint, confirm bool) (*reviewResult, bool) {
	scope, ok := requestAccessScopeIfAvailable(c)
	if !ok {
		return nil, false
	}
	q := applyCompetitionScope(db.Model(&models.CompDirectory{}), scope, "comp_directories")
	if confirm {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var comp models.CompDirectory
	if err := q.Select("id, comp_name").First(&comp, compID).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			utils.InternalServerError(c, "查询赛事失败", err)
		} else if scope != nil && !scope.IsSchoolAdmin() {
			utils.Forbidden(c, "无权访问该赛事")
		} else {
			utils.NotFound(c, "赛事不存在")
		}
		return nil, false
	}
	var detail models.CompDetail
	if err := db.Where("comp_id = ? AND need_review = 1", compID).First(&detail).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.NotFound(c, "赛事配置不存在或未开启专家评审")
		} else {
			utils.InternalServerError(c, "查询评审配置失败", err)
		}
		return nil, false
	}
	if confirm && (!isValidTime(detail.ReviewEndTime) || time.Now().Before(detail.ReviewEndTime)) {
		utils.BadRequest(c, "评审尚未结束，无法确认结果")
		return nil, false
	}
	var count int64
	if err := db.Model(&models.Award{}).Where("comp_id = ? AND source = ?", compID, "review").Count(&count).Error; err != nil {
		utils.InternalServerError(c, "查询评审获奖名单失败", err)
		return nil, false
	}
	if confirm && count > 0 {
		utils.Error(c, 409, 409, "该赛事已生成获奖名单")
		return nil, false
	}
	result := &reviewResult{CompID: compID, CompName: comp.CompName, ReviewEndTime: detail.ReviewEndTime, HasAward: count > 0, participantType: detail.ParticipantType}
	if detail.AwardHierarchy != "" {
		if err := json.Unmarshal([]byte(detail.AwardHierarchy), &result.AwardHierarchy); err != nil {
			utils.InternalServerError(c, "读取奖项等级配置失败", err)
			return nil, false
		}
		for i, level := range result.AwardHierarchy {
			result.AwardHierarchy[i] = strings.TrimSpace(level)
		}
	}
	list, complete, err := rankedReviewWorks(db, compID)
	if err != nil {
		utils.InternalServerError(c, "读取作品及评分失败", err)
		return nil, false
	}
	result.List, result.Total, result.AllReviewed = list, len(list), complete
	return result, true
}

func GetReviewResultList(c *gin.Context) {
	if c.Query("comp_id") == "" {
		utils.BadRequest(c, "缺少 comp_id 参数")
		return
	}
	compID, err := strconv.ParseUint(c.Query("comp_id"), 10, 32)
	if err != nil || compID == 0 {
		utils.BadRequest(c, "comp_id 参数格式错误")
		return
	}
	result, ok := loadReviewResult(c, database.DB.WithContext(c.Request.Context()), uint(compID), false)
	if ok {
		utils.Success(c, result)
	}
}

type reviewQuota struct {
	Level string `json:"level" binding:"required"`
	Count *int   `json:"count" binding:"required,gte=0"`
}

// 只取请求中的名额，顺序和权重完全由配置决定。逐项检查剩余名额，超额时不截断。
func reviewAwardRanks(levels []string, counts []reviewQuota, works int) ([]int, error) {
	slots := make(map[string]int, len(levels))
	for _, level := range levels {
		_, exists := slots[level]
		if exists || level == "" || len([]rune(level)) > 100 {
			return nil, errors.New("请先在报名设置中修正空白、过长或重复的奖项等级")
		}
		slots[level] = -1
	}
	remaining := works
	for _, item := range counts {
		n, known := slots[item.Level]
		if !known {
			return nil, errors.New("提交的奖项等级不在赛事配置中")
		}
		if n != -1 {
			return nil, errors.New("不能重复填写同一奖项等级")
		}
		if *item.Count > remaining {
			return nil, errors.New("获奖名额超过已评审作品总数")
		}
		remaining -= *item.Count
		slots[item.Level] = *item.Count
	}
	if remaining == works {
		return nil, errors.New("至少分配一个获奖名额")
	}
	ranks := make([]int, 0, works-remaining)
	for i, level := range levels {
		for range slots[level] {
			ranks = append(ranks, i+1)
		}
	}
	return ranks, nil
}

func ConfirmReviewResult(c *gin.Context) {
	var req struct {
		CompID      uint          `json:"comp_id" binding:"required"`
		Category    string        `json:"award_category" binding:"required"`
		Date        string        `json:"award_date" binding:"required"`
		AwardCounts []reviewQuota `json:"award_counts" binding:"required,min=1,dive"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "请填写获奖类别、日期和各奖级的非负整数名额")
		return
	}
	date, err := time.ParseInLocation(time.DateOnly, req.Date, time.Local)
	if err != nil || date.Year() < 1000 || !validStudentAwardCategory(req.Category) {
		utils.BadRequest(c, "请填写有效的实际获奖类别和日期")
		return
	}
	tx := database.DB.WithContext(c.Request.Context()).Begin()
	if tx.Error != nil {
		utils.InternalServerError(c, "开启评审确认事务失败", tx.Error)
		return
	}
	defer tx.Rollback()
	result, ok := loadReviewResult(c, tx, req.CompID, true)
	if !ok {
		return
	}
	if !result.AllReviewed {
		utils.BadRequest(c, "没有可发奖作品或还有作品未完成评审，无法确认结果")
		return
	}
	ranks, err := reviewAwardRanks(result.AwardHierarchy, req.AwardCounts, result.Total)
	if err != nil {
		utils.BadRequest(c, err.Error())
		return
	}

	winners := result.List[:len(ranks)]
	var numbers []string
	for _, item := range winners {
		for _, m := range item.reg.Members {
			numbers = append(numbers, m.StudentID)
		}
	}
	var users []models.User
	if err := tx.Scopes(studentAccountScope).Where("username IN ?", numbers).Find(&users).Error; err != nil {
		utils.InternalServerError(c, "读取获奖成员失败", err)
		return
	}
	students := make(map[string]models.User, len(users))
	for _, u := range users {
		students[u.Username] = u
	}
	for i, item := range winners {
		reg := item.reg
		if reg.Leader.ID == 0 {
			utils.BadRequest(c, "获奖作品的负责人账号无效，请核对报名信息")
			return
		}
		level := result.AwardHierarchy[ranks[i]-1]
		award := models.Award{
			CompID: req.CompID, RegID: reg.ID, ProjectName: item.TeamName, Track: reg.Track, AdvisorInfo: reg.AdvisorInfo,
			LevelRank: ranks[i], AwardLevel: req.Category + level, AwardCategory: req.Category, AwardName: level,
			Status: "approved", Source: "review", AwardTime: &date, MembersMigrated: true,
		}
		if len(reg.Members) > 1 || result.participantType == 2 {
			award.ParticipationType = "team"
		} else if result.participantType == 1 {
			award.ParticipationType = "individual"
		}
		seen := make(map[uint]bool)
		for _, m := range reg.Members {
			u, found := students[m.StudentID]
			if !found || seen[u.ID] {
				utils.BadRequest(c, "作品「"+item.TeamName+"」有未匹配或重复的成员，请核对报名信息")
				return
			}
			seen[u.ID] = true
			member := models.AwardMember{StudentID: u.ID, RegID: &reg.ID, Name: u.Realname, StudentNumber: u.Username, College: u.College, Major: u.Major, Phone: m.Phone, Email: m.Email, IsLeader: u.ID == reg.LeaderID}
			if u.ClassName != nil {
				member.Class = *u.ClassName
			}
			award.Members = append(award.Members, member)
		}
		if err := tx.Create(&award).Error; err != nil {
			utils.InternalServerError(c, "创建获奖记录及成员失败", err)
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		utils.InternalServerError(c, "确认结果失败", err)
		return
	}
	invalidateDashboard(c.Request.Context())
	utils.SuccessWithMessage(c, "获奖名单已生成", gin.H{"total_awards": len(winners)})
}
