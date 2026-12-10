package controllers

import (
	"fmt"
	"strings"

	"CompeManage_backend/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func normalizeCompetitionManagerIDs(ids []uint, legacyID uint, allowEmpty bool) ([]uint, error) {
	if len(ids) == 0 && legacyID > 0 {
		ids = []uint{legacyID}
	}

	normalized := make([]uint, 0, len(ids))
	seen := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			return nil, fmt.Errorf("%w：负责人 ID 无效", errInvalidCompetitionManager)
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		normalized = append(normalized, id)
	}
	if len(normalized) == 0 && !allowEmpty {
		return nil, fmt.Errorf("%w：至少选择一位负责人", errInvalidCompetitionManager)
	}
	return normalized, nil
}

func competitionManagerIDs(comp models.CompDirectory) []uint {
	ids := comp.ManagerIDs
	if len(ids) == 0 && comp.ManagerID > 0 {
		ids = []uint{comp.ManagerID}
	}
	out := make([]uint, 0, len(ids))
	seen := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func isCompetitionManager(comp models.CompDirectory, userID uint) bool {
	if userID == 0 {
		return false
	}
	for _, id := range competitionManagerIDs(comp) {
		if id == userID {
			return true
		}
	}
	return false
}

// competitionManagerMatch builds the membership test shared by scoped queries.
// The legacy column is consulted only for rows not yet backfilled, so removing
// a manager from manager_ids cannot leave access through manager_id behind.
func competitionManagerMatch(alias, managerIDExpr string) string {
	alias = strings.TrimSpace(alias)
	managerIDExpr = strings.TrimSpace(managerIDExpr)
	return fmt.Sprintf(`(JSON_CONTAINS(COALESCE(%[1]s.manager_ids, JSON_ARRAY()), JSON_ARRAY(%[2]s))
		OR ((%[1]s.manager_ids IS NULL OR JSON_LENGTH(%[1]s.manager_ids) = 0) AND %[1]s.manager_id = %[2]s))`, alias, managerIDExpr)
}

func whereCompetitionManager(query *gorm.DB, alias string, userID uint) *gorm.DB {
	return query.Where(competitionManagerMatch(alias, "?"), userID, userID)
}

func sameCompetitionManagerOrder(left, right []uint) bool {
	if len(left) != len(right) {
		return false
	}
	for index, id := range left {
		if right[index] != id {
			return false
		}
	}
	return true
}

func primaryCompetitionManagerID(ids []uint) uint {
	if len(ids) == 0 {
		return 0
	}
	return ids[0]
}

func declarationManagerIDs(declaration models.CompDeclaration) []uint {
	ids := declaration.ManagerIDs
	if len(ids) == 0 && declaration.ManagerID > 0 {
		ids = []uint{declaration.ManagerID}
	}
	out := make([]uint, 0, len(ids))
	seen := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func normalizeDeclarationManagerIDs(ids []uint, legacyID uint, allowEmpty bool) ([]uint, error) {
	if ids == nil {
		return normalizeCompetitionManagerIDs(nil, legacyID, allowEmpty)
	}
	return normalizeCompetitionManagerIDs(ids, 0, allowEmpty)
}

func declarationManagerMatch(alias, managerIDExpr string) string {
	alias = strings.TrimSpace(alias)
	managerIDExpr = strings.TrimSpace(managerIDExpr)
	return fmt.Sprintf(`(JSON_CONTAINS(COALESCE(%[1]s.manager_ids, JSON_ARRAY()), JSON_ARRAY(%[2]s))
		OR ((%[1]s.manager_ids IS NULL OR JSON_LENGTH(%[1]s.manager_ids) = 0) AND %[1]s.manager_id = %[2]s))`, alias, managerIDExpr)
}

func populateDeclarationManagers(db *gorm.DB, declarations []models.CompDeclaration) error {
	ids := make([]uint, 0)
	seen := make(map[uint]struct{})
	for _, declaration := range declarations {
		for _, id := range declarationManagerIDs(declaration) {
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}

	byID := make(map[uint]models.CompetitionManagerInfo, len(ids))
	if len(ids) > 0 {
		var users []models.User
		if err := db.Model(&models.User{}).Select("id", "username", "realname", "college").Where("id IN ?", ids).Find(&users).Error; err != nil {
			return err
		}
		for _, user := range users {
			byID[user.ID] = models.CompetitionManagerInfo{ID: user.ID, Username: user.Username, Realname: user.Realname, College: user.College}
		}
	}

	for i := range declarations {
		managerIDs := declarationManagerIDs(declarations[i])
		declarations[i].ManagerIDs = managerIDs
		declarations[i].Managers = make([]models.CompetitionManagerInfo, 0, len(managerIDs))
		for _, id := range managerIDs {
			if manager, exists := byID[id]; exists {
				declarations[i].Managers = append(declarations[i].Managers, manager)
			}
		}
	}
	return nil
}

// Only return the small public profile needed by manager selectors and directory pages.
func populateCompetitionManagers(db *gorm.DB, comps []models.CompDirectory) error {
	ids := make([]uint, 0)
	seen := make(map[uint]struct{})
	for _, comp := range comps {
		for _, id := range competitionManagerIDs(comp) {
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		for i := range comps {
			comps[i].ManagerIDs = []uint{}
			comps[i].Managers = []models.CompetitionManagerInfo{}
		}
		return nil
	}

	var users []models.User
	if err := db.Model(&models.User{}).Select("id", "username", "realname", "college").Where("id IN ?", ids).Find(&users).Error; err != nil {
		return err
	}
	byID := make(map[uint]models.CompetitionManagerInfo, len(users))
	for _, user := range users {
		byID[user.ID] = models.CompetitionManagerInfo{ID: user.ID, Username: user.Username, Realname: user.Realname, College: user.College}
	}
	for i := range comps {
		managerIDs := competitionManagerIDs(comps[i])
		comps[i].ManagerIDs = managerIDs
		managers := make([]models.CompetitionManagerInfo, 0, len(managerIDs))
		for _, id := range managerIDs {
			if manager, exists := byID[id]; exists {
				managers = append(managers, manager)
			}
		}
		comps[i].Managers = managers
	}
	return nil
}

func validateCompetitionManagerIDs(c *gin.Context, tx *gorm.DB, ids []uint) ([]models.User, error) {
	managers := make([]models.User, 0, len(ids))
	for _, id := range ids {
		manager, err := findCompetitionManager(c, tx, id)
		if err != nil {
			return nil, err
		}
		managers = append(managers, manager)
	}
	return managers, nil
}

func promoteCompetitionManagers(tx *gorm.DB, ids []uint) ([]RolePromotion, error) {
	promotions := make([]RolePromotion, 0)
	for _, id := range ids {
		oldRoleID, newRoleID, err := promoteCompetitionManagerIfTeacher(tx, id)
		if err != nil {
			return nil, err
		}
		if oldRoleID != 0 {
			promotions = append(promotions, RolePromotion{UserID: id, OldRoleID: oldRoleID, NewRoleID: newRoleID})
		}
	}
	return promotions, nil
}
