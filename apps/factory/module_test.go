package factory

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/agent"
)

type testRegistrar struct {
	routes map[string]http.Handler
}

func newTestRegistrar() *testRegistrar {
	return &testRegistrar{routes: make(map[string]http.Handler)}
}

func (r *testRegistrar) Handle(pattern string, handler http.Handler) error {
	r.routes[pattern] = handler
	return nil
}
func (r *testRegistrar) RegisterPage(module.PageMeta) error { return nil }
func (r *testRegistrar) RegisterPermission(module.PermissionMeta) error { return nil }

func TestFactoryModuleRegistersRoutesAndPermissionManifest(t *testing.T) {
	m := New(agent.NewRegistry())
	registrar := newTestRegistrar()
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}
	if _, ok := registrar.routes["GET /api/sitecreator/factory/status"]; !ok {
		t.Fatal("factory status route was not registered")
	}
	if _, ok := registrar.routes["GET /api/sitecreator/agent/tools"]; !ok {
		t.Fatal("agent tools route was not registered")
	}
	manifest := m.Manifest()
	if len(manifest.Permissions) != 1 || manifest.Permissions[0].Code != "sitecreator.factory.read" {
		t.Fatalf("unexpected permission manifest: %#v", manifest.Permissions)
	}
}

func TestFactoryStatusHandler(t *testing.T) {
	m := New(agent.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/api/sitecreator/factory/status", nil)
	response := httptest.NewRecorder()
	m.status(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if !strings.Contains(response.Body.String(), `"service":"sitecreator"`) {
		t.Fatalf("unexpected response body: %s", response.Body.String())
	}
}
