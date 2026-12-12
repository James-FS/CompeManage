package database

import (
	"fmt"
	"strings"
	"testing"

	"CompeManage_backend/config"

	"CompeManage_backend/models"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ===================== db.go 生命周期（隔离 MySQL） =====================

// Init/InitWithoutMigrate/autoMigrate/GetDB：指向隔离库执行，绝不触碰业务库
func TestDBLifecycleMySQL_InitAndMigrate(t *testing.T) {
	db := newSeedMySQLTestDB(t) // 已把 database.DB 指向隔离库

	// 把 config 指向隔离库，随后 Init() 连接的就是它
	// newSeedMySQLTestDB 里创建的库名可从连接里读出
	var dbName string
	assert.NoError(t, db.Raw("SELECT DATABASE()").Scan(&dbName).Error)

	cfg := config.AppConfig
	origName := cfg.Database.Dbname
	cfg.Database.Dbname = dbName
	t.Cleanup(func() { cfg.Database.Dbname = origName })

	InitWithoutMigrate()
	assert.NotNil(t, GetDB())

	Init() // 含 autoMigrate
	assert.NotNil(t, GetDB())

	// autoMigrate 幂等：再跑一遍
	require.NoError(t, migrateSchema(GetDB(), true))
}

func TestUserRealnameMigrationMySQL(t *testing.T) {
	db := newSeedMySQLTestDB(t)
	require.NoError(t, db.Exec("ALTER TABLE users MODIFY COLUMN realname VARCHAR(32) NULL COMMENT '真实姓名'").Error)
	legacyUser := models.User{Username: "legacy-test", Realname: "原姓名"}
	require.NoError(t, db.Create(&legacyUser).Error)
	longName := strings.Repeat("𠮷", models.UserRealnameMaxLength)
	longUser := models.User{Username: "long-test", Realname: longName}
	require.ErrorContains(t, db.Create(&longUser).Error, "Error 1406")

	require.NoError(t, db.AutoMigrate(&models.User{}))
	require.NoError(t, db.Create(&longUser).Error)
	require.NoError(t, db.AutoMigrate(&models.User{}))

	var length int
	require.NoError(t, db.Raw(`SELECT CHARACTER_MAXIMUM_LENGTH FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'realname'`).Scan(&length).Error)
	require.Equal(t, models.UserRealnameMaxLength, length)
	var names []string
	require.NoError(t, db.Model(&models.User{}).Order("username").Pluck("realname", &names).Error)
	require.Equal(t, []string{legacyUser.Realname, longName}, names)
}

// EnsureUserRoleUniqueIndex 包装函数
func TestEnsureUserRoleUniqueIndexMySQL(t *testing.T) {
	newSeedMySQLTestDB(t) // 将 DB 指向隔离库
	// 当前模型 user_id 即主键，唯一索引创建仍应幂等成功
	assert.NoError(t, EnsureUserRoleUniqueIndex())
	assert.NoError(t, EnsureUserRoleUniqueIndex())
}

// ===================== seed 错误分支（隔离 MySQL） =====================

// 软删除的唯一角色不能重复插入，必须返回失败。
func TestInitDataMySQL_MissingParentsAndRoles(t *testing.T) {
	db := newSeedMySQLTestDB(t)
	require.NoError(t, InitData())

	// 删除父权限与 teacher 角色，触发各 ensure* 的早退/跳过分支
	assert.NoError(t, db.Where("code IN ?", []string{"comp", "award", "declare", "review", "notice", "user"}).
		Delete(&models.Permission{}).Error)
	assert.NoError(t, db.Where("role_code = ?", "teacher").Delete(&models.Role{}).Error)

	require.Error(t, InitData())

	// 仍不应产生 teacher 角色
	var cnt int64
	db.Model(&models.Role{}).Where("role_code = ?", "teacher").Count(&cnt)
	assert.EqualValues(t, 0, cnt)
}

// grantRolePermissionsByCode 的失败分支：角色不存在 / 权限不存在
func TestGrantRolePermissionsByCode_Missing(t *testing.T) {
	seed := permissionSeed{roles: map[string]uint{"student": 1}, permissions: map[string]models.Permission{"comp:list": {ID: 2}}, newRoles: map[uint]bool{1: true}, granted: map[models.RolePermission]bool{}}
	seed.grantRolePermissionsByCode("not_exist_role", []string{"comp:list"})
	seed.grantRolePermissionsByCode("student", []string{"no:such:perm"})
	seed.grantRolePermissionsByCode("student", nil)
	require.Empty(t, seed.added)
}

var _ = fmt.Sprintf
var _ = sqlmock.QueryMatcherRegexp

func TestSchemaVersionMySQL(t *testing.T) {
	db := newSeedMySQLTestDB(t)
	// 两个实例同时升级已有业务表、尚无版本表的旧库。
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- migrateSchema(db, false) }()
	}
	first, second := <-results, <-results
	require.NoError(t, first)
	require.NoError(t, second)
	var versions []int
	require.NoError(t, db.Table("schema_migrations").Pluck("version", &versions).Error)
	require.Equal(t, []int{SchemaVersion}, versions)

	// 模拟手工删表。版本相同时跳过结构检查，强制迁移恢复表。
	audit := &models.UserRoleAudit{}
	require.NoError(t, db.Migrator().DropTable(audit))
	require.NoError(t, migrateSchema(db, false))
	require.False(t, db.Migrator().HasTable(audit))
	require.NoError(t, migrateSchema(db, true))
	require.True(t, db.Migrator().HasTable(audit))

	require.NoError(t, db.Exec("INSERT INTO schema_migrations (version) VALUES (?)", SchemaVersion+1).Error)
	for _, force := range []bool{false, true} {
		require.ErrorContains(t, migrateSchema(db, force), "拒绝降级")
	}
}

func TestSchemaFailureMySQL(t *testing.T) {
	db := newSeedMySQLTestDB(t)
	// 与业务表同名的视图会阻止建表。失败后版本不能推进，连接必须恢复外键检查。
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	require.NoError(t, db.Exec("CREATE VIEW awards AS SELECT 1 AS id").Error)
	require.Error(t, migrateSchema(db, false))
	var count, checks, free int
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM schema_migrations").Row().Scan(&count))
	require.Zero(t, count)
	require.NoError(t, db.Raw("SELECT @@FOREIGN_KEY_CHECKS, IS_FREE_LOCK(CONCAT('compemanage:schema:', MD5(DATABASE())))").Row().Scan(&checks, &free))
	require.Equal(t, 1, checks)
	require.Equal(t, 1, free)
}
