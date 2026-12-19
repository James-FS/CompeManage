package database

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 只追加新版本，已发布版本的建表摘要不能覆盖。
var schemaDigests = map[int]string{
	4: "c5c5b9a74c19795b99743d1ed3aab184cd5e6e67af19e0f3bfff44cb6e91f219",
	3: "431b98e193d218cc9cb9b5e32d56d9374fc2c3db705fae2185c006325f3a735a",
	2: "8eaa8422651765f07333b0eb3f86a077c573fc00d2d0981f32d5f7a8b349b389",
	1: "3f6b8fa174ae0b2464964ad590c0356469c3b5c6cd304dc9a110c51f936a2845",
}

type ddlRecorder struct {
	logger.Interface
	statements []string
}

func (r *ddlRecorder) Trace(_ context.Context, _ time.Time, sql func() (string, int64), _ error) {
	statement, _ := sql()
	// GORM 以 map 遍历外键约束，排序消除无意义的次序差异。
	if strings.HasPrefix(statement, "CREATE TABLE ") {
		parts := strings.Split(strings.TrimSuffix(statement, ")"), ",CONSTRAINT ")
		slices.Sort(parts[1:])
		statement = strings.Join(parts, ",CONSTRAINT ") + ")"
	}
	r.statements = append(r.statements, statement)
}

func TestSchemaVersionMatchesModels(t *testing.T) {
	prev := DB
	t.Cleanup(func() { DB = prev })
	setupUserRoleMigrationDBMock(t)
	recorder := &ddlRecorder{Interface: logger.Default}
	db := DB.Session(&gorm.Session{DryRun: true, Logger: recorder})
	m := db.Migrator()
	// 与 AutoMigrate 一致，包含关联表。
	models := m.(interface {
		ReorderModels([]interface{}, bool) []interface{}
	}).ReorderModels(schemaModels(), true)
	require.NoError(t, m.CreateTable(models...))
	require.NotEmpty(t, recorder.statements)
	slices.Sort(recorder.statements)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(recorder.statements, "\n"))))
	require.Equal(t, schemaDigests[SchemaVersion], digest, "模型结构变化时递增 SchemaVersion 并追加摘要，禁止覆盖旧版本")
}
