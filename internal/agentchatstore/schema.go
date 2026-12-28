// Package agentchatstore 持久化管理后台智能助手（Codex 对话）的会话、消息与运行记录。
package agentchatstore

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/iotames/easyadmin/infra/db"
)

//go:embed sqlite/sitecreator/*.sql
var schemaFiles embed.FS

var tableSpecs = []db.TableSpec{
	{Table: "sc_chat_session", CreateScript: "sqlite/sitecreator/chat_session.sql", IndexScript: "sqlite/sitecreator/chat_session_idx.sql"},
	{Table: "sc_chat_message", CreateScript: "sqlite/sitecreator/chat_message.sql", IndexScript: "sqlite/sitecreator/chat_message_idx.sql"},
	{Table: "sc_chat_run", CreateScript: "sqlite/sitecreator/chat_run.sql", IndexScript: "sqlite/sitecreator/chat_run_idx.sql"},
}

type embeddedSQLSource struct{}

func (embeddedSQLSource) SQL(name string) (string, error) {
	content, err := fs.ReadFile(schemaFiles, name)
	if err != nil {
		return "", fmt.Errorf("agentchatstore: read SQL script %q: %w", name, err)
	}
	return string(content), nil
}

// Store 使用 EasyAdmin 托管数据库持久化对话数据，不自建连接池。
type Store struct {
	db *db.DB
}

// New 登记 SQL 脚本并幂等创建 sc_chat_* 表（当前仅支持 SQLite 基线）。
func New(database *db.DB) (*Store, error) {
	if database == nil {
		return nil, fmt.Errorf("agentchatstore: database is required")
	}
	if database.Driver() != "sqlite" {
		return nil, fmt.Errorf("agentchatstore: database driver %q is not supported yet; SQLite is the verified baseline", database.Driver())
	}
	if err := database.RegisterSQLSource(embeddedSQLSource{}); err != nil {
		return nil, fmt.Errorf("agentchatstore: register SQL source: %w", err)
	}
	if err := db.EnsureTables(database, tableSpecs); err != nil {
		return nil, fmt.Errorf("agentchatstore: ensure chat schema: %w", err)
	}
	return &Store{db: database}, nil
}
