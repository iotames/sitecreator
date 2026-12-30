package cmsstore

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/iotames/easyadmin/infra/db"
)

//go:embed sqlite/sitecreator/*.sql
var schemaFiles embed.FS

var tableSpecs = []db.TableSpec{
	{Table: "sc_cms_site", CreateScript: "sqlite/sitecreator/cms_site.sql"},
	{Table: "sc_cms_page", CreateScript: "sqlite/sitecreator/cms_page.sql", IndexScript: "sqlite/sitecreator/cms_page_idx.sql"},
	{Table: "sc_cms_site_revision", CreateScript: "sqlite/sitecreator/cms_site_revision.sql"},
	{Table: "sc_cms_page_revision", CreateScript: "sqlite/sitecreator/cms_page_revision.sql", IndexScript: "sqlite/sitecreator/cms_page_revision_idx.sql"},
	{Table: "sc_cms_asset", CreateScript: "sqlite/sitecreator/cms_asset.sql", IndexScript: "sqlite/sitecreator/cms_asset_idx.sql"},
	{Table: "sc_cms_created_page", CreateScript: "sqlite/sitecreator/cms_created_page.sql"},
	{Table: "sc_cms_release", CreateScript: "sqlite/sitecreator/cms_release.sql", IndexScript: "sqlite/sitecreator/cms_release_idx.sql"},
}

type embeddedSQLSource struct{}

func (embeddedSQLSource) SQL(name string) (string, error) {
	content, err := fs.ReadFile(schemaFiles, name)
	if err != nil {
		return "", fmt.Errorf("cmsstore: read SQL script %q: %w", name, err)
	}
	return string(content), nil
}

// New 注册 CMS 结构脚本并幂等创建站点、页面和修订表。
func New(database *db.DB) (*Store, error) {
	if database == nil {
		return nil, fmt.Errorf("cmsstore: database is required")
	}
	if database.Driver() != "sqlite" {
		return nil, fmt.Errorf("cmsstore: database driver %q is not supported yet; SQLite is the verified baseline", database.Driver())
	}
	if err := database.RegisterSQLSource(embeddedSQLSource{}); err != nil {
		return nil, fmt.Errorf("cmsstore: register SQL source: %w", err)
	}
	if err := db.EnsureTables(database, tableSpecs); err != nil {
		return nil, fmt.Errorf("cmsstore: ensure CMS schema: %w", err)
	}
	return &Store{db: database}, nil
}
