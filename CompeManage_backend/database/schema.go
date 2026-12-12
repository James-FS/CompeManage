package database

import (
	"errors"
	"fmt"
	"time"

	"CompeManage_backend/logger"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// SchemaVersion 在模型表、列、索引或约束发生变化时递增。
const SchemaVersion = 1

func migrateSchema(db *gorm.DB, force bool) error {
	// MySQL 命名锁和外键检查均属于会话，DDL 会隐式提交事务。
	start := time.Now()
	return withSchemaLock(db, func(conn *gorm.DB) error { return applySchema(conn, force, start) })
}

func withSchemaLock(db *gorm.DB, run func(*gorm.DB) error) error {
	return db.Connection(func(conn *gorm.DB) (err error) {
		db := conn.Session(&gorm.Session{})
		const lockName = "CONCAT('compemanage:schema:', MD5(DATABASE()))"
		var acquired int
		if err := db.Raw("SELECT GET_LOCK(" + lockName + ", 60)").Row().Scan(&acquired); err != nil {
			return fmt.Errorf("获取迁移锁: %w", err)
		}
		if acquired != 1 {
			return errors.New("等待数据库迁移锁超时")
		}
		defer func() {
			var released int
			if e := db.Raw("SELECT RELEASE_LOCK(" + lockName + ")").Row().Scan(&released); e != nil {
				err = errors.Join(err, fmt.Errorf("释放迁移锁: %w", e))
			} else if released != 1 {
				err = errors.Join(err, errors.New("当前连接未持有迁移锁"))
			}
		}()

		return run(db)
	})
}

func applySchema(db *gorm.DB, force bool, start time.Time) error {
	var current uint64
	err := db.Raw("SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Row().Scan(&current)
	if err != nil {
		var mysqlErr *mysqlDriver.MySQLError
		if !errors.As(err, &mysqlErr) || mysqlErr.Number != 1146 {
			return err
		}
		// 已持有按库命名锁，只有首次接入版本管理才建表。
		if err := db.Exec(`CREATE TABLE schema_migrations (
			version BIGINT UNSIGNED PRIMARY KEY,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`).Error; err != nil {
			return err
		}
	}
	if current > SchemaVersion {
		return fmt.Errorf("数据库版本 v%d 高于代码版本 v%d，拒绝降级", current, SchemaVersion)
	}
	upgrade := force || current < SchemaVersion
	if upgrade {
		// 强制复查失败时，下次启动必须重新迁移。
		if current == SchemaVersion {
			if err := db.Exec("DELETE FROM schema_migrations WHERE version = ?", current).Error; err != nil {
				return err
			}
		}
		if err := autoMigrate(db); err != nil {
			return fmt.Errorf("自动迁移 v%d: %w", SchemaVersion, err)
		}
		if err := dropLegacyAwardIndex(db); err != nil {
			return err
		}
		logger.Info("数据库结构迁移完成", "版本", SchemaVersion, "耗时", time.Since(start).String())
	} else {
		logger.Info("数据库结构版本一致，跳过 AutoMigrate", "版本", current, "耗时", time.Since(start).String())
	}
	start = time.Now()
	if err := backfillData(db); err != nil {
		return err
	}
	logger.Info("历史数据迁移完成", "耗时", time.Since(start).String())
	if upgrade {
		return db.Exec("INSERT INTO schema_migrations (version) VALUES (?)", SchemaVersion).Error
	}
	return nil
}
