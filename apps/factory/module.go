// Package factory exposes SiteCreator's platform-level experience project capabilities through EasyAdmin.
package factory

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/httpapi"
	easytasks "github.com/iotames/easyadmin/infra/tasks"
	"github.com/iotames/easyadmin/kernel/module"
	agenttasks "github.com/iotames/sitecreator/apps/factory/tasks"
	"github.com/iotames/sitecreator/internal/agentstore"
	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/experience"
)

type Module struct {
	tools     *agent.Registry
	executors *agent.ExecutorRegistry
	kinds     *experience.Catalog
	agentRepo agent.AgentRepository
	runTasks  *agenttasks.RunService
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
	m := New(tools, executors)
	m.agentRepo = repository
	return m, nil
}

// NewWithRuntime composes SiteCreator repositories and the durable run handler
// using resources owned by EasyAdmin. Handler registration occurs before Task Center freeze.
func NewWithRuntime(tools *agent.Registry, executors *agent.ExecutorRegistry, database *db.DB, taskCenter *easytasks.PersistedCenter) (*Module, error) {
	if taskCenter == nil {
		return nil, fmt.Errorf("factory: EasyAdmin Task Center is required")
	}
	repository, err := agentstore.New(database)
	if err != nil {
		return nil, err
	}
	recoveryCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := repository.RecoverInterruptedTaskLinks(recoveryCtx); err != nil {
		return nil, fmt.Errorf("factory: recover interrupted Agent TaskLinks: %w", err)
	}
	runTasks, err := agenttasks.NewRunService(repository, executors, taskCenter)
	if err != nil {
		return nil, err
	}
	m := New(tools, executors)
	m.agentRepo = repository
	m.runTasks = runTasks
	return m, nil
}

// AgentRepository exposes the persistence port to SiteCreator application services.
func (m *Module) AgentRepository() agent.AgentRepository {
	if m == nil {
		return nil
	}
	return m.agentRepo
}

// AgentRunTasks exposes the submission service; transports must authorize the project first.
func (m *Module) AgentRunTasks() *agenttasks.RunService {
	if m == nil {
		return nil
	}
	return m.runTasks
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		ID:          "sitecreator.factory",
		Version:     "0.3.0",
		Description: "Agent-driven digital experience engineering workspace",
		Permissions: []module.PermissionMeta{
			{Code: "sitecreator.factory.read", Name: "View SiteCreator project and capability metadata"},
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
	return reg.Handle("GET /api/sitecreator/experience/kinds", http.HandlerFunc(m.listExperienceKinds))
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
