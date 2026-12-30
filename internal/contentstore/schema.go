package contentstore

import (
	"fmt"
	"io/fs"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/db/migrations"
	"github.com/iotames/sitecreator/lib/content"
)

const contentCoreScript = "0001_content_core.sql"

type embeddedSQLSource struct{}

func (embeddedSQLSource) SQL(name string) (string, error) {
	if name != contentCoreScript {
		return "", fmt.Errorf("unknown SQL script %q", name)
	}
	data, err := fs.ReadFile(migrations.SQLite, "sqlite/"+name)
	if err != nil {
		return "", fmt.Errorf("contentstore: read SQL script %q: %w", name, err)
	}
	return string(data), nil
}

// tableSpecs 覆盖 0001 内容核心 DDL 的全部表；脚本整体幂等执行，重复登记不会重复建表。
var tableSpecs = []db.TableSpec{
	{Table: "sc_content_core", CreateScript: contentCoreScript},
}

// New 注册内容核心结构脚本并幂等建表，再从 sc_content_type 恢复已登记的 Content Type。
func New(database *db.DB, registry *content.Registry) (*Store, error) {
	if database == nil {
		return nil, fmt.Errorf("contentstore: database is required")
	}
	if database.Driver() != "sqlite" {
		return nil, fmt.Errorf("contentstore: database driver %q is not supported yet; SQLite is the verified baseline", database.Driver())
	}
	if registry == nil {
		return nil, fmt.Errorf("contentstore: content registry is required")
	}
	if err := database.RegisterSQLSource(embeddedSQLSource{}); err != nil {
		return nil, fmt.Errorf("contentstore: register SQL source: %w", err)
	}
	if err := db.EnsureTables(database, tableSpecs); err != nil {
		return nil, fmt.Errorf("contentstore: ensure content schema: %w", err)
	}
	store := &Store{db: database, registry: registry, now: time.Now}
	if err := store.loadContentTypes(); err != nil {
		return nil, err
	}
	return store, nil
}
