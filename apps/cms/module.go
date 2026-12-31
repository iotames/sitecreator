// Package cms 提供站点内容管理 API、EasyAdmin 管理页面接入和公开站点运行时。
package cms

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/audit"
	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/infra/logx"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

const (
	PermissionRead    = "sitecreator.cms.read"
	PermissionWrite   = "sitecreator.cms.write"
	PermissionPublish = "sitecreator.cms.publish"
)

// Module 持有 CMS 仓储、授权依赖、渲染缓存和公开站点服务。
type Module struct {
	db         *db.DB
	logger     *logx.Logger
	store      *cmsstore.Store
	auth       *system.System
	audit      audit.Recorder
	components *rendering.ComponentRegistry

	siteDir    *string
	siteKey    *string
	siteListen *string
	previewDir *string

	releaseApproval *bool
	enabledLocales  *string

	renderMu              sync.RWMutex
	workspaceRuntimeCache *siteRuntime
	renderSignature       string
	releaseMu             sync.RWMutex
	releaseRuntimes       map[string]*siteRuntime
	previewMu             sync.Mutex
	entryMu               sync.Mutex
	siteServer            *publicSiteServer
}

// New 使用 EasyAdmin 托管数据库和日志构造 CMS 模块。
func New(database *db.DB, logger *logx.Logger) (*Module, error) {
	components, err := rendering.NewBuiltinComponentRegistry()
	if err != nil {
		return nil, fmt.Errorf("cms: 初始化内置组件注册表: %w", err)
	}
	return NewWithComponentRegistry(database, logger, components)
}

// NewWithComponentRegistry 使用组合根显式提供的组件注册表构造 CMS 模块。
func NewWithComponentRegistry(database *db.DB, logger *logx.Logger, components *rendering.ComponentRegistry) (*Module, error) {
	if components == nil {
		return nil, fmt.Errorf("cms: 组件注册表不能为空")
	}
	store, err := cmsstore.New(database)
	if err != nil {
		return nil, err
	}
	siteDir := filepath.ToSlash(filepath.Join("data", "sites", "jianyetextiles"))
	siteKey := "jianyetextiles"
	siteListen := "127.0.0.1:19528"
	previewDir := ""
	releaseApproval := false
	enabledLocales := rendering.LocaleEnglish
	m := &Module{
		db:              database,
		logger:          logger,
		store:           store,
		auth:            system.NewSystem(database, httpapi.NewCatalog(), nil),
		audit:           audit.NewSQLRecorder(database),
		components:      components,
		siteDir:         &siteDir,
		siteKey:         &siteKey,
		siteListen:      &siteListen,
		previewDir:      &previewDir,
		releaseApproval: &releaseApproval,
		enabledLocales:  &enabledLocales,
		releaseRuntimes: make(map[string]*siteRuntime),
	}
	store.SetLocalePolicy(m.allowedLocales)
	return m, nil
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		ID:          "sitecreator.cms",
		Version:     "0.1.0",
		Description: "SiteCreator 页面内容管理与动态站点运行时",
		Pages: []module.PageMeta{
			{ID: "sitecreator.cms", Title: "站点装修", Path: "/sitecreator/cms", Menu: "SiteCreator", Order: 10, Perm: PermissionRead},
			{ID: "sitecreator.data", Title: "数据管理", Path: "/sitecreator/data", Menu: "SiteCreator", Order: 11, Perm: PermissionRead},
		},
		Permissions: []module.PermissionMeta{
			{Code: PermissionRead, Name: "查看 SiteCreator 站点内容"},
			{Code: PermissionWrite, Name: "编辑 SiteCreator 站点内容"},
			{Code: PermissionPublish, Name: "审批与发布 SiteCreator 版本"},
		},
	}
}

// Store 返回 CMS 模块持有的唯一存储实例，供组合根在同一数据库上显式复用它。
func (m *Module) Store() *cmsstore.Store {
	if m == nil {
		return nil
	}
	return m.store
}

// Declare 登记站点工作目录、项目标识和公开监听地址；变更后需要重启进程。
func (m *Module) Declare(reg module.ConfigRegistrar) error {
	if err := reg.Register(m.siteDir, "SITECREATOR_SITE_DIR", *m.siteDir, "站点实例目录",
		module.ConfigMeta{Group: "sitecreator", Order: 10, HotReload: module.HotReloadRestart},
		"由 sitecreator generate 生成的站点目录，包含 templates、static 与 runtime-manifest.json"); err != nil {
		return err
	}
	if err := reg.Register(m.siteKey, "SITECREATOR_SITE_KEY", *m.siteKey, "站点项目标识",
		module.ConfigMeta{Group: "sitecreator", Order: 11, HotReload: module.HotReloadRestart}); err != nil {
		return err
	}
	if err := reg.Register(m.siteListen, "SITECREATOR_SITE_LISTEN", *m.siteListen, "公开站点监听地址",
		module.ConfigMeta{Group: "sitecreator", Order: 12, HotReload: module.HotReloadRestart},
		"仿站公开访问地址，默认只监听本机 127.0.0.1:19528"); err != nil {
		return err
	}
	if err := reg.Register(m.releaseApproval, "SITECREATOR_RELEASE_APPROVAL", "false", "启用发布审批流程",
		module.ConfigMeta{Group: "sitecreator", Order: 13, HotReload: module.HotReloadHot},
		"false（默认）：保存草稿即时生效于公开站点，发布审批流程停用；true：走不可变 Release + 人工审批/发布/回滚流程"); err != nil {
		return err
	}
	if err := reg.Register(m.enabledLocales, "SITECREATOR_ENABLED_LOCALES", *m.enabledLocales, "站点允许启用的语言",
		module.ConfigMeta{Group: "sitecreator", Order: 14, HotReload: module.HotReloadHot},
		"逗号分隔的语言代码；当前仅支持 en-US（默认，单语言英文）；后续开放多语言时可加入 zh-CN"); err != nil {
		return err
	}
	return reg.Register(m.previewDir, "SITECREATOR_PREVIEW_DIR", filepath.ToSlash(filepath.Join("tmp", "dist")), "静态预览输出目录",
		module.ConfigMeta{Group: "sitecreator", Order: 15, HotReload: module.HotReloadRestart},
		"由 CMS 保存、导入或启动时重建的 dist 静态预览目录，默认 tmp/dist（与 data 并列）；可填相对运行目录或绝对路径")
}

func (m *Module) Register(reg module.Registrar) error {
	routes := []struct {
		pattern string
		perm    string
		handler http.Handler
	}{
		{"GET /api/sitecreator/cms/sites", PermissionRead, http.HandlerFunc(m.handleListSites)},
		{"GET /api/sitecreator/cms/site", PermissionRead, http.HandlerFunc(m.handleGetSite)},
		{"PUT /api/sitecreator/cms/site", PermissionWrite, http.HandlerFunc(m.handleUpdateSite)},
		{"GET /api/sitecreator/cms/components", PermissionRead, http.HandlerFunc(m.handleListComponents)},
		{"GET /api/sitecreator/cms/pages", PermissionRead, http.HandlerFunc(m.handleListPages)},
		{"GET /api/sitecreator/cms/page", PermissionRead, http.HandlerFunc(m.handleGetPage)},
		{"PUT /api/sitecreator/cms/page", PermissionWrite, http.HandlerFunc(m.handleUpdatePage)},
		{"GET /api/sitecreator/cms/page/revisions", PermissionRead, http.HandlerFunc(m.handleListRevisions)},
		{"GET /api/sitecreator/cms/page/revision", PermissionRead, http.HandlerFunc(m.handleGetRevision)},
		{"POST /api/sitecreator/cms/page/restore", PermissionWrite, http.HandlerFunc(m.handleRestoreRevision)},
		{"GET /api/sitecreator/cms/preview", PermissionRead, http.HandlerFunc(m.handlePreviewPage)},
		{"GET /api/sitecreator/cms/preview/static/{path...}", PermissionRead, http.HandlerFunc(m.handlePreviewStatic)},
		{"GET /api/sitecreator/cms/asset-slots", PermissionRead, http.HandlerFunc(m.handleListAssetSlots)},
		{"PUT /api/sitecreator/cms/asset-slots", PermissionWrite, http.HandlerFunc(m.handleSetAssetSlot)},
		{"GET /api/sitecreator/cms/assets", PermissionRead, http.HandlerFunc(m.handleListAssets)},
		{"POST /api/sitecreator/cms/assets", PermissionWrite, http.HandlerFunc(m.handleUploadAsset)},
		{"DELETE /api/sitecreator/cms/assets/{id}", PermissionWrite, http.HandlerFunc(m.handleDeleteAsset)},
		{"GET /api/sitecreator/cms/content/collections", PermissionRead, http.HandlerFunc(m.handleListContentCollections)},
		{"GET /api/sitecreator/cms/content/entries", PermissionRead, http.HandlerFunc(m.handleListEntries)},
		{"POST /api/sitecreator/cms/content/entries", PermissionWrite, http.HandlerFunc(m.handleCreateEntry)},
		{"GET /api/sitecreator/cms/content/entry", PermissionRead, http.HandlerFunc(m.handleGetEntry)},
		{"PUT /api/sitecreator/cms/content/entry", PermissionWrite, http.HandlerFunc(m.handleUpdateEntry)},
		{"DELETE /api/sitecreator/cms/content/entry", PermissionWrite, http.HandlerFunc(m.handleDeleteEntry)},
		{"POST /api/sitecreator/cms/content/collection-blocks/bind", PermissionWrite, http.HandlerFunc(m.handleBindCollectionBlock)},
		{"DELETE /api/sitecreator/cms/content/collection-blocks", PermissionWrite, http.HandlerFunc(m.handleUnbindCollectionBlock)},
		{"GET /api/sitecreator/cms/template-groups", PermissionRead, http.HandlerFunc(m.handleListTemplateGroups)},
		{"PUT /api/sitecreator/cms/template-group", PermissionWrite, http.HandlerFunc(m.handleUpdateTemplateGroup)},
		{"GET /api/sitecreator/cms/releases", PermissionRead, http.HandlerFunc(m.handleListReleases)},
		{"POST /api/sitecreator/cms/releases", PermissionWrite, http.HandlerFunc(m.handleCreateRelease)},
		{"POST /api/sitecreator/cms/releases/{id}/approve", PermissionPublish, http.HandlerFunc(m.handleApproveRelease)},
		{"POST /api/sitecreator/cms/releases/{id}/reject", PermissionPublish, http.HandlerFunc(m.handleRejectRelease)},
		{"POST /api/sitecreator/cms/releases/{id}/publish", PermissionPublish, http.HandlerFunc(m.handlePublishRelease)},
		{"POST /api/sitecreator/cms/releases/{id}/rollback", PermissionPublish, http.HandlerFunc(m.handleRollbackRelease)},
	}
	for _, route := range routes {
		if err := reg.Handle(route.pattern, m.protected(route.perm, route.handler)); err != nil {
			return err
		}
	}
	// 旧可视化装修入口迁移到站点装修工作台（页面装修域）。
	return reg.Handle("GET /sitecreator/cms/visual", http.HandlerFunc(m.handleLegacyVisualRedirect))
}

// Start 在权限同步之后灌入种子内容、启动公开站点，并保持现有 CMS 内容为事实源。
func (m *Module) Start(ctx context.Context) error {
	if err := m.prepare(ctx); err != nil {
		return err
	}
	return m.startPublicSite(ctx)
}

// Stop 优雅关闭公开站点监听。
func (m *Module) Stop(ctx context.Context) error {
	return m.stopPublicSite(ctx)
}

func (m *Module) siteDirValue() string {
	if m == nil || m.siteDir == nil || strings.TrimSpace(*m.siteDir) == "" {
		return filepath.ToSlash(filepath.Join("data", "sites", "jianyetextiles"))
	}
	return filepath.Clean(strings.TrimSpace(*m.siteDir))
}

// SiteDir 返回当前站点实例目录（配置回填后的最终值），供其他应用模块只读引用。
func (m *Module) SiteDir() string { return m.siteDirValue() }

// previewDirValue 返回静态预览输出目录；未注册配置时退回站点目录下的 dist（兼容测试与旧调用）。
func (m *Module) previewDirValue() string {
	if m == nil || m.previewDir == nil || strings.TrimSpace(*m.previewDir) == "" {
		return filepath.Join(m.siteDirValue(), "dist")
	}
	return filepath.Clean(strings.TrimSpace(*m.previewDir))
}

// PreviewDir 返回静态预览输出目录。
func (m *Module) PreviewDir() string { return m.previewDirValue() }

// ProjectKey 返回当前站点项目标识。
func (m *Module) ProjectKey() string { return m.siteKeyValue() }

func (m *Module) siteKeyValue() string {
	if m != nil && m.siteKey != nil && strings.TrimSpace(*m.siteKey) != "" {
		return strings.TrimSpace(*m.siteKey)
	}
	return "jianyetextiles"
}

func (m *Module) siteListenValue() string {
	if m == nil || m.siteListen == nil || strings.TrimSpace(*m.siteListen) == "" {
		return "127.0.0.1:19528"
	}
	return strings.TrimSpace(*m.siteListen)
}
