// Package factory exposes SiteCreator's factory capabilities through EasyAdmin.
package factory

import (
	"net/http"

	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/agent"
)

type Module struct {
	tools *agent.Registry
}

func New(tools *agent.Registry) *Module {
	if tools == nil {
		tools = agent.NewRegistry()
	}
	return &Module{tools: tools}
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		ID:          "sitecreator.factory",
		Version:     "0.1.0",
		Description: "SiteCreator website factory application module",
		Permissions: []module.PermissionMeta{
			{Code: "sitecreator.factory.read", Name: "View SiteCreator factory status"},
		},
	}
}

func (m *Module) Declare(module.ConfigRegistrar) error { return nil }

// Manifest owns page and permission metadata. Register only attaches runtime routes.
func (m *Module) Register(reg module.Registrar) error {
	if err := reg.Handle("GET /api/sitecreator/factory/status", http.HandlerFunc(m.status)); err != nil {
		return err
	}
	return reg.Handle("GET /api/sitecreator/agent/tools", http.HandlerFunc(m.listTools))
}

func (m *Module) status(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, map[string]any{
		"service":          "sitecreator",
		"module":           "factory",
		"status":           "ready",
		"registered_tools": len(m.tools.List()),
	})
}

func (m *Module) listTools(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, map[string]any{
		"items": m.tools.List(),
	})
}
