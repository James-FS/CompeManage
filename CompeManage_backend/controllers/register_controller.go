package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const MaxPageSize = 100

type UserListReq struct {
	Page     int    `form:"page" binding:"required,min=1"`
	PageSize int    `form:"page_size" binding:"required,min=1,max=100"`
	Role     string `form:"role" binding:"required"`
	Search   string `form:"search"`
}

type UserListResp struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	College  string `json:"college"`
	Grade    string `json:"grade"`
	RoleCode string `json:"role_code,omitempty"`
}

func isValidTime(t time.Time) bool {
	return !t.IsZero() && t.Year() > 1970
}

func checkUserIsAdmin(ctx context.Context, userID uint) bool {
	var count int64

	err := database.DB.WithContext(ctx).Table("user_roles").
		Joins("JOIN roles ON roles.id = user_roles.role_id").
		Where("user_roles.user_id = ? AND roles.role_code LIKE ?", userID, "%admin%").
		Count(&count).Error

	if err != nil {
		return false
	}

	return count > 0
}

func GetUserList(c *gin.Context) {
	var req UserListReq

	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}

	if req.PageSize > 50 {
		req.PageSize = 50
	}

	scope, scoped := requestAccessScopeIfAvailable(c)
	if !scoped {
		return
	}
	managedCollege := ""
	if scope != nil && scope.IsCollegeAdmin() {
		var err error
		managedCollege, err = collegeNameForAwardScope(database.DB.WithContext(c.Request.Context()), scope)
		if err != nil {
			utils.InternalServerError(c, "查询管理学院失败", err)
			return
		}
	}

	// 构造缓存 key
	// P6：teacher 一路的语义由「角色」改为「身份」，加版本后缀避免复用语义变更前的旧缓存。
	// 2026-10-31 合并说明：GetUserList 的 Redis 缓存保持移除（2026-10-29 需求：
	// 教师名单不得因缓存冻结而查不到人，此前 college 缓存扩展版本同样存在冻结风险；
	// 列表规模小，直接查库）。保留 develop 新增的院管 college 维度过滤（见下）。
	ctx := c.Request.Context()

	// 2026-10-29：移除本接口 Redis 缓存（曾为差异点根因之一：名单快照可冻结 5 分钟，
	// 角色/身份调整后检索不到人；列表规模小，直接查库）。

	// 2026-10-29：teacher 候选=全校各部门教职工（身份口径），见下；其余（student 等）
	// 保持按角色取人，行为不变。
	var query *gorm.DB
	if req.Role == "teacher" {
		// 需求 2026-10-29：指导老师候选=全校各部门教职工（身份口径 identity_type='staff'），
		// 不再排除带管理/专家角色的教职工——先任教师（仅 teacher 角色或无角色）此前被
		// NOT EXISTS 防御性过滤整体排除，导致按工号检索不到本人。
		query = database.DB.WithContext(ctx).Model(&models.User{}).
			Where("users.delete_time IS NULL").
			Where("users.identity_type = 'staff'")
	} else if req.Role == "award_advisor" {
		query = awardAdvisorCandidates(database.DB.WithContext(ctx).Model(&models.User{}))
	} else {
		query = database.DB.WithContext(ctx).Model(&models.User{}).
			Joins("LEFT JOIN user_roles ON user_roles.user_id = users.id").
			Joins("LEFT JOIN roles ON roles.id = user_roles.role_id").
			Where("roles.role_code = ?", req.Role).
			Where("users.delete_time IS NULL")
	}
	query = query.Select("users.id, users.realname, users.username, users.college, users.grade")
	if managedCollege != "" {
		query = query.Where("users.college = ?", managedCollege)
	}

	if req.Search != "" {
		query = query.Where(
			"users.realname LIKE ? OR users.username LIKE ?",
			"%"+req.Search+"%",
			"%"+req.Search+"%",
		)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		utils.InternalServerError(c, "统计用户数失败", err)
		return
	}

	var users []models.User
	offset := (req.Page - 1) * req.PageSize

	if err := query.
		Order("users.create_time DESC").
		Offset(offset).
		Limit(req.PageSize).
		Find(&users).Error; err != nil {
		utils.InternalServerError(c, "查询用户列表失败", err)
		return
	}

	roleByUser := make(map[uint]string)
	if req.Role == "award_advisor" && len(users) > 0 {
		ids := make([]uint, 0, len(users))
		for _, user := range users {
			ids = append(ids, user.ID)
		}
		var roleRows []struct {
			UserID   uint
			RoleCode string
		}
		if err := database.DB.WithContext(ctx).
			Table("user_roles").
			Select("user_roles.user_id AS user_id, roles.role_code AS role_code").
			Joins("JOIN roles ON roles.id = user_roles.role_id AND roles.delete_time IS NULL").
			Where("user_roles.user_id IN ?", ids).
			Scan(&roleRows).Error; err != nil {
			utils.InternalServerError(c, "查询指导老师角色失败", err)
			return
		}
		for _, row := range roleRows {
			roleByUser[row.UserID] = row.RoleCode
		}
	}

	var respList []UserListResp
	for _, user := range users {
		item := UserListResp{
			ID:       user.ID,
			Name:     user.Realname,
			Username: user.Username,
			College:  user.College,
			Grade:    user.Grade,
		}
		if req.Role == "award_advisor" {
			item.RoleCode = roleByUser[user.ID]
			if item.RoleCode == "" {
				item.RoleCode = "teacher"
			}
		}
		respList = append(respList, item)
	}

	respData := gin.H{
		"list":      respList,
		"total":     total,
		"page":      req.Page,
		"page_size": req.PageSize,
	}

	utils.Success(c, respData)
}
