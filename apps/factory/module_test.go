package factory

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/agent"
)

type testRegistrar struct {
	routes map[string]http.Handler
	mux    *http.ServeMux
}

func newTestRegistrar() *testRegistrar {
	return &testRegistrar{routes: make(map[string]http.Handler), mux: http.NewServeMux()}
}

func (r *testRegistrar) Handle(pattern string, handler http.Handler) error {
	r.mux.Handle(pattern, handler)
	r.routes[pattern] = handler
	return nil
}

func (r *testRegistrar) RegisterPage(module.PageMeta) error { return nil }

func (r *testRegistrar) RegisterPermission(module.PermissionMeta) error { return nil }

type testExecutor struct {
	spec agent.ExecutorSpec
}

func (e testExecutor) Spec() agent.ExecutorSpec { return e.spec }

func (e testExecutor) Execute(context.Context, agent.ExecutionRequest) (agent.ExecutionResult, error) {
	return agent.ExecutionResult{Output: "ok"}, nil
}

func TestFactoryModuleRegistersPlatformRoutes(t *testing.T) {
	m := New(agent.NewRegistry(), agent.NewExecutorRegistry())
	registrar := newTestRegistrar()
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"GET /api/sitecreator/factory/status",
		"GET /api/sitecreator/agent/tools",
		"GET /api/sitecreator/agent/executors",
		"GET /api/sitecreator/experience/kinds",
		"GET /api/sitecreator/projects/{project}/sources",
		"POST /api/sitecreator/projects/{project}/sources",
		"GET /api/sitecreator/projects/{project}/sources/{sourceKey}",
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
	m := New(agent.NewRegistry(), agent.NewExecutorRegistry())
	req := httptest.NewRequest(http.MethodGet, "/api/sitecreator/factory/status", nil)
	response := httptest.NewRecorder()
	m.status(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if !strings.Contains(response.Body.String(), `"digital-experience-engineering-platform"`) {
		t.Fatalf("response does not identify the general platform: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"registered_executors":0`) {
		t.Fatalf("response is missing executor count: %s", response.Body.String())
	}
}

func TestExecutorDiscoveryEndpointReturnsDeclaredCapabilities(t *testing.T) {
	executors := agent.NewExecutorRegistry()
	spec := agent.ExecutorSpec{
		Key:                  "provider.sample",
		Version:              "1.0.0",
		Description:          "Sample provider adapter",
		Capabilities:         []string{"text", "tool_calls"},
		MaxConcurrentRuns:    2,
		DefaultTimeoutMillis: 30000,
		MaxTimeoutMillis:     120000,
	}
	if err := executors.Register(testExecutor{spec: spec}); err != nil {
		t.Fatal(err)
	}

	m := New(agent.NewRegistry(), executors)
	req := httptest.NewRequest(http.MethodGet, "/api/sitecreator/agent/executors", nil)
	response := httptest.NewRecorder()
	m.listExecutors(response, req)
	body := response.Body.String()
	for _, value := range []string{"provider.sample", "tool_calls", "max_concurrent_runs"} {
		if !strings.Contains(body, value) {
			t.Errorf("executor response missing %q: %s", value, body)
		}
	}
}

func TestExperienceKindCatalogIncludesNonWebsiteExperiences(t *testing.T) {
	m := New(agent.NewRegistry(), agent.NewExecutorRegistry())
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
