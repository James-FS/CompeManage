package database

import (
	"CompeManage_backend/models"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"testing"
)

func TestCollegeManagerPermissionSeedPreservesRevocations(t *testing.T) {
	seed := permissionSeed{roles: map[string]uint{"college_admin": 2}, permissions: map[string]models.Permission{}}
	for _, code := range []string{"comp:update:own", "reg:config:edit:own", "summary:edit:own", "comp:update:source", "reg:config:edit:source", "summary:edit:source", "declare:audit:source"} {
		seed.permissions[code] = models.Permission{Code: code}
	}
	seed.ensureCollegeManagerPermissions()
	require.NoError(t, seed.err)
	require.Empty(t, seed.added)
}

func TestCollegeManagerPermissionSeedCreatesGrantsAtomically(t *testing.T) {
	previous := DB
	mock := setupUserRoleMigrationDBMock(t)
	t.Cleanup(func() { DB = previous })
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `roles`").WillReturnRows(sqlmock.NewRows([]string{"id", "role_code"}).AddRow(2, "college_admin"))
	mock.ExpectQuery("SELECT .* FROM `permissions`").WillReturnRows(sqlmock.NewRows([]string{"id", "code"}).AddRow(1, "comp").AddRow(2, "reg:config").AddRow(3, "summary").AddRow(4, "declare"))
	mock.ExpectQuery("SELECT .* FROM `role_permissions`").WillReturnRows(sqlmock.NewRows([]string{"role_id", "permission_id"}))
	for i := range 7 {
		mock.ExpectExec("INSERT INTO `permissions`").WillReturnResult(sqlmock.NewResult(int64(i+20), 1))
	}
	mock.ExpectExec("INSERT INTO `role_permissions`").WithArgs(2, 20, 2, 21, 2, 22, 2, 23, 2, 24, 2, 25, 2, 26).WillReturnResult(sqlmock.NewResult(0, 7))
	mock.ExpectExec("UPDATE `roles` SET `permission_version`=permission_version \\+ 1").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, DB.Transaction(func(tx *gorm.DB) error {
		return runPermissionSeed(tx, false, (*permissionSeed).ensureCollegeManagerPermissions)
	}))
	require.NoError(t, mock.ExpectationsWereMet())
}
