package discoverystore

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/iotames/easyadmin/infra/db"
)

//go:embed sqlite/sitecreator/*.sql
var schemaFiles embed.FS

var tableSpecs = []db.TableSpec{
	{
		Table:        "sc_reference_source",
		CreateScript: "sqlite/sitecreator/reference_source.sql",
		IndexScript:  "sqlite/sitecreator/reference_source_idx.sql",
	},
	{
		Table:        "sc_source_capture",
		CreateScript: "sqlite/sitecreator/source_capture.sql",
		IndexScript:  "sqlite/sitecreator/source_capture_idx.sql",
	},
	{
		Table:        "sc_source_asset",
		CreateScript: "sqlite/sitecreator/source_asset.sql",
		IndexScript:  "sqlite/sitecreator/source_asset_idx.sql",
	},
	{
		Table:        "sc_crawl_edge",
		CreateScript: "sqlite/sitecreator/crawl_edge.sql",
		IndexScript:  "sqlite/sitecreator/crawl_edge_idx.sql",
	},
	{
		Table:        "sc_evidence_finding",
		CreateScript: "sqlite/sitecreator/evidence_finding.sql",
		IndexScript:  "sqlite/sitecreator/evidence_finding_idx.sql",
	},
}

type embeddedSQLSource struct{}

func (embeddedSQLSource) SQL(name string) (string, error) {
	content, err := fs.ReadFile(schemaFiles, name)
	if err != nil {
		return "", fmt.Errorf("discoverystore: read SQL script %q: %w", name, err)
	}
	return string(content), nil
}

// New 注册来源登记结构脚本并幂等创建 SQLite 表。
func New(database *db.DB) (*Store, error) {
	if database == nil {
		return nil, fmt.Errorf("discoverystore: database is required")
	}
	if database.Driver() != "sqlite" {
		return nil, fmt.Errorf("discoverystore: database driver %q is not supported yet; SQLite is the verified baseline", database.Driver())
	}
	if err := database.RegisterSQLSource(embeddedSQLSource{}); err != nil {
		return nil, fmt.Errorf("discoverystore: register SQL source: %w", err)
	}
	if err := db.EnsureTables(database, tableSpecs); err != nil {
		return nil, fmt.Errorf("discoverystore: ensure source schema: %w", err)
	}
	return &Store{db: database}, nil
}
