// Package releasestore 是 P6 质量报告、不可变 Release 与部署/回滚事实的 SQLite 仓储。
package releasestore

import (
	"fmt"
	"io/fs"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/db/migrations"
)

const (
	qualityReleaseScript  = "0002_quality_release.sql"
	deliveryRuntimeScript = "0005_delivery_runtime.sql"
)

type embeddedSQLSource struct{}

func (embeddedSQLSource) SQL(name string) (string, error) {
	switch name {
	case qualityReleaseScript, deliveryRuntimeScript:
	default:
		return "", fmt.Errorf("unknown SQL script %q", name)
	}
	data, err := fs.ReadFile(migrations.SQLite, "sqlite/"+name)
	if err != nil {
		return "", fmt.Errorf("releasestore: read SQL script %q: %w", name, err)
	}
	return string(data), nil
}

var tableSpecs = []db.TableSpec{
	{Table: "sc_quality_release", CreateScript: qualityReleaseScript},
	{Table: "sc_delivery_runtime", CreateScript: deliveryRuntimeScript},
}

// Store 是质量报告、Release Manifest/审批/事件、部署事实与环境激活态的 SQLite 仓储。
type Store struct {
	db  *db.DB
	now func() time.Time
}

// New 注册 P6 结构脚本并幂等建表。
func New(database *db.DB) (*Store, error) {
	if database == nil {
		return nil, fmt.Errorf("releasestore: database is required")
	}
	if database.Driver() != "sqlite" {
		return nil, fmt.Errorf("releasestore: database driver %q is not supported yet; SQLite is the verified baseline", database.Driver())
	}
	if err := database.RegisterSQLSource(embeddedSQLSource{}); err != nil {
		return nil, fmt.Errorf("releasestore: register SQL source: %w", err)
	}
	if err := db.EnsureTables(database, tableSpecs); err != nil {
		return nil, fmt.Errorf("releasestore: ensure delivery schema: %w", err)
	}
	return &Store{db: database, now: time.Now}, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
