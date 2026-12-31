package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/conf"
	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

const (
	exportUsageLine = "usage: sitecreator export [--project key] [--out file] [--data-dir dir] [--db-driver sqlite] [--db-dsn path] [--config file]"
	importUsageLine = "usage: sitecreator import --from file [--site-dir dir] [--replace] [--no-preview] [--data-dir dir] [--db-driver sqlite] [--db-dsn path] [--config file]"
)

// runExport 把数据库中指定项目的当前站点与页面文档导出为可版本化的 JSON 快照。
func runExport(args []string) error {
	flags := flag.NewFlagSet("export", flag.ContinueOnError)
	project := flags.String("project", "", "站点项目标识；留空且数据库只有一个站点时自动选择")
	out := flags.String("out", "", "内容快照输出文件；默认 <data-dir>/backups/<project>-<UTC时间>.json")
	registerConfigFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s\n%s", strings.Join(flags.Args(), " "), exportUsageLine)
	}
	cfg, err := loadCLIConfig(flags)
	if err != nil {
		return err
	}
	_, dbPath, err := sqliteCLIDSN(cfg)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("数据库文件不可用 %s（请检查 --data-dir / --db-dsn，或先启动一次主程序）: %w", dbPath, err)
	}
	database, store, err := openCMSStore(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	projectKey := strings.TrimSpace(*project)
	if projectKey == "" {
		sites, err := store.ListSites(ctx)
		if err != nil {
			return fmt.Errorf("列出 CMS 站点: %w", err)
		}
		switch len(sites) {
		case 0:
			return errors.New("数据库中没有 CMS 站点，无法导出")
		case 1:
			projectKey = sites[0].ProjectKey
		default:
			return fmt.Errorf("数据库包含 %d 个站点，请用 --project 指定", len(sites))
		}
	}
	snapshot, err := store.ExportSnapshot(ctx, projectKey)
	if err != nil {
		if errors.Is(err, cmsstore.ErrNotFound) {
			return fmt.Errorf("站点项目 %q 不存在: %w", projectKey, err)
		}
		return err
	}
	if strings.TrimSpace(*out) == "" {
		*out = filepath.Join(cfg.DataDir, "backups", fmt.Sprintf("%s-%s.json", snapshot.ProjectKey, time.Now().UTC().Format("20060102-150405")))
	}
	if err := writeSnapshotFile(*out, snapshot); err != nil {
		return err
	}
	fmt.Printf("exported project %s: site v%d, %d pages\n", snapshot.ProjectKey, snapshot.SiteVersion, len(snapshot.Pages))
	fmt.Printf("snapshot: %s\n", *out)
	return nil
}

// runImport 把内容快照写入数据库，并在站点实例存在时同步内容文件与静态预览。
func runImport(args []string) error {
	flags := flag.NewFlagSet("import", flag.ContinueOnError)
	from := flags.String("from", "", "内容快照 JSON 文件")
	siteDir := flags.String("site-dir", "", "站点实例目录；默认 SITECREATOR_SITE_DIR 或 data/sites/<project>")
	replace := flags.Bool("replace", false, "目标项目已有内容时覆盖当前站点与页面")
	noPreview := flags.Bool("no-preview", false, "只导入数据库，不同步站点内容文件和 dist/ 静态预览")
	registerConfigFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s\n%s", strings.Join(flags.Args(), " "), importUsageLine)
	}
	if strings.TrimSpace(*from) == "" {
		return fmt.Errorf("缺少 --from\n%s", importUsageLine)
	}
	snapshot, err := readSnapshotFile(*from)
	if err != nil {
		return err
	}
	if err := cmsstore.ValidateSnapshot(snapshot); err != nil {
		return fmt.Errorf("内容快照校验失败: %w", err)
	}
	manager, err := loadCLIManager(flags)
	if err != nil {
		return err
	}
	resolvedSiteDir, err := resolveImportSiteDir(*siteDir, snapshot.ProjectKey, manager)
	if err != nil {
		return err
	}
	resolvedPreviewDir, err := resolveImportPreviewDir(manager)
	if err != nil {
		return err
	}
	previewEnabled := !*noPreview
	if previewEnabled {
		if _, err := os.Stat(filepath.Join(resolvedSiteDir, "runtime-manifest.json")); err != nil {
			return fmt.Errorf("站点目录 %s 缺少 runtime-manifest.json；请先准备模板与静态资源，或加 --no-preview 仅恢复数据库: %w", resolvedSiteDir, err)
		}
	}
	cfg := manager.Current()
	database, store, err := openCMSStore(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()
	ctx := context.Background()
	result, err := store.ImportSnapshot(ctx, snapshot, *replace, "snapshot-import")
	if err != nil {
		if errors.Is(err, cmsstore.ErrSnapshotConflict) {
			return fmt.Errorf("目标项目 %q 已有内容；如需覆盖请加 --replace: %w", snapshot.ProjectKey, err)
		}
		return err
	}
	fmt.Printf("imported project %s: site v%d, %d pages (removed %d, replaced=%t)\n",
		result.ProjectKey, result.SiteVersion, result.PageCount, result.RemovedPages, result.Replaced)
	if !previewEnabled {
		fmt.Println("site files: skipped (--no-preview)")
		return nil
	}
	siteRecord, err := store.GetSite(ctx, result.ProjectKey)
	if err != nil {
		return fmt.Errorf("读取导入后的站点内容: %w", err)
	}
	pages, err := store.AllPages(ctx, result.ProjectKey)
	if err != nil {
		return fmt.Errorf("读取导入后的页面内容: %w", err)
	}
	if err := rendering.ExportContent(resolvedSiteDir, siteRecord.Document, pages); err != nil {
		return fmt.Errorf("同步站点内容文件失败（数据库已导入）: %w", err)
	}
	if err := resetPreviewDir(resolvedPreviewDir); err != nil {
		return err
	}
	if err := rendering.RenderStatic(ctx, resolvedSiteDir, resolvedPreviewDir); err != nil {
		return fmt.Errorf("重建静态预览失败（数据库和内容文件已更新）: %w", err)
	}
	cleanupLegacyPreviewDir(resolvedSiteDir, resolvedPreviewDir)
	fmt.Printf("site files: %s\n", resolvedSiteDir)
	fmt.Printf("preview: %s\n", filepath.Join(resolvedPreviewDir, "index.html"))
	return nil
}

func registerConfigFlags(flags *flag.FlagSet) {
	flags.String("data-dir", "", "EasyAdmin 数据目录（同 EASYADMIN_DATA_DIR）")
	flags.String("db-driver", "", "数据库驱动（当前仅支持 sqlite）")
	flags.String("db-dsn", "", "数据库 DSN（同 EASYADMIN_DB_DSN）")
	flags.String("config", "", "EasyAdmin 配置文件路径（同 EASYADMIN_CONFIG）")
}

// loadCLIConfig 复用 EasyAdmin 的 .env / 环境变量 / 命令行优先级，只传入配置相关参数。
func loadCLIConfig(flags *flag.FlagSet) (*conf.Config, error) {
	manager, err := loadCLIManager(flags)
	if err != nil {
		return nil, err
	}
	return manager.Current(), nil
}

func loadCLIManager(flags *flag.FlagSet) (conf.Manager, error) {
	var args []string
	flags.Visit(func(item *flag.Flag) {
		switch item.Name {
		case "data-dir", "db-driver", "db-dsn", "config":
			args = append(args, "--"+item.Name, item.Value.String())
		}
	})
	manager, err := conf.Load(args)
	if err != nil {
		return nil, fmt.Errorf("加载 EasyAdmin 配置: %w", err)
	}
	return manager, nil
}

// resolveImportSiteDir 按 --site-dir > 环境变量 > .env/--config > 默认目录解析站点目录。
func resolveImportSiteDir(explicit, projectKey string, manager conf.Manager) (string, error) {
	if resolved := strings.TrimSpace(explicit); resolved != "" {
		return resolved, nil
	}
	defaultDir := filepath.Join("data", "sites", strings.TrimSpace(projectKey))
	var resolved string
	if err := manager.Register(&resolved, "SITECREATOR_SITE_DIR", defaultDir, "站点实例目录"); err != nil {
		return "", fmt.Errorf("加载 SITECREATOR_SITE_DIR: %w", err)
	}
	return strings.TrimSpace(resolved), nil
}

// resolveImportPreviewDir 按 SITECREATOR_PREVIEW_DIR > 默认 tmp/dist 解析静态预览输出目录。
func resolveImportPreviewDir(manager conf.Manager) (string, error) {
	defaultDir := filepath.Join("tmp", "dist")
	var resolved string
	if err := manager.Register(&resolved, "SITECREATOR_PREVIEW_DIR", defaultDir, "静态预览输出目录"); err != nil {
		return "", fmt.Errorf("加载 SITECREATOR_PREVIEW_DIR: %w", err)
	}
	if strings.TrimSpace(resolved) == "" {
		resolved = defaultDir
	}
	return filepath.Clean(strings.TrimSpace(resolved)), nil
}

func sqliteCLIDSN(cfg *conf.Config) (dsn, path string, err error) {
	if cfg.DBDriver != "sqlite" {
		return "", "", fmt.Errorf("内容快照命令目前只支持 sqlite，当前驱动为 %q", cfg.DBDriver)
	}
	raw := strings.TrimSpace(cfg.DBDSN)
	if raw == "" {
		return "", "", errors.New("EASYADMIN_DB_DSN 为空")
	}
	path = raw
	if index := strings.IndexByte(path, '?'); index >= 0 {
		path = path[:index]
	}
	if strings.TrimSpace(path) == "" {
		return "", "", fmt.Errorf("无效的 SQLite DSN: %q", raw)
	}
	if strings.Contains(raw, "?") {
		return raw + "&_pragma=foreign_keys(1)", path, nil
	}
	return raw + "?_pragma=foreign_keys(1)", path, nil
}

func openCMSStore(cfg *conf.Config) (*db.DB, *cmsstore.Store, error) {
	dsn, path, err := sqliteCLIDSN(cfg)
	if err != nil {
		return nil, nil, err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, nil, fmt.Errorf("创建数据库目录 %s: %w", dir, err)
		}
	}
	database, err := db.Open("sqlite", dsn, system.CoreSource())
	if err != nil {
		return nil, nil, fmt.Errorf("打开数据库: %w", err)
	}
	store, err := cmsstore.New(database)
	if err != nil {
		_ = database.Close()
		return nil, nil, err
	}
	return database, store, nil
}

func writeSnapshotFile(path string, snapshot cmsstore.ContentSnapshot) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建快照目录 %s: %w", dir, err)
		}
	}
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("创建快照临时文件: %w", err)
	}
	tempName := temp.Name()
	defer func() { _ = os.Remove(tempName) }()
	if err := cmsstore.EncodeSnapshot(temp, snapshot); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("写入快照: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("关闭快照临时文件: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("保存快照 %s: %w", path, err)
	}
	return nil
}

func readSnapshotFile(path string) (cmsstore.ContentSnapshot, error) {
	file, err := os.Open(path)
	if err != nil {
		return cmsstore.ContentSnapshot{}, fmt.Errorf("打开内容快照 %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	snapshot, err := cmsstore.DecodeSnapshot(file)
	if err != nil {
		return cmsstore.ContentSnapshot{}, fmt.Errorf("读取内容快照 %s: %w", path, err)
	}
	return snapshot, nil
}

func resetPreviewDir(previewDir string) error {
	trimmed := strings.TrimSpace(previewDir)
	if trimmed == "" || trimmed == "." {
		return fmt.Errorf("静态预览目录不能为空或当前目录: %q", previewDir)
	}
	distAbs, err := filepath.Abs(trimmed)
	if err != nil {
		return fmt.Errorf("解析静态预览目录: %w", err)
	}
	if distAbs == filepath.VolumeName(distAbs)+string(os.PathSeparator) {
		return fmt.Errorf("拒绝清理根目录作为静态预览目录: %s", distAbs)
	}
	if cwd, cwdErr := os.Getwd(); cwdErr == nil {
		if cwdAbs, absErr := filepath.Abs(cwd); absErr == nil && cwdAbs == distAbs {
			return fmt.Errorf("拒绝清理当前工作目录作为静态预览目录: %s", distAbs)
		}
	}
	if err := os.RemoveAll(distAbs); err != nil {
		return fmt.Errorf("清理旧静态预览失败: %w", err)
	}
	return nil
}

// cleanupLegacyPreviewDir 清理旧布局 data/sites/<project>/dist，避免迁移到 tmp/dist 后残留双份预览。
func cleanupLegacyPreviewDir(siteDir, previewDir string) {
	legacyAbs, err := filepath.Abs(filepath.Join(siteDir, "dist"))
	if err != nil {
		return
	}
	previewAbs, err := filepath.Abs(previewDir)
	if err != nil || previewAbs == legacyAbs || strings.HasPrefix(previewAbs, legacyAbs+string(os.PathSeparator)) {
		return
	}
	_ = os.RemoveAll(legacyAbs)
}
