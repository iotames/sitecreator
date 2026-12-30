package factory

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/discovery"
)

func serveDiscoveryRoute(t *testing.T, env *runtimeHTTPEnvironment, method, project, sourceKey, cookie, origin string, body any) *httptest.ResponseRecorder {
	t.Helper()
	pattern := method + " /api/sitecreator/projects/{project}/sources"
	target := "/api/sitecreator/projects/" + project + "/sources"
	pathValues := map[string]string{"project": project}
	if sourceKey != "" {
		pattern = method + " /api/sitecreator/projects/{project}/sources/{sourceKey}"
		target += "/" + sourceKey
		pathValues["sourceKey"] = sourceKey
	}
	handler := env.registrar.routes[pattern]
	if handler == nil {
		t.Fatalf("route %q not registered", pattern)
	}
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := runtimeRequest(method, "http://example.test"+target, cookie, origin, encoded)
	for key, value := range pathValues {
		request.SetPathValue(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestSourceRegistryHTTPAuthCreateListGetAndValidation(t *testing.T) {
	env := newRuntimeHTTPEnvironment(t, &runtimeTestExecutor{spec: agent.ExecutorSpec{
		Key: "provider.test", Version: "1", Description: "source HTTP test executor",
		Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
		DefaultTimeoutMillis: 10000, MaxTimeoutMillis: 60000,
	}})
	for _, pattern := range []string{
		"GET /api/sitecreator/projects/{project}/sources",
		"POST /api/sitecreator/projects/{project}/sources",
		"GET /api/sitecreator/projects/{project}/sources/{sourceKey}",
	} {
		if env.registrar.routes[pattern] == nil {
			t.Errorf("route %q not registered", pattern)
		}
	}

	if recorder := serveDiscoveryRoute(t, env, http.MethodGet, "demo", "", "", "", nil); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated list status = %d, want 401", recorder.Code)
	}
	if recorder := serveDiscoveryRoute(t, env, http.MethodGet, "demo", "", env.viewerCookie, "", nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer list status = %d, want 403", recorder.Code)
	}
	if recorder := serveDiscoveryRoute(t, env, http.MethodGet, "other", "", env.adminCookie, "", nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project list status = %d, want 404", recorder.Code)
	}

	body := map[string]any{
		"source_key": "reference", "source_type": "website",
		"uri": "HTTPS://Example.COM:443/#hero", "capture_mode": "browser",
		"limits": map[string]any{"max_pages": 20}, "notes": "Jianye reference",
	}
	if recorder := serveDiscoveryRoute(t, env, http.MethodPost, "demo", "", env.adminCookie, "", body); recorder.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", recorder.Code)
	}
	recorder := serveDiscoveryRoute(t, env, http.MethodPost, "demo", "", env.adminCookie, "http://example.test", body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("create status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var created struct {
		Item discovery.ReferenceSource `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &created); !envelope.OK || created.Item.ID == "" {
		t.Fatalf("create envelope = %#v item=%#v", envelope, created.Item)
	}
	if created.Item.URI != "https://example.com/" || created.Item.CaptureMode != discovery.CaptureBrowser ||
		created.Item.Limits.MaxPages != 20 || len(created.Item.AllowedHosts) != 2 {
		t.Fatalf("created source = %#v", created.Item)
	}
	audits, err := env.sys.ListAudit(context.Background(), 50, 0)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	foundAudit := false
	for _, item := range audits {
		if item.Action == "sitecreator.source.create" && item.TargetType == "reference_source" &&
			item.TargetID == "reference" && item.Outcome == "success" {
			foundAudit = true
			break
		}
	}
	if !foundAudit {
		t.Fatalf("source create audit not persisted: %#v", audits)
	}

	recorder = serveDiscoveryRoute(t, env, http.MethodPost, "demo", "", env.adminCookie, "http://example.test", body)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("duplicate create status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	invalid := map[string]any{"source_key": "private", "source_type": "website", "uri": "http://127.0.0.1/"}
	recorder = serveDiscoveryRoute(t, env, http.MethodPost, "demo", "", env.adminCookie, "http://example.test", invalid)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("private source status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = serveDiscoveryRoute(t, env, http.MethodGet, "demo", "", env.adminCookie, "", nil)
	var listed struct {
		Items []discovery.ReferenceSource `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &listed); !envelope.OK || len(listed.Items) != 1 || listed.Items[0].SourceKey != "reference" {
		t.Fatalf("list response status=%d items=%#v", recorder.Code, listed.Items)
	}
	recorder = serveDiscoveryRoute(t, env, http.MethodGet, "demo", "reference", env.adminCookie, "", nil)
	var fetched struct {
		Item discovery.ReferenceSource `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &fetched); !envelope.OK || fetched.Item.SourceKey != "reference" {
		t.Fatalf("get response status=%d item=%#v", recorder.Code, fetched.Item)
	}
	recorder = serveDiscoveryRoute(t, env, http.MethodGet, "demo", "missing", env.adminCookie, "", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("missing source status = %d, want 404", recorder.Code)
	}
}
