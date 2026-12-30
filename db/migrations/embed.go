// Package migrations 嵌入 db/migrations/sqlite 下的 SQLite DDL 脚本，供内部仓储按需幂等建表。
package migrations

import "embed"

// SQLite 是 db/migrations/sqlite 目录的只读嵌入视图。
//
//go:embed sqlite/*.sql
var SQLite embed.FS
