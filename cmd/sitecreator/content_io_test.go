package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iotames/easyadmin/infra/conf"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

func TestSQLiteCLIDSN(t *testing.T) {
	dsn, path, err := sqliteCLIDSN(&conf.Config{DBDriver: "sqlite", DBDSN: "data/easyadmin.db"})
	if err != nil {
		t.Fatalf("sqliteCLIDSN(): %v", err)
	}
	if dsn != "data/easyadmin.db?_pragma=foreign_keys(1)" || path != "data/easyadmin.db" {
		t.Fatalf("dsn=%q path=%q", dsn, path)
	}
	dsn, path, err = sqliteCLIDSN(&conf.Config{DBDriver: "sqlite", DBDSN: "data/easyadmin.db?cache=shared"})
	if err != nil {
		t.Fatalf("sqliteCLIDSN() with query: %v", err)
	}
	if dsn != "data/easyadmin.db?cache=shared&_pragma=foreign_keys(1)" || path != "data/easyadmin.db" {
		t.Fatalf("dsn=%q path=%q", dsn, path)
	}
	if _, _, err := sqliteCLIDSN(&conf.Config{DBDriver: "postgres", DBDSN: "postgres://example"}); err == nil {
		t.Fatal("non-sqlite driver accepted")
	}
	if _, _, err := sqliteCLIDSN(&conf.Config{DBDriver: "sqlite", DBDSN: ""}); err == nil {
		t.Fatal("empty DSN accepted")
	}
}

func TestResolveImportSiteDirUsesConfigSources(t *testing.T) {
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()

	if err := os.WriteFile(".env", []byte("SITECREATOR_SITE_DIR = \"from-env-file\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	manager, err := conf.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := resolveImportSiteDir("", "demo", manager)
	if err != nil {
		t.Fatal(err)
	}
	if got != "from-env-file" {
		t.Fatalf("import 未读取 .env 中的站点目录，实际 %q", got)
	}

	t.Setenv("SITECREATOR_SITE_DIR", "from-process-env")
	manager, err = conf.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err = resolveImportSiteDir("", "demo", manager)
	if err != nil {
		t.Fatal(err)
	}
	if got != "from-process-env" {
		t.Fatalf("环境变量应覆盖 .env，实际 %q", got)
	}

	got, err = resolveImportSiteDir("explicit-dir", "demo", manager)
	if err != nil {
		t.Fatal(err)
	}
	if got != "explicit-dir" {
		t.Fatalf("--site-dir 应优先，实际 %q", got)
	}
}

func TestSnapshotFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backups", "example.json")
	snapshot := cmsstore.ContentSnapshot{
		Format:        cmsstore.SnapshotFormat,
		FormatVersion: cmsstore.SnapshotFormatVersion,
		ExportedAt:    time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC),
		ProjectKey:    "example",
		SiteVersion:   3,
		Site:          rendering.SiteContent{SchemaVersion: rendering.SchemaVersion, ProjectKey: "example", Name: "示例站点"},
		Pages:         []rendering.PageContent{},
	}
	if err := writeSnapshotFile(path, snapshot); err != nil {
		t.Fatalf("writeSnapshotFile(): %v", err)
	}
	loaded, err := readSnapshotFile(path)
	if err != nil {
		t.Fatalf("readSnapshotFile(): %v", err)
	}
	if loaded.Format != snapshot.Format || loaded.ProjectKey != "example" || loaded.SiteVersion != 3 || loaded.Site.Name != "示例站点" || loaded.Pages == nil {
		t.Fatalf("loaded snapshot = %#v", loaded)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "示例站点") {
		t.Fatal("snapshot JSON did not preserve Chinese text verbatim")
	}
}

func TestResetPreviewDir(t *testing.T) {
	root := t.TempDir()
	previewDir := filepath.Join(root, "tmp", "dist")
	distFile := filepath.Join(previewDir, "index.html")
	siblingFile := filepath.Join(root, "tmp", "dist-backup", "keep.txt")
	if err := os.MkdirAll(filepath.Dir(distFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(siblingFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(distFile, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(siblingFile, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := resetPreviewDir(previewDir); err != nil {
		t.Fatalf("resetPreviewDir(): %v", err)
	}
	if _, err := os.Stat(previewDir); !os.IsNotExist(err) {
		t.Fatalf("preview dir still exists, err=%v", err)
	}
	if _, err := os.Stat(siblingFile); err != nil {
		t.Fatalf("sibling directory was removed: %v", err)
	}
}
