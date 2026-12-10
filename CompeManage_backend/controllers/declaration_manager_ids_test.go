package controllers

import (
	"testing"

	"CompeManage_backend/models"
	"github.com/stretchr/testify/require"
)

func TestNormalizeDeclarationManagerIDs(t *testing.T) {
	t.Run("legacy single manager", func(t *testing.T) {
		ids, err := normalizeDeclarationManagerIDs(nil, 7, false)
		require.NoError(t, err)
		require.Equal(t, []uint{7}, ids)
	})

	t.Run("preserves order and removes duplicates", func(t *testing.T) {
		ids, err := normalizeDeclarationManagerIDs([]uint{9, 4, 9}, 0, false)
		require.NoError(t, err)
		require.Equal(t, []uint{9, 4}, ids)
	})

	t.Run("rejects an explicitly empty set", func(t *testing.T) {
		ids, err := normalizeDeclarationManagerIDs([]uint{}, 7, false)
		require.Error(t, err)
		require.Nil(t, ids)
	})

	t.Run("rejects zero IDs", func(t *testing.T) {
		ids, err := normalizeDeclarationManagerIDs([]uint{7, 0}, 0, false)
		require.Error(t, err)
		require.Nil(t, ids)
	})
}

func TestCanAccessDeclarationForCoManager(t *testing.T) {
	declaration := models.CompDeclaration{
		ManagerID:  11,
		ManagerIDs: []uint{11, 22},
	}
	coManager := &UserAccessScope{RoleCode: "competition_manager", UserID: 22}
	unassigned := &UserAccessScope{RoleCode: "competition_manager", UserID: 33}

	require.True(t, canAccessDeclaration(coManager, declaration))
	require.False(t, canAccessDeclaration(unassigned, declaration))
}

func TestDeclarationManagerIDsKeepsOrderAndLegacyFallback(t *testing.T) {
	require.Equal(t, []uint{4, 2}, declarationManagerIDs(models.CompDeclaration{
		ManagerID:  4,
		ManagerIDs: []uint{4, 2, 4},
	}))
	require.Equal(t, []uint{7}, declarationManagerIDs(models.CompDeclaration{ManagerID: 7}))
}
