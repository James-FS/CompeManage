package controllers

import (
	"testing"

	"CompeManage_backend/database"
	"CompeManage_backend/models"
	"github.com/stretchr/testify/require"
)

func TestAwardTracksMigrationMySQL(t *testing.T) {
	db := newAwardMySQLTestDB(t)
	user := models.User{Username: "AWARD-MIGRATION", IdentityType: "student"}
	require.NoError(t, db.Create(&user).Error)
	comp := models.CompDirectory{CompCode: "LEGTRACK", CompName: "迁移测试", Year: 2026, ManagerID: user.ID}
	plain := models.CompDirectory{CompCode: "NO-TRACK", CompName: "普通赛事", Year: 2026, ManagerID: user.ID}
	require.NoError(t, db.Create(&comp).Error)
	require.NoError(t, db.Create(&plain).Error)
	key := database.AwardProjectKey("旧获奖项目")
	award := models.Award{CompID: comp.ID, ProjectName: "旧获奖项目", ProjectKey: &key, Track: "旧赛道", Status: "approved", AdvisorInfo: "[]", MembersMigrated: true}
	require.NoError(t, db.Create(&award).Error)
	member := models.AwardMember{AwardID: award.ID, StudentID: user.ID, StudentNumber: user.Username}
	require.NoError(t, db.Create(&member).Error)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_award_project ON awards (comp_id, project_key)").Error)

	require.NoError(t, database.PrepareAwardTracks(db))
	require.NoError(t, database.PrepareAwardTracks(db))
	require.False(t, db.Migrator().HasIndex(&models.Award{}, "idx_award_project"))
	require.NoError(t, db.First(&comp, comp.ID).Error)
	require.True(t, comp.AwardTracksEnabled)
	require.NoError(t, db.First(&plain, plain.ID).Error)
	require.False(t, plain.AwardTracksEnabled)
	require.NoError(t, db.First(&award, award.ID).Error)
	require.Equal(t, "旧获奖项目", award.ProjectName)
	require.NoError(t, db.First(&member, member.ID).Error)
	require.Equal(t, award.ID, member.AwardID)

	// An index with the old name but unrelated columns must not be dropped.
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_award_project ON awards (comp_id, id)").Error)
	require.ErrorContains(t, database.PrepareAwardTracks(db), "与旧获奖唯一索引定义不符")
	require.True(t, db.Migrator().HasIndex(&models.Award{}, "idx_award_project"))
}
