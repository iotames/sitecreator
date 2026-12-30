package experiencestore

import (
	"fmt"
	"io/fs"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/db/migrations"
	"github.com/iotames/sitecreator/lib/experience"
)

const blueprintScript = "0004_blueprint.sql"

type embeddedSQLSource struct{}

func (embeddedSQLSource) SQL(name string) (string, error) {
	if name != blueprintScript {
		return "", fmt.Errorf("unknown SQL script %q", name)
	}
	data, err := fs.ReadFile(migrations.SQLite, "sqlite/"+name)
	if err != nil {
		return "", fmt.Errorf("experiencestore: read SQL script %q: %w", name, err)
	}
	return string(data), nil
}

var tableSpecs = []db.TableSpec{
	{Table: "sc_blueprint", CreateScript: blueprintScript},
}

// Store 是 experience.BlueprintRepository 与 experience.GovernanceStore 的 SQLite 实现。
type Store struct {
	db      *db.DB
	catalog *experience.Catalog
	now     func() time.Time
}

// New 注册 Blueprint 结构脚本并幂等建表。
func New(database *db.DB, catalog *experience.Catalog) (*Store, error) {
	if database == nil {
		return nil, fmt.Errorf("experiencestore: database is required")
	}
	if database.Driver() != "sqlite" {
		return nil, fmt.Errorf("experiencestore: database driver %q is not supported yet; SQLite is the verified baseline", database.Driver())
	}
	if catalog == nil {
		catalog = experience.BuiltinCatalog()
	}
	if err := database.RegisterSQLSource(embeddedSQLSource{}); err != nil {
		return nil, fmt.Errorf("experiencestore: register SQL source: %w", err)
	}
	if err := db.EnsureTables(database, tableSpecs); err != nil {
		return nil, fmt.Errorf("experiencestore: ensure blueprint schema: %w", err)
	}
	return &Store{db: database, catalog: catalog, now: time.Now}, nil
}
