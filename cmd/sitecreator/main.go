// Package main is the single process entry point and composition root for SiteCreator.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/iotames/easyadmin"
	"github.com/iotames/easyadmin/infra/conf"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/apps/agentchat"
	sitecms "github.com/iotames/sitecreator/apps/cms"
	"github.com/iotames/sitecreator/apps/factory"
	appwebui "github.com/iotames/sitecreator/apps/webui"
	"github.com/iotames/sitecreator/internal/agentexecutor"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/internal/contentstore"
	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/analysis"
	"github.com/iotames/sitecreator/lib/capture"
	"github.com/iotames/sitecreator/lib/rendering"
	_ "modernc.org/sqlite"
)

func run(ctx context.Context) (runErr error) {
	// 读取与 EasyAdmin 相同的配置来源（命令行 > 环境变量 > .env），用于确定智能助手的工作目录。
	dataDir := "data"
	if cfgManager, cfgErr := conf.Load(os.Args[1:]); cfgErr == nil {
		if resolved := strings.TrimSpace(cfgManager.Current().DataDir); resolved != "" {
			dataDir = resolved
		}
	}

	toolRegistry := agent.NewRegistry()
	toolRegistry.Freeze()
	executorRegistry := agent.NewExecutorRegistry()
	if err := executorRegistry.Register(agentexecutor.NewCodex(agentexecutor.CodexOptions{WorkDir: dataDir})); err != nil {
		return err
	}

	supervisor, err := agent.NewExecutorSupervisor(executorRegistry)
	if err != nil {
		return err
	}
	if err := supervisor.Start(ctx); err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		runErr = errors.Join(runErr, supervisor.Stop(shutdownCtx))
	}()

	var cmsModule *sitecms.Module
	var cmsStore *cmsstore.Store
	app := easyadmin.New().
		UseFactory(func(deps easyadmin.RuntimeDeps) (module.Module, error) {
			if err := tuneSQLite(deps.DB); err != nil {
				return nil, err
			}
			contentBlobs, err := contentstore.NewLocalBlobStore(deps.Storage)
			if err != nil {
				return nil, err
			}
			return factory.NewWithRuntime(toolRegistry, executorRegistry, deps.DB, deps.Tasks,
				factory.WithProjectKey(func() string {
					if cmsModule != nil {
						return cmsModule.ProjectKey()
					}
					return ""
				}),
				factory.WithEvidenceStorage(deps.Storage),
				factory.WithContentBlobStore(contentBlobs),
				factory.WithReleaseStorage(deps.Storage),
				factory.WithPackStorage(deps.Storage),
			)
		}).
		UseFactory(func(deps easyadmin.RuntimeDeps) (module.Module, error) {
			components, err := rendering.NewBuiltinComponentRegistry()
			if err != nil {
				return nil, err
			}
			m, err := sitecms.NewWithComponentRegistry(deps.DB, deps.Logger, components)
			if err == nil {
				cmsModule = m
				cmsStore = m.Store()
			}
			return m, err
		}).
		UseFactory(func(deps easyadmin.RuntimeDeps) (module.Module, error) {
			return agentchat.New(deps.DB, deps.Logger, agentchat.Options{
				DataDir: dataDir,
				CMS:     cmsStore,
				SiteDir: func() string {
					if cmsModule != nil {
						return cmsModule.SiteDir()
					}
					return ""
				},
				PreviewDir: func() string {
					if cmsModule != nil {
						return cmsModule.PreviewDir()
					}
					return ""
				},
				ProjectKey: func() string {
					if cmsModule != nil {
						return cmsModule.ProjectKey()
					}
					return ""
				},
			})
		}).
		WithWebAssets(appwebui.Assets()).
		WithReady(openDesktopBrowserOnReady)
	return app.Run(ctx)
}

func main() {
	enterRuntimeDir()
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "capture":
			if err := runCapture(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "sitecreator capture:", err)
				os.Exit(1)
			}
			return
		case "analyze":
			if err := runAnalyze(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "sitecreator analyze:", err)
				os.Exit(1)
			}
			return
		case "generate":
			if err := runGenerate(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "sitecreator generate:", err)
				os.Exit(1)
			}
			return
		case "export":
			if err := runExport(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "sitecreator export:", err)
				os.Exit(1)
			}
			return
		case "import":
			if err := runImport(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "sitecreator import:", err)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(context.Background()); err != nil {
		slog.Error("SiteCreator stopped with an error", "error", err)
		os.Exit(1)
	}
}

// runtimeDir 判定进程运行目录：
//   - 开发态（可执行文件或当前目录位于 SiteCreator 源码仓库内）：<repo>/bin；
//   - 产品运行态（其余情况）：一律取可执行文件所在目录，不看当前工作目录。
func runtimeDir(cwd, exePath string) string {
	if root, ok := repoRoot(filepath.Dir(exePath)); ok {
		return filepath.Join(root, "bin")
	}
	if root, ok := repoRoot(cwd); ok {
		return filepath.Join(root, "bin")
	}
	return filepath.Dir(exePath)
}

// repoRoot 从 dir 向上查找 SiteCreator 源码仓库根目录。
func repoRoot(dir string) (string, bool) {
	for {
		if isSiteCreatorRepoRoot(dir) {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func isSiteCreatorRepoRoot(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, "cmd", "sitecreator", "main.go")); err != nil {
		return false
	}
	return true
}

func enterRuntimeDir() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	dir := runtimeDir(cwd, exe)
	if dir == "" || sameDir(cwd, dir) {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "创建运行目录失败:", err)
		os.Exit(1)
	}
	if err := os.Chdir(dir); err != nil {
		fmt.Fprintln(os.Stderr, "切换运行目录失败:", err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "运行目录:", dir)
}
func sameDir(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}

const captureUsageLine = "usage: sitecreator capture <start-url> [--out dir] [--render] [--browser path] [--proxy url] [--max-pages N] [--max-depth N] [--max-assets N] [--allowed-hosts a,b] [--timeout 20s]"

// runCapture 采集参考站点的 HTML 页面与前端资源（CSS、JS、图片、字体），
// 输出 manifest.json 与原始文件供智能体分析结构并重建站点。
func runCapture(args []string) error {
	ordered, err := orderCaptureArgs(args)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("capture", flag.ContinueOnError)
	outDir := flags.String("out", filepath.Join("data", "captures"), "采集输出目录")
	maxPages := flags.Int("max-pages", 30, "最多采集的 HTML 页面数")
	maxDepth := flags.Int("max-depth", 2, "站内链接最大深度")
	maxAssets := flags.Int("max-assets", 500, "最多下载的前端资源数")
	allowedHosts := flags.String("allowed-hosts", "", "额外允许采集的页面域名，逗号分隔")
	timeout := flags.Duration("timeout", 20*time.Second, "单个请求超时时间")
	render := flags.Bool("render", false, "使用无头浏览器渲染页面并通过 CDP 获取资源")
	browser := flags.String("browser", "", "Chromium/Edge 可执行文件路径；为空时自动探测")
	proxy := flags.String("proxy", "", "出网代理地址，例如 http://127.0.0.1:7897")
	if err := flags.Parse(ordered); err != nil {
		return err
	}
	opts := capture.Options{
		StartURL: flags.Arg(0), OutputDir: *outDir, AllowedHosts: splitHosts(*allowedHosts),
		MaxPages: *maxPages, MaxDepth: *maxDepth, MaxAssets: *maxAssets, Timeout: *timeout,
		Render: *render, BrowserExecutable: *browser, Proxy: *proxy,
	}
	collector, err := capture.New(opts)
	if err != nil {
		return err
	}
	manifest, err := collector.Collect(context.Background())
	if err != nil {
		return err
	}
	fmt.Printf("captured %d pages, %d assets (%d asset errors), %d bytes\n",
		manifest.Stats.PageCount, manifest.Stats.AssetCount, manifest.Stats.AssetErrorCount, manifest.Stats.TotalBytes)
	fmt.Printf("manifest: %s\n", filepath.Join(opts.OutputDir, "manifest.json"))
	return nil
}

// orderCaptureArgs 允许起始 URL 写在选项之前；flag 包遇到首个普通参数后会停止解析选项。
func orderCaptureArgs(args []string) ([]string, error) {
	valueFlags := map[string]bool{
		"-out": true, "--out": true,
		"-max-pages": true, "--max-pages": true,
		"-max-depth": true, "--max-depth": true,
		"-max-assets": true, "--max-assets": true,
		"-allowed-hosts": true, "--allowed-hosts": true,
		"-timeout": true, "--timeout": true,
		"-browser": true, "--browser": true,
		"-proxy": true, "--proxy": true,
	}
	return reorderPositionalArgs(args, valueFlags, captureUsageLine)
}

const analyzeUsageLine = "usage: sitecreator analyze <capture-dir> [--out dir] [--project key] [--name name]"

// runAnalyze 将采集结果转换为结构化分析报告与重建 Blueprint。
func runAnalyze(args []string) error {
	ordered, err := orderAnalyzeArgs(args)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("analyze", flag.ContinueOnError)
	outDir := flags.String("out", "", "分析输出目录；默认与采集目录相同")
	projectKey := flags.String("project", "", "Blueprint 项目标识；默认取采集目录名")
	name := flags.String("name", "", "Blueprint 展示名称；默认取来源域名")
	if err := flags.Parse(ordered); err != nil {
		return err
	}
	captureDir := flags.Arg(0)
	if strings.TrimSpace(*projectKey) == "" {
		*projectKey = filepath.Base(filepath.Clean(captureDir))
	}
	result, err := analysis.Run(context.Background(), analysis.Options{
		CaptureDir: captureDir,
		OutputDir:  *outDir,
		ProjectKey: *projectKey,
		Name:       *name,
	})
	if err != nil {
		return err
	}
	sectionCount := 0
	for _, page := range result.Report.Pages {
		sectionCount += len(page.Sections)
	}
	fmt.Printf("analyzed %d pages, %d sections, %d components, %d content types\n",
		len(result.Report.Pages), sectionCount, len(result.Report.Components), len(result.Blueprint.ContentTypes))
	fmt.Printf("analysis: %s\n", result.AnalysisPath)
	fmt.Printf("blueprint: %s\n", result.BlueprintPath)
	return nil
}

func orderAnalyzeArgs(args []string) ([]string, error) {
	valueFlags := map[string]bool{
		"-out": true, "--out": true,
		"-project": true, "--project": true,
		"-name": true, "--name": true,
	}
	return reorderPositionalArgs(args, valueFlags, analyzeUsageLine)
}

const generateUsageLine = "usage: sitecreator generate <capture-dir> [--out dir] [--analysis dir] [--project key] [--name name] [--preview-dir dir] [--no-preview]"

// runGenerate 先确保分析产物存在，再生成独立站点实例和静态预览。
func runGenerate(args []string) error {
	ordered, err := orderGenerateArgs(args)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("generate", flag.ContinueOnError)
	outDir := flags.String("out", "", "站点实例输出目录；默认 data/sites/<采集目录名>")
	analysisDir := flags.String("analysis", "", "分析产物目录；默认与采集目录相同")
	projectKey := flags.String("project", "", "项目标识；默认取采集目录名")
	name := flags.String("name", "", "展示名称；默认取蓝图名称")
	previewDir := flags.String("preview-dir", "", "静态预览输出目录；默认 tmp/dist（与 data 并列）")
	noPreview := flags.Bool("no-preview", false, "只生成站点实例，不渲染 dist 静态预览")
	if err := flags.Parse(ordered); err != nil {
		return err
	}
	captureDir := flags.Arg(0)
	if *analysisDir == "" {
		*analysisDir = captureDir
	}
	if *outDir == "" {
		*outDir = filepath.Join("data", "sites", filepath.Base(filepath.Clean(captureDir)))
	}
	if strings.TrimSpace(*projectKey) == "" {
		*projectKey = filepath.Base(filepath.Clean(captureDir))
	}
	ctx := context.Background()
	if _, err := analysis.Run(ctx, analysis.Options{
		CaptureDir: captureDir, OutputDir: *analysisDir, ProjectKey: *projectKey, Name: *name,
	}); err != nil {
		return err
	}
	resolvedPreviewDir := strings.TrimSpace(*previewDir)
	if resolvedPreviewDir == "" {
		resolvedPreviewDir = filepath.Join("tmp", "dist")
	}
	resolvedPreviewDir = filepath.Clean(resolvedPreviewDir)
	manifest, err := rendering.Generate(ctx, rendering.Options{
		CaptureDir: captureDir, AnalysisDir: *analysisDir, OutputDir: *outDir,
		ProjectKey: *projectKey, Name: *name, PreviewDir: resolvedPreviewDir, RenderPreview: !*noPreview,
	})
	if err != nil {
		return err
	}
	if !*noPreview {
		cleanupLegacyPreviewDir(*outDir, resolvedPreviewDir)
	}
	fmt.Printf("generated %d routes, project %s\n", len(manifest.Routes), manifest.ProjectKey)
	fmt.Printf("site: %s\n", *outDir)
	if !*noPreview {
		fmt.Printf("preview: %s\n", filepath.Join(resolvedPreviewDir, "index.html"))
	}
	return nil
}

func orderGenerateArgs(args []string) ([]string, error) {
	valueFlags := map[string]bool{
		"-out": true, "--out": true,
		"-analysis": true, "--analysis": true,
		"-project": true, "--project": true,
		"-name": true, "--name": true,
		"-preview-dir": true, "--preview-dir": true,
	}
	return reorderPositionalArgs(args, valueFlags, generateUsageLine)
}

func reorderPositionalArgs(args []string, valueFlags map[string]bool, usage string) ([]string, error) {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if valueFlags[arg] {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s requires a value\n%s", arg, usage)
			}
			flags = append(flags, arg, args[i+1])
			i++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			flags = append(flags, arg)
			continue
		}
		positional = append(positional, arg)
	}
	if len(positional) != 1 {
		return nil, fmt.Errorf("%s", usage)
	}
	return append(flags, positional[0]), nil
}

func splitHosts(value string) []string {
	var hosts []string
	for _, host := range strings.Split(value, ",") {
		if host = strings.TrimSpace(host); host != "" {
			hosts = append(hosts, host)
		}
	}
	return hosts
}
