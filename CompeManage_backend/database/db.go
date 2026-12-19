package database

import (
	"CompeManage_backend/config"
	"CompeManage_backend/logger"
	"CompeManage_backend/models"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlog "gorm.io/gorm/logger"
)

var DB *gorm.DB // 全局DB实例

// Init 初始化数据库连接
func Init() {
	InitWithoutMigrate()
	if err := migrateSchema(DB, false); err != nil {
		logger.Fatal("数据库迁移失败", "error", err)
	}
	// P0-4：启动时幂等创建 user_roles.user_id 唯一索引（数据库层单角色兜底）。
	// 必须在 AutoMigrate 之后调用——user_roles 表由 User.Roles 的 many2many 在迁移时创建。
	// 失败不阻断启动（如库中已有脏数据），但需记录并提示用迁移工具清理。
	if err := EnsureUserRoleUniqueIndex(); err != nil {
		log.Printf("创建 user_roles 唯一索引失败（如存在多角色脏数据请先运行 user_role_migrate 清理）: %v", err)
	}
}

// InitWithoutMigrate 仅建立数据库连接，供 dry-run/verify 等迁移工具使用，
// 避免只读检查在启动时被 AutoMigrate 意外改变数据库结构。
func InitWithoutMigrate() {
	start := time.Now()
	c := config.AppConfig.Database
	// 拼接DSN
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local&allowNativePasswords=true",
		c.User, c.Password, c.Host, c.Port, c.Dbname,
	)

	// 连接数据库
	var err error
	logMode := gormlog.Warn
	if config.GetEnvironment() != "prod" && os.Getenv("SQL_DEBUG") == "1" {
		logMode = gormlog.Info
	}
	DB, err = gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: gormlog.Default.LogMode(logMode),
	})
	if err != nil {
		logger.Fatal("数据库连接失败", "error", err)
	}

	// 连接池调优 - 支持更高并发
	sqlDB, _ := DB.DB()
	sqlDB.SetMaxIdleConns(50)  // 增大空闲连接
	sqlDB.SetMaxOpenConns(300) // 增大最大打开连接
	logger.Info("MySQL 连接成功", "耗时", time.Since(start).String())
}

// Migrate 强制复查当前模型，仅供手动迁移命令使用。
func Migrate() error {
	InitWithoutMigrate()
	return migrateSchema(DB, true)
}

func autoMigrate(db *gorm.DB) (err error) {
	if err = db.Exec("SET FOREIGN_KEY_CHECKS=0").Error; err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, db.Exec("SET FOREIGN_KEY_CHECKS=1").Error)
	}()

	// 文件去重需要按“哈希 + 业务类型”唯一；移除旧的全局哈希唯一索引。
	for _, indexName := range []string{"idx_file_records_file_hash", "uni_file_records_file_hash"} {
		if db.Migrator().HasIndex(&models.FileRecord{}, indexName) {
			if err := db.Migrator().DropIndex(&models.FileRecord{}, indexName); err != nil {
				return fmt.Errorf("删除旧文件哈希索引失败：%w", err)
			}
		}
	}

	return db.AutoMigrate(schemaModels()...)
}

func schemaModels() []any {
	return []any{
		// 变更模型结构时同步递增 SchemaVersion。
		&models.User{},
		&models.Role{},
		&models.PermissionDefaultsMigration{},
		&models.CacheInvalidationEvent{},
		&models.Permission{},
		&models.College{},
		&models.Department{},
		&models.CompDirectory{},
		&models.CompetitionYear{},
		&models.CompDetail{},
		&models.Register{},
		&models.RegMember{},
		&models.Notice{},
		&models.Feedback{},
		&models.SubmissionWindow{},
		&models.CompDeclaration{},
		&models.Award{},
		&models.AwardMember{},
		&models.AwardAdvisor{},
		&models.AwardChange{},
		&models.AwardImportSetting{},
		&models.Summary{},
		&models.FileRecord{},
		&models.ReviewTask{},
		&models.ReviewRecord{},
		&models.UserRoleAudit{},
	}
}

func backfillData(db *gorm.DB) error {
	if err := BackfillCompetitionManagerIDs(db); err != nil {
		return fmt.Errorf("赛事负责人集合兼容迁移失败: %w", err)
	}
	if err := BackfillDeclarationManagerIDs(db); err != nil {
		return fmt.Errorf("申报负责人集合兼容迁移失败: %w", err)
	}
	if err := BackfillCompetitionProjectSources(db); err != nil {
		return fmt.Errorf("赛事项目来源兼容迁移失败: %w", err)
	}
	// 包括可恢复的软删除赛事；重复启动不会重复创建目录。
	if err := db.Exec(`INSERT IGNORE INTO competition_years (year)
		SELECT DISTINCT year FROM comp_directories WHERE year > 0`).Error; err != nil {
		return fmt.Errorf("年度目录兼容迁移失败: %w", err)
	}
	// 历史导入只有获奖确认，已有证明仍需单独审核。
	if err := db.Model(&models.Award{}).Where("source = 'import' AND proof_status = 'missing' AND (proof_url <> '' OR JSON_LENGTH(proof_urls) > 0)").UpdateColumn("proof_status", "pending").Error; err != nil {
		return fmt.Errorf("获奖证明状态迁移失败: %w", err)
	}
	if err := BackfillAwardMembers(db); err != nil {
		return fmt.Errorf("获奖数据兼容迁移失败: %w", err)
	}
	if err := BackfillAwardAdvisors(db); err != nil {
		return fmt.Errorf("指导教师关联迁移失败: %w", err)
	}
	if err := backfillAwardTrackFlags(db); err != nil {
		return fmt.Errorf("获奖赛道标记补齐失败: %w", err)
	}
	return nil
}

// GetDB 获取DB实例（方便其他模块调用）
func GetDB() *gorm.DB {
	return DB
}
