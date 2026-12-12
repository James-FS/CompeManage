package database

import (
	"CompeManage_backend/models"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSeedRolePermissionsPreservesRevokedDefaults(t *testing.T) {
	seed := permissionSeed{
		roles:       map[string]uint{"competition_manager": 3},
		permissions: map[string]models.Permission{"award:audit": {ID: 5}},
		granted:     map[models.RolePermission]bool{},
	}
	grant := func() { seed.grantRolePermissionsByCode("competition_manager", []string{"award:audit"}) }
	grant()
	require.Empty(t, seed.added)
	seed.newPermissions = map[uint]bool{5: true}
	grant()
	grant()
	require.Equal(t, []models.RolePermission{{RoleID: 3, PermissionID: 5}}, seed.added)
}
