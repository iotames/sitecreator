package factory

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/experience"
)

func serveBlueprintRoute(t *testing.T, env *runtimeHTTPEnvironment, method, project, pathAndQuery, version, cookie, origin string, body any) *httptest.ResponseRecorder {
	t.Helper()
	target := "/api/sitecreator/projects/" + project + pathAndQuery
	patternPath := "/api/sitecreator/projects/{project}" + pathAndQuery
	if index := strings.Index(patternPath, "?"); index >= 0 {
		patternPath = patternPath[:index]
	}
	if version != "" {
		patternPath = strings.Replace(patternPath, "/blueprints/"+version, "/blueprints/{version}", 1)
	}
	pattern := method + " " + patternPath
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
	request.SetPathValue("project", project)
	if version != "" {
		request.SetPathValue("version", version)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func demoBlueprintJSON(t *testing.T) map[string]any {
	t.Helper()
	blueprint := experience.Fixtures()[0]
	blueprint.ProjectKey = "demo"
	raw, err := json.Marshal(blueprint)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestBlueprintHTTPAuthValidationAndApprovalFlow(t *testing.T) {
	env := newRuntimeHTTPEnvironment(t, &runtimeTestExecutor{spec: agent.ExecutorSpec{
		Key: "provider.blueprint", Version: "1", Description: "blueprint HTTP test executor",
		Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
		DefaultTimeoutMillis: 10000, MaxTimeoutMillis: 60000,
	}})
	origin := "http://example.test"
	query := "?experience=buyer-catalog"
	blueprint := demoBlueprintJSON(t)
	createBody := map[string]any{"blueprint": blueprint, "note": "首个候选"}

	if recorder := serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints"+query, "", "", "", nil); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", recorder.Code)
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints"+query, "", env.viewerCookie, "", nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d, want 403", recorder.Code)
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodGet, "other", "/blueprints"+query, "", env.adminCookie, "", nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project status = %d, want 404", recorder.Code)
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints", "", env.adminCookie, "", nil); recorder.Code != http.StatusBadRequest {
		t.Fatalf("missing experience status = %d, want 400", recorder.Code)
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodPost, "demo", "/blueprints"+query, "", env.adminCookie, "", createBody); recorder.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", recorder.Code)
	}

	wrongProject := demoBlueprintJSON(t)
	wrongProject["project_key"] = "other"
	if recorder := serveBlueprintRoute(t, env, http.MethodPost, "demo", "/blueprints"+query, "", env.adminCookie, origin, map[string]any{"blueprint": wrongProject}); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("scope mismatch status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	invalid := demoBlueprintJSON(t)
	invalid["kind"] = "not-a-kind"
	if recorder := serveBlueprintRoute(t, env, http.MethodPost, "demo", "/blueprints"+query, "", env.adminCookie, origin, map[string]any{"blueprint": invalid}); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid blueprint status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder := serveBlueprintRoute(t, env, http.MethodPost, "demo", "/blueprints"+query, "", env.adminCookie, origin, createBody)
	if recorder.Code != http.StatusOK {
		t.Fatalf("create candidate status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var created struct {
		Item experience.BlueprintVersion `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &created); !envelope.OK || created.Item.Version != 1 || created.Item.Digest == "" || created.Item.CreatedBy != "admin" {
		t.Fatalf("created candidate = %#v", created.Item)
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodPost, "demo", "/blueprints"+query, "", env.adminCookie, origin, createBody); recorder.Code != http.StatusConflict {
		t.Fatalf("duplicate candidate status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	if recorder := serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints"+query, "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("list status = %d", recorder.Code)
	}
	recorder = serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints/latest"+query, "", env.adminCookie, "", nil)
	var latest struct {
		Item experience.BlueprintVersion `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &latest); !envelope.OK || latest.Item.Version != 1 {
		t.Fatalf("latest = %#v", latest.Item)
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints/1"+query, "1", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("get version status = %d", recorder.Code)
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints/99"+query, "99", env.adminCookie, "", nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing version status = %d, want 404", recorder.Code)
	}

	recorder = serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints/1/summary"+query, "1", env.adminCookie, "", nil)
	var summary struct {
		Item experience.ReviewSummary `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &summary); !envelope.OK || summary.Item.Approved {
		t.Fatalf("summary before approval = %#v", summary.Item)
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodPost, "demo", "/blueprints/1/reviews"+query, "1", env.adminCookie, origin, map[string]any{
		"digest": created.Item.Digest, "decision": "approve", "reason": "批准", "policy_version": "1",
	}); recorder.Code != http.StatusOK {
		t.Fatalf("approve status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodPost, "demo", "/blueprints/1/reviews"+query, "1", env.adminCookie, origin, map[string]any{
		"digest": "wrong", "decision": "approve",
	}); recorder.Code != http.StatusConflict {
		t.Fatalf("digest mismatch status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveBlueprintRoute(t, env, http.MethodPost, "demo", "/blueprints/1/reviews"+query, "1", env.adminCookie, origin, map[string]any{
		"digest": created.Item.Digest, "decision": "bogus",
	}); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid decision status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints/1/summary"+query, "1", env.adminCookie, "", nil)
	if envelope := decodeEnvelope(t, recorder, &summary); !envelope.OK || !summary.Item.Approved || len(summary.Item.History) != 1 {
		t.Fatalf("summary after approval = %#v", summary.Item)
	}
	recorder = serveBlueprintRoute(t, env, http.MethodGet, "demo", "/blueprints/1/records"+query, "1", env.adminCookie, "", nil)
	var records struct {
		Items []experience.GovernanceRecord `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &records); !envelope.OK || len(records.Items) != 1 || records.Items[0].Decision != experience.DecisionApprove {
		t.Fatalf("records = %#v", records.Items)
	}

	audits, err := env.sys.ListAudit(context.Background(), 100, 0)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	found := false
	for _, item := range audits {
		if item.Action == "sitecreator.blueprint.candidate.create" && item.TargetType == "blueprint_version" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("blueprint candidate audit not persisted")
	}
}

func TestBlueprintActorMapsPlatformApprovePermission(t *testing.T) {
	module := &Module{}
	principal := &system.Principal{User: &system.User{Username: "alice"}, Perms: []string{PermissionRead, PermissionWrite}}
	base := httptest.NewRequest(http.MethodPost, "/", nil)
	request := base.WithContext(contextWithPrincipal(base, principal))
	actor := module.blueprintActor(request)
	if actor.ID != "alice" || actor.Kind != experience.ActorHuman || len(actor.Roles) != 0 {
		t.Fatalf("actor without approve permission = %#v", actor)
	}
	principal.Perms = append(principal.Perms, PermissionBlueprintApprove)
	base = httptest.NewRequest(http.MethodPost, "/", nil)
	request = base.WithContext(contextWithPrincipal(base, principal))
	actor = module.blueprintActor(request)
	if len(actor.Roles) != 1 || actor.Roles[0] != experience.RoleBlueprintApprover {
		t.Fatalf("actor with approve permission = %#v", actor)
	}
}
