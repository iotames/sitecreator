// Package factory exposes SiteCreator's platform-level experience project capabilities through EasyAdmin.
package factory

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/audit"
	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/infra/storage"
	easytasks "github.com/iotames/easyadmin/infra/tasks"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/internal/agentpolicy"
	"github.com/iotames/sitecreator/internal/agentstore"
	agenttask "github.com/iotames/sitecreator/internal/agenttask"
	"github.com/iotames/sitecreator/internal/contentstore"
	"github.com/iotames/sitecreator/internal/discoverystore"
	"github.com/iotames/sitecreator/internal/experiencestore"
	"github.com/iotames/sitecreator/internal/packsstore"
	"github.com/iotames/sitecreator/internal/releasestore"
	"github.com/iotames/sitecreator/internal/tooldispatch"
	"github.com/iotames/sitecreator/internal/toolvalidation"
	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/content"
	"github.com/iotames/sitecreator/lib/delivery/deploy"
	"github.com/iotames/sitecreator/lib/delivery/release"
	"github.com/iotames/sitecreator/lib/discovery"
	"github.com/iotames/sitecreator/lib/experience"
	"github.com/iotames/sitecreator/lib/quality/runner"
	"github.com/iotames/sitecreator/lib/solutionpacks/b2b-catalog"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
	"github.com/iotames/sitecreator/lib/solutionpacks/upgrade"
)

const (
	PermissionRead  = "sitecreator.factory.read"
	PermissionWrite = "sitecreator.factory.write"
	// PermissionBlueprintApprove 授予人类批准 Blueprint 候选版本的权限。
	PermissionBlueprintApprove = "sitecreator.blueprint.approve"
	// PermissionQualityReview 授予人类审查质量报告并批准门禁的权限。
	PermissionQualityReview = "sitecreator.quality.review"
	// PermissionReleaseApprove 授予人类按环境批准 Release 的权限。
	PermissionReleaseApprove = "sitecreator.release.approve"
	// PermissionReleaseDeploy 授予人类部署与回滚 Release 的权限。
	PermissionReleaseDeploy = "sitecreator.release.deploy"
	// PermissionReleaseDeployProduction 是 Production 部署与回滚的额外授权。
	PermissionReleaseDeployProduction = "sitecreator.release.deploy.production"
	// PermissionPackActivate 授予解析并激活 Solution Pack 依赖计划的权限。
	PermissionPackActivate = "sitecreator.pack.activate"
	// PermissionPackUpgrade 授予预览、应用与回滚 Pack 升级的权限。
	PermissionPackUpgrade = "sitecreator.pack.upgrade"
	// PermissionPackApprove 授予人类按精确升级计划批准 Pack 升级的权限。
	PermissionPackApprove = "sitecreator.pack.approve"
)

type Module struct {
	tools               *agent.Registry
	executors           *agent.ExecutorRegistry
	kinds               *experience.Catalog
	agentRepo           agent.AgentRepository
	sourceRepo          discovery.SourceRepository
	contentRepo         *contentstore.Store
	contentRegistry     *content.Registry
	contentWorkflow     *content.WorkflowService
	contentLocale       *content.LocalizationService
	contentAssets       *content.AssetService
	blueprintRepo       *experiencestore.Store
	blueprintGovernance *experience.BlueprintGovernance
	blueprintCatalog    *experience.Catalog
	qualityService      *runner.Service
	releaseRegistry     *release.Registry
	releaseStore        *releasestore.Store
	releaseBundles      release.BundleStore
	deployService       *deploy.Service
	packRepo            *packsstore.Store
	packRegistry        *registry.Registry
	packUpgrade         *upgrade.Service
	evidenceRepo        discovery.EvidenceRepository
	evidenceService     *discovery.EvidenceService
	runTasks            *agenttask.RunService
	toolDispatcher      *tooldispatch.Dispatcher
	auth                *system.System
	audit               audit.Recorder
	projectKey          func() string
	configErr           error
}

// Option configures application-boundary services without changing the read-only
// platform metadata constructor.
type Option func(*Module)

// WithProjectKey binds authenticated Agent requests to the configured CMS project.
func WithProjectKey(projectKey func() string) Option {
	return func(m *Module) { m.projectKey = projectKey }
}

// WithEvidenceStorage 注入 EasyAdmin 内容寻址存储并装配不可变证据服务。
func WithEvidenceStorage(local *storage.Local) Option {
	return func(m *Module) {
		if m == nil || local == nil || m.configErr != nil {
			return
		}
		objects, err := discoverystore.NewLocalObjectStore(local)
		if err != nil {
			m.configErr = err
			return
		}
		service, err := discovery.NewEvidenceService(m.sourceRepo, m.evidenceRepo, objects)
		if err != nil {
			m.configErr = err
			return
		}
		m.evidenceService = service
	}
}

// WithContentBlobStore 注入素材 Blob 存储（通常复用 EasyAdmin storage.Local 适配器）。
func WithContentBlobStore(blobs content.BlobStore) Option {
	return func(m *Module) {
		if m == nil || m.configErr != nil || m.contentRepo == nil {
			return
		}
		m.contentAssets = content.NewAssetServiceWithStore(blobs, content.DefaultUploadPolicy(), m.contentRepo)
	}
}

// WithReleaseStorage 注入不可变 Release Bundle 存储（复用 EasyAdmin 内容寻址 storage.Local）。
func WithReleaseStorage(local *storage.Local) Option {
	return func(m *Module) {
		if m == nil || m.configErr != nil || m.releaseStore == nil {
			return
		}
		bundles, err := releasestore.NewLocalBundleStore(local)
		if err != nil {
			m.configErr = err
			return
		}
		m.releaseBundles = bundles
	}
}

// WithPackStorage 注入 Pack 升级快照存储（复用 EasyAdmin 内容寻址 storage.Local）。
func WithPackStorage(local *storage.Local) Option {
	return func(m *Module) {
		if m == nil || m.configErr != nil || m.packRepo == nil || m.packUpgrade == nil {
			return
		}
		migrator, err := packsstore.NewSnapshotMigrator(m.packRepo, local)
		if err != nil {
			m.configErr = err
			return
		}
		m.packUpgrade.Migrator = migrator
	}
}

// attachDelivery 装配质量报告、不可变 Release、审批、部署与回滚的 SQLite 仓储和领域服务。
func (m *Module) attachDelivery(database *db.DB) error {
	store, err := releasestore.New(database)
	if err != nil {
		return err
	}
	qualityService, err := runner.NewService(store, nil)
	if err != nil {
		return err
	}
	registry, err := release.NewRegistryWithStore(context.Background(), store)
	if err != nil {
		return err
	}
	adapter, err := releasestore.NewEnvironmentAdapter(store)
	if err != nil {
		return err
	}
	deployService, err := deploy.NewService(registry, adapter)
	if err != nil {
		return err
	}
	deployService.Repository = store
	m.releaseStore = store
	m.qualityService = qualityService
	m.releaseRegistry = registry
	m.deployService = deployService
	return nil
}

// attachSolutionPacks 装配 P7 Pack Registry/升级 SQLite 仓储、领域服务与内置显式 Pack。
func (m *Module) attachSolutionPacks(database *db.DB) error {
	ctx := context.Background()
	store, err := packsstore.New(database)
	if err != nil {
		return err
	}
	packRegistry, err := registry.NewWithRepository(ctx, store)
	if err != nil {
		return err
	}
	if _, err := b2bcatalog.RegisterIn(packRegistry); err != nil {
		return fmt.Errorf("factory: register built-in solution packs: %w", err)
	}
	packUpgrade, err := upgrade.NewServiceWithStore(ctx, packRegistry, nil, store)
	if err != nil {
		return err
	}
	m.packRepo = store
	m.packRegistry = packRegistry
	m.packUpgrade = packUpgrade
	return nil
}

// attachExperience 装配 Blueprint SQLite 仓储与只追加治理服务。
func (m *Module) attachExperience(database *db.DB) error {
	catalog := experience.BuiltinCatalog()
	store, err := experiencestore.New(database, catalog)
	if err != nil {
		return err
	}
	m.blueprintRepo = store
	m.blueprintGovernance = experience.NewBlueprintGovernanceWithStore(store, store)
	m.blueprintCatalog = catalog
	return nil
}

// attachContent 装配内容核心仓储、Editorial 工作流、本地化与素材服务。
func (m *Module) attachContent(database *db.DB) error {
	registry := content.NewRegistry()
	store, err := contentstore.New(database, registry)
	if err != nil {
		return err
	}
	m.contentRegistry = registry
	m.contentRepo = store
	m.contentWorkflow = content.NewWorkflowServiceWithStore(store, content.DefaultWorkflow(), store)
	m.contentLocale = content.NewLocalizationServiceWithStore(store, registry, store)
	m.contentAssets = content.NewAssetServiceWithStore(content.NewMemoryBlobStore(), content.DefaultUploadPolicy(), store)
	return nil
}

func New(tools *agent.Registry, executors *agent.ExecutorRegistry) *Module {
	if tools == nil {
		tools = agent.NewRegistry()
	}
	if executors == nil {
		executors = agent.NewExecutorRegistry()
	}
	return &Module{
		tools:     tools,
		executors: executors,
		kinds:     experience.BuiltinCatalog(),
	}
}

// NewWithDB constructs the application module using EasyAdmin's managed database.
// The Agent repository registers its own namespaced schema through that DB; it does
// not create or own another connection pool.
func NewWithDB(tools *agent.Registry, executors *agent.ExecutorRegistry, database *db.DB) (*Module, error) {
	repository, err := agentstore.New(database)
	if err != nil {
		return nil, err
	}
	sourceRepository, err := discoverystore.New(database)
	if err != nil {
		return nil, err
	}
	m := New(tools, executors)
	m.agentRepo = repository
	m.sourceRepo = sourceRepository
	m.evidenceRepo = sourceRepository
	if err := m.attachContent(database); err != nil {
		return nil, err
	}
	if err := m.attachExperience(database); err != nil {
		return nil, err
	}
	if err := m.attachDelivery(database); err != nil {
		return nil, err
	}
	if err := m.attachSolutionPacks(database); err != nil {
		return nil, err
	}
	return m, nil
}

// NewWithRuntime composes SiteCreator repositories and the durable run handler
// using resources owned by EasyAdmin. Handler registration occurs before Task Center freeze.
func NewWithRuntime(tools *agent.Registry, executors *agent.ExecutorRegistry, database *db.DB, taskCenter *easytasks.PersistedCenter, options ...Option) (*Module, error) {
	if taskCenter == nil {
		return nil, fmt.Errorf("factory: EasyAdmin Task Center is required")
	}
	repository, err := agentstore.New(database)
	if err != nil {
		return nil, err
	}
	sourceRepository, err := discoverystore.New(database)
	if err != nil {
		return nil, err
	}
	recoveryCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := repository.RecoverInterruptedTaskLinks(recoveryCtx); err != nil {
		return nil, fmt.Errorf("factory: recover interrupted Agent TaskLinks: %w", err)
	}
	dispatcher, err := newToolDispatcher(tools, repository, database)
	if err != nil {
		return nil, err
	}
	runTasks, err := agenttask.NewRunService(repository, executors, taskCenter, agenttask.WithToolDispatcher(dispatcher))
	if err != nil {
		return nil, err
	}
	m := New(tools, executors)
	m.agentRepo = repository
	m.sourceRepo = sourceRepository
	m.evidenceRepo = sourceRepository
	m.runTasks = runTasks
	m.toolDispatcher = dispatcher
	m.auth = system.NewSystem(database, httpapi.NewCatalog(), nil)
	m.audit = audit.NewSQLRecorder(database)
	if err := m.attachContent(database); err != nil {
		return nil, err
	}
	if err := m.attachExperience(database); err != nil {
		return nil, err
	}
	if err := m.attachDelivery(database); err != nil {
		return nil, err
	}
	if err := m.attachSolutionPacks(database); err != nil {
		return nil, err
	}
	for _, option := range options {
		if option != nil {
			option(m)
		}
	}
	if m.configErr != nil {
		return nil, m.configErr
	}
	return m, nil
}

// newToolDispatcher assembles the single central tool path with the concrete
// EasyAdmin-backed permission policy, durable one-time approvals and tool event stream.
// The registry is frozen by tooldispatch.New; an empty registry exposes no tool.
func newToolDispatcher(tools *agent.Registry, repository *agentstore.Store, database *db.DB) (*tooldispatch.Dispatcher, error) {
	if tools == nil {
		tools = agent.NewRegistry()
	}
	directory, err := agentpolicy.NewEasyAdminDirectory(database)
	if err != nil {
		return nil, fmt.Errorf("factory: agent permission directory: %w", err)
	}
	policy, err := agentpolicy.NewPolicy(directory)
	if err != nil {
		return nil, fmt.Errorf("factory: agent permission policy: %w", err)
	}
	approvals, err := agentpolicy.NewApprovalService(repository)
	if err != nil {
		return nil, fmt.Errorf("factory: agent approval service: %w", err)
	}
	events, err := agentstore.NewToolEventSink(repository)
	if err != nil {
		return nil, fmt.Errorf("factory: agent tool event sink: %w", err)
	}
	dispatcher, err := tooldispatch.New(agent.ToolDispatcherDependencies{
		Registry:    tools,
		Validator:   toolvalidation.New(),
		Policy:      policy,
		Approvals:   approvals,
		Executions:  repository,
		PolicyAudit: repository,
		Events:      events,
	})
	if err != nil {
		return nil, fmt.Errorf("factory: agent tool dispatcher: %w", err)
	}
	return dispatcher, nil
}

// AgentRepository exposes the persistence port to SiteCreator application services.
func (m *Module) AgentRepository() agent.AgentRepository {
	if m == nil {
		return nil
	}
	return m.agentRepo
}

// AgentRunTasks exposes the submission service; transports must authorize the project first.
func (m *Module) AgentRunTasks() *agenttask.RunService {
	if m == nil {
		return nil
	}
	return m.runTasks
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		ID:          "sitecreator.factory",
		Version:     "0.4.0",
		Description: "Agent-driven digital experience engineering workspace",
		Permissions: []module.PermissionMeta{
			{Code: PermissionRead, Name: "View SiteCreator project and capability metadata"},
			{Code: PermissionWrite, Name: "Manage SiteCreator Agent profiles, sessions and runs"},
			{Code: PermissionBlueprintApprove, Name: "Approve versioned Experience Blueprint candidates"},
			{Code: PermissionQualityReview, Name: "Review quality reports and approve quality gates"},
			{Code: PermissionReleaseApprove, Name: "Approve immutable releases per environment"},
			{Code: PermissionReleaseDeploy, Name: "Deploy and roll back approved releases"},
			{Code: PermissionReleaseDeployProduction, Name: "Additional authorization for production deployment and rollback"},
			{Code: PermissionPackActivate, Name: "Resolve and activate solution pack dependency plans"},
			{Code: PermissionPackUpgrade, Name: "Preview, apply and roll back solution pack upgrades"},
			{Code: PermissionPackApprove, Name: "Approve exact solution pack upgrade plans as a human"},
		},
	}
}

func (m *Module) Declare(module.ConfigRegistrar) error { return nil }

// Manifest owns page and permission metadata. Register only attaches runtime routes.
func (m *Module) Register(reg module.Registrar) error {
	if err := reg.Handle("GET /api/sitecreator/factory/status", http.HandlerFunc(m.status)); err != nil {
		return err
	}
	if err := reg.Handle("GET /api/sitecreator/agent/tools", http.HandlerFunc(m.listTools)); err != nil {
		return err
	}
	if err := reg.Handle("GET /api/sitecreator/agent/executors", http.HandlerFunc(m.listExecutors)); err != nil {
		return err
	}
	if err := reg.Handle("GET /api/sitecreator/experience/kinds", http.HandlerFunc(m.listExperienceKinds)); err != nil {
		return err
	}
	if err := reg.Handle("POST /api/sitecreator/agent/mcp", m.mcpProtected(http.HandlerFunc(m.handleMCP))); err != nil {
		return err
	}
	if err := m.registerDiscoveryRoutes(reg); err != nil {
		return err
	}
	if err := m.registerContentRoutes(reg); err != nil {
		return err
	}
	if err := m.registerExperienceRoutes(reg); err != nil {
		return err
	}
	if err := m.registerReleaseRoutes(reg); err != nil {
		return err
	}
	if err := m.registerPackRoutes(reg); err != nil {
		return err
	}
	return m.registerAgentRuntimeRoutes(reg)
}

func (m *Module) status(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, map[string]any{
		"service":              "sitecreator",
		"product":              "digital-experience-engineering-platform",
		"module":               "factory",
		"status":               "ready",
		"registered_tools":     len(m.tools.List()),
		"registered_executors": len(m.executors.List()),
		"experience_kinds":     len(m.kinds.List()),
	})
}

func (m *Module) listTools(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, map[string]any{
		"items": m.tools.List(),
	})
}

func (m *Module) listExecutors(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, map[string]any{
		"items": m.executors.List(),
	})
}

func (m *Module) listExperienceKinds(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, map[string]any{
		"items": m.kinds.List(),
	})
}
