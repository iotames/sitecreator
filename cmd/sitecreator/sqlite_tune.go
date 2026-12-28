package main

import (
	"context"
	"fmt"

	"github.com/iotames/easyadmin/infra/db"
)

// tuneSQLite 在组合根把 SQLite 调到并发安全模式。
//
// 默认回滚日志模式下读写会互相阻塞，导致素材上传与素材列表并发时出现 SQLITE_BUSY。
// WAL 让读写互不阻塞；连接池限制为单连接并在该连接上设置 busy_timeout，
// 使写事务在连接池层串行等待，而不是把锁冲突抛给业务重试。
func tuneSQLite(database *db.DB) error {
	if database == nil || database.Driver() != "sqlite" {
		return nil
	}
	sqlDB := database.EasyDB().GetSqlDB()
	if sqlDB == nil {
		return nil
	}
	ctx := context.Background()
	if _, err := sqlDB.ExecContext(ctx, `PRAGMA journal_mode=WAL`); err != nil {
		return fmt.Errorf("设置 SQLite WAL 模式: %w", err)
	}
	if _, err := sqlDB.ExecContext(ctx, `PRAGMA synchronous=NORMAL`); err != nil {
		return fmt.Errorf("设置 SQLite synchronous: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if _, err := sqlDB.ExecContext(ctx, `PRAGMA busy_timeout=5000`); err != nil {
		return fmt.Errorf("设置 SQLite busy_timeout: %w", err)
	}
	return nil
}
