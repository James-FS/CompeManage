package database

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestBackfillDeclarationManagerIDs(t *testing.T) {
	previous := DB
	mock := setupUserRoleMigrationDBMock(t)
	t.Cleanup(func() { DB = previous })

	mock.ExpectExec("UPDATE comp_declarations").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE comp_declarations").WillReturnResult(sqlmock.NewResult(0, 1))

	require.NoError(t, BackfillDeclarationManagerIDs(DB))
	require.NoError(t, mock.ExpectationsWereMet())
}
