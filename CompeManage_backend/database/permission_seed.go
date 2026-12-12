package database

import (
	"CompeManage_backend/models"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 仅在基础数据事务内使用。已有角色与已有权限的组合由管理员维护。
type permissionSeed struct {
	db                       *gorm.DB
	roles                    map[string]uint
	permissions              map[string]models.Permission
	newRoles, newPermissions map[uint]bool
	granted                  map[models.RolePermission]bool
	added                    []models.RolePermission
	err                      error
}

func runPermissionSeed(tx *gorm.DB, fresh bool, apply func(*permissionSeed)) error {
	var roles []models.Role
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "role_code").Order("id").Find(&roles).Error; err != nil {
		return err
	}
	var permissions []models.Permission
	if err := tx.Select("id", "code").Find(&permissions).Error; err != nil {
		return err
	}
	var links []models.RolePermission
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Find(&links).Error; err != nil {
		return err
	}
	seed := permissionSeed{
		db:             tx,
		roles:          map[string]uint{},
		permissions:    map[string]models.Permission{},
		newRoles:       map[uint]bool{},
		newPermissions: map[uint]bool{},
		granted:        map[models.RolePermission]bool{},
	}
	for _, r := range roles {
		seed.roles[r.RoleCode] = r.ID
		seed.newRoles[r.ID] = fresh
	}
	for _, p := range permissions {
		seed.permissions[p.Code] = p
	}
	for _, link := range links {
		seed.granted[link] = true
	}
	apply(&seed)
	if seed.err != nil || len(seed.added) == 0 {
		return seed.err
	}
	if err := tx.Create(&seed.added).Error; err != nil {
		return err
	}
	changed := map[uint]bool{}
	var ids []uint
	for _, link := range seed.added {
		if !changed[link.RoleID] {
			ids = append(ids, link.RoleID)
			changed[link.RoleID] = true
		}
	}
	return tx.Model(&models.Role{}).Where("id IN ?", ids).UpdateColumn("permission_version", gorm.Expr("permission_version + 1")).Error
}

func (seed *permissionSeed) addPermission(p models.Permission) {
	if seed.err != nil {
		return
	}
	if _, exists := seed.permissions[p.Code]; exists {
		return
	}
	if err := seed.db.Create(&p).Error; err != nil {
		seed.err = fmt.Errorf("补齐权限 %s: %w", p.Code, err)
		return
	}
	seed.permissions[p.Code] = p
	seed.newPermissions[p.ID] = true
}

func (seed *permissionSeed) grantRolePermissionsByCode(roleCode string, codes []string) {
	roleID, ok := seed.roles[roleCode]
	if !ok {
		return
	}
	for _, code := range codes {
		p, ok := seed.permissions[code]
		if ok && (seed.newRoles[roleID] || seed.newPermissions[p.ID]) {
			seed.grant(roleID, p.ID)
		}
	}
}

func (seed *permissionSeed) grant(roleID, permissionID uint) {
	link := models.RolePermission{RoleID: roleID, PermissionID: permissionID}
	if !seed.granted[link] {
		seed.granted[link] = true
		seed.added = append(seed.added, link)
	}
}
