// Package packsstore 是 P7 Solution Pack Registry、激活计划与升级审计的 SQLite 仓储。
package packsstore

import (
	"fmt"
	"io/fs"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/db/migrations"
)

const packRegistryScript = "0003_pack_registry.sql"

type embeddedSQLSource struct{}

func (embeddedSQLSource) SQL(name string) (string, error) {
	if name != packRegistryScript {
		return "", fmt.Errorf("unknown SQL script %q", name)
	}
	data, err := fs.ReadFile(migrations.SQLite, "sqlite/"+name)
	if err != nil {
		return "", fmt.Errorf("packsstore: read SQL script %q: %w", name, err)
	}
	return string(data), nil
}

var tableSpecs = []db.TableSpec{
	{Table: "sc_pack_version", CreateScript: packRegistryScript},
}

// Store 是 Pack 版本、激活计划、升级记录与升级事件的 SQLite 仓储。
type Store struct {
	db  *db.DB
	now func() time.Time
}

// New 注册 P7 结构脚本并幂等建表。
func New(database *db.DB) (*Store, error) {
	if database == nil {
		return nil, fmt.Errorf("packsstore: database is required")
	}
	if database.Driver() != "sqlite" {
		return nil, fmt.Errorf("packsstore: database driver %q is not supported yet; SQLite is the verified baseline", database.Driver())
	}
	if err := database.RegisterSQLSource(embeddedSQLSource{}); err != nil {
		return nil, fmt.Errorf("packsstore: register SQL source: %w", err)
	}
	if err := db.EnsureTables(database, tableSpecs); err != nil {
		return nil, fmt.Errorf("packsstore: ensure pack schema: %w", err)
	}
	return &Store{db: database, now: time.Now}, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
