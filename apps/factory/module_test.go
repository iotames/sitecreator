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

func TestFactoryModuleRegistersPlatformRoutes(t *testing.T) {
	m := New(agent.NewRegistry())
	registrar := newTestRegistrar()
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"GET /api/sitecreator/factory/status",
		"GET /api/sitecreator/agent/tools",
		"GET /api/sitecreator/experience/kinds",
	} {
		if _, ok := registrar.routes[path]; !ok {
			t.Errorf("route %q was not registered", path)
		}
	}
	if m.Manifest().ID != "sitecreator.factory" {
		t.Fatalf("unexpected module manifest: %#v", m.Manifest())
	}
}

func TestFactoryStatusHandlerIdentifiesGeneralPlatform(t *testing.T) {
	m := New(agent.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/api/sitecreator/factory/status", nil)
	response := httptest.NewRecorder()
	m.status(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if !strings.Contains(response.Body.String(), `"digital-experience-engineering-platform"`) {
		t.Fatalf("response does not identify the general platform: %s", response.Body.String())
	}
}

func TestExperienceKindCatalogIncludesNonWebsiteExperiences(t *testing.T) {
	m := New(agent.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/api/sitecreator/experience/kinds", nil)
	response := httptest.NewRecorder()
	m.listExperienceKinds(response, req)
	body := response.Body.String()
	for _, kind := range []string{
		"product_catalog",
		"customer_portal",
		"knowledge_base",
		"workflow_experience",
		"commerce_storefront",
	} {
		if !strings.Contains(body, kind) {
			t.Errorf("experience kind %q missing from response: %s", kind, body)
		}
	}
}
