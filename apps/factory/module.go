// Package factory exposes SiteCreator's platform-level experience project capabilities through EasyAdmin.
package factory

import (
	"net/http"

	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/experience"
)

type Module struct {
	tools *agent.Registry
	kinds *experience.Catalog
}

func New(tools *agent.Registry) *Module {
	if tools == nil {
		tools = agent.NewRegistry()
	}
	return &Module{
		tools: tools,
		kinds: experience.BuiltinCatalog(),
	}
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		ID:          "sitecreator.factory",
		Version:     "0.2.0",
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
	return reg.Handle("GET /api/sitecreator/experience/kinds", http.HandlerFunc(m.listExperienceKinds))
}

func (m *Module) status(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, map[string]any{
		"service":          "sitecreator",
		"product":          "digital-experience-engineering-platform",
		"module":           "factory",
		"status":           "ready",
		"registered_tools": len(m.tools.List()),
		"experience_kinds": len(m.kinds.List()),
	})
}

func (m *Module) listTools(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, map[string]any{
		"items": m.tools.List(),
	})
}

func (m *Module) listExperienceKinds(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, map[string]any{
		"items": m.kinds.List(),
	})
}
