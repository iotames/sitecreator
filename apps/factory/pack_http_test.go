package factory

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/solutionpacks/manifest"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
	"github.com/iotames/sitecreator/lib/solutionpacks/upgrade"
)

func servePackRoute(t *testing.T, env *runtimeHTTPEnvironment, method, project, patternSuffix, targetSuffix, cookie, origin string, body any, pathValues map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	pattern := method + " /api/sitecreator/projects/{project}" + patternSuffix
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
	target := "http://example.test/api/sitecreator/projects/" + project + targetSuffix
	request := runtimeRequest(method, target, cookie, origin, encoded)
	request.SetPathValue("project", project)
	for key, value := range pathValues {
		request.SetPathValue(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func testPackManifest(key, version, description string, tools ...string) manifest.Manifest {
	return manifest.Manifest{
		Key: key, Version: version, Kind: manifest.KindSolution, Owner: "iotames", License: "Apache-2.0",
		Description: description,
		Compatibility: manifest.Compatibility{
			ExperienceKinds: []string{"catalog"}, Channels: []string{"web"},
			SiteCreatorAPI: ">=1.0.0 <2.0.0", Runtime: ">=1.0.0 <2.0.0",
		},
		Provides: manifest.Content{Tools: tools},
	}
}

func testPackHost() manifest.HostRequirements {
	return manifest.HostRequirements{
		ExperienceKind: "catalog", Channel: "web", SiteCreatorAPI: "1.1.0", Runtime: "1.2.0",
	}
}

func TestSolutionPackRegistryUpgradeHTTPFlow(t *testing.T) {
	env := newRuntimeHTTPEnvironment(t, &runtimeTestExecutor{spec: agent.ExecutorSpec{
		Key: "provider.packs", Version: "1", Description: "pack HTTP test executor",
		Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
		DefaultTimeoutMillis: 10000, MaxTimeoutMillis: 60000,
	}})
	ctx := context.Background()
	adminPrincipal, err := env.sys.Authenticate(ctx, env.adminCookie)
	if err != nil {
		t.Fatal(err)
	}
	for _, perm := range []struct{ code, name string }{
		{PermissionRead, "Factory read"}, {PermissionPackUpgrade, "Pack upgrade"},
	} {
		if err := env.sys.RegisterPermission(ctx, perm.code, perm.name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := env.sys.CreateRole(ctx, adminPrincipal, "pack_upgrader", "Pack upgrader", "", []string{PermissionRead, PermissionPackUpgrade}, "127.0.0.1", "test", "pack-role"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.sys.CreateUser(ctx, adminPrincipal, "upgrader", "Pack Upgrader", "Password123!", []string{"pack_upgrader"}, "127.0.0.1", "test", "pack-user"); err != nil {
		t.Fatal(err)
	}
	upgraderCookie, _, _, err := env.sys.Login(ctx, "upgrader", "Password123!", "127.0.0.1", "test", "pack-login")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://example.test"

	// 认证、权限、项目隔离与 CSRF。
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/packs", "/packs", "", "", nil, nil); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated pack list status = %d, want 401", recorder.Code)
	}
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/packs", "/packs", env.viewerCookie, "", nil, nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer pack list status = %d, want 403", recorder.Code)
	}
	if recorder := servePackRoute(t, env, http.MethodGet, "other", "/packs", "/packs", env.adminCookie, "", nil, nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project pack list status = %d, want 404", recorder.Code)
	}
	if recorder := servePackRoute(t, env, http.MethodPost, "demo", "/packs", "/packs", env.adminCookie, "", map[string]any{"manifest": testPackManifest("demo-pack", "1.0.0", "demo")}, nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF pack register status = %d, want 403", recorder.Code)
	}

	// Manifest 校验、显式注册、幂等与冲突。
	if recorder := servePackRoute(t, env, http.MethodPost, "demo", "/packs", "/packs", env.adminCookie, origin, map[string]any{"manifest": testPackManifest("", "1.0.0", "invalid")}, nil); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid manifest status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	v1 := testPackManifest("demo-pack", "1.0.0", "demo v1", "demo.one")
	v2 := testPackManifest("demo-pack", "1.1.0", "demo v2", "demo.one", "demo.two")
	for _, item := range []manifest.Manifest{v1, v2, v1} {
		if recorder := servePackRoute(t, env, http.MethodPost, "demo", "/packs", "/packs", env.adminCookie, origin, map[string]any{"manifest": item}, nil); recorder.Code != http.StatusOK {
			t.Fatalf("register pack %s@%s status = %d body=%s", item.Key, item.Version, recorder.Code, recorder.Body.String())
		}
	}
	conflict := v1
	conflict.Description = "demo v1 different content"
	if recorder := servePackRoute(t, env, http.MethodPost, "demo", "/packs", "/packs", env.adminCookie, origin, map[string]any{"manifest": conflict}, nil); recorder.Code != http.StatusConflict {
		t.Fatalf("conflicting pack status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder := servePackRoute(t, env, http.MethodGet, "demo", "/packs", "/packs", env.adminCookie, "", nil, nil)
	var listBody struct {
		Items []manifest.Manifest `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &listBody); !envelope.OK || len(listBody.Items) < 4 {
		t.Fatalf("pack list = %+v", listBody.Items)
	}
	foundBuiltin := false
	demoVersions := 0
	for _, item := range listBody.Items {
		if item.Key == "b2b-catalog" && item.Version == "1.0.0" {
			foundBuiltin = true
		}
		if item.Key == "demo-pack" {
			demoVersions++
		}
	}
	if !foundBuiltin || demoVersions != 2 {
		t.Fatalf("builtin=%v demoVersions=%d", foundBuiltin, demoVersions)
	}
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/packs/{key}/versions", "/packs/demo-pack/versions", env.adminCookie, "", nil, map[string]string{"key": "demo-pack"}); recorder.Code != http.StatusOK {
		t.Fatalf("pack versions status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/packs/{key}/versions/{version}", "/packs/demo-pack/versions/9.9.9", env.adminCookie, "", nil, map[string]string{"key": "demo-pack", "version": "9.9.9"}); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing pack version status = %d, want 404", recorder.Code)
	}
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/packs/{key}/versions/{version}", "/packs/demo-pack/versions/1.0.0", env.adminCookie, "", nil, map[string]string{"key": "demo-pack", "version": "1.0.0"}); recorder.Code != http.StatusOK {
		t.Fatalf("pack version detail status = %d, want 200", recorder.Code)
	}

	// 依赖解析与激活计划持久化。
	activateBody := map[string]any{"root_key": "textile-fabric", "root_version": "1.0.0", "host": testPackHost()}
	recorder = servePackRoute(t, env, http.MethodPost, "demo", "/pack-activations", "/pack-activations", env.adminCookie, origin, activateBody, nil)
	var activationBody struct {
		Item registry.ActivationRecord `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &activationBody); !envelope.OK || activationBody.Item.Plan.Digest == "" || len(activationBody.Item.Plan.Packs) != 2 {
		t.Fatalf("activate response = %d %s", recorder.Code, recorder.Body.String())
	}
	if first := activationBody.Item.Plan.Packs[0]; first.Key != "b2b-catalog" {
		t.Fatalf("activation dependency order = %+v", activationBody.Item.Plan.Packs)
	}
	activationDigest := activationBody.Item.Plan.Digest
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/pack-activations/{digest}", "/pack-activations/"+activationDigest, env.adminCookie, "", nil, map[string]string{"digest": activationDigest}); recorder.Code != http.StatusOK {
		t.Fatalf("get activation status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/pack-activations", "/pack-activations", env.adminCookie, "", nil, nil); recorder.Code != http.StatusOK {
		t.Fatalf("list activations status = %d", recorder.Code)
	}
	if recorder := servePackRoute(t, env, http.MethodPost, "demo", "/pack-activations", "/pack-activations", env.adminCookie, origin, map[string]any{
		"root_key": "missing-pack", "host": testPackHost(),
	}, nil); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing pack activate status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	// 升级预览、摘要校验、人工审批隔离、应用与回滚。
	upgradeRequest := map[string]any{
		"pack_key": "demo-pack", "from_version": "1.0.0", "to_version": "1.1.0", "host": testPackHost(),
		"migrations": []map[string]any{{
			"id": "demo-1.0-to-1.1", "pack_key": "demo-pack", "from_version": "1.0.0", "to_version": "1.1.0",
			"kind": "reversible", "description": "upgrade demo pack", "steps": []string{"rewrite demo schema"},
			"affects": []string{"schema:demo"},
		}},
	}
	recorder = servePackRoute(t, env, http.MethodPost, "demo", "/pack-upgrades/preview", "/pack-upgrades/preview", upgraderCookie, origin, upgradeRequest, nil)
	var previewBody struct {
		Item upgrade.Plan `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &previewBody); !envelope.OK || previewBody.Item.Digest == "" || len(previewBody.Item.Preview.Added) != 1 || previewBody.Item.Preview.Added[0] != "tool:demo.two" {
		t.Fatalf("preview response = %d %s", recorder.Code, recorder.Body.String())
	}
	applyBody := map[string]any{}
	for key, value := range upgradeRequest {
		applyBody[key] = value
	}
	applyBody["plan_digest"] = "wrong-digest"
	if recorder := servePackRoute(t, env, http.MethodPost, "demo", "/pack-upgrades/apply", "/pack-upgrades/apply", env.adminCookie, origin, applyBody, nil); recorder.Code != http.StatusConflict {
		t.Fatalf("plan digest mismatch status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	applyBody["plan_digest"] = previewBody.Item.Digest
	if recorder := servePackRoute(t, env, http.MethodPost, "demo", "/pack-upgrades/apply", "/pack-upgrades/apply", upgraderCookie, origin, applyBody, nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("missing pack approve status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = servePackRoute(t, env, http.MethodPost, "demo", "/pack-upgrades/apply", "/pack-upgrades/apply", env.adminCookie, origin, applyBody, nil)
	var appliedBody struct {
		Item upgrade.Applied `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &appliedBody); !envelope.OK || appliedBody.Item.Status != "applied" || appliedBody.Item.Approval.Approver != "admin" {
		t.Fatalf("apply response = %d %s", recorder.Code, recorder.Body.String())
	}
	upgradeDigest := previewBody.Item.Digest
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/pack-upgrades", "/pack-upgrades?pack_key=demo-pack", upgraderCookie, "", nil, nil); recorder.Code != http.StatusOK {
		t.Fatalf("list upgrades status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/pack-upgrades/{digest}", "/pack-upgrades/"+upgradeDigest, upgraderCookie, "", nil, map[string]string{"digest": upgradeDigest}); recorder.Code != http.StatusOK {
		t.Fatalf("get upgrade status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := servePackRoute(t, env, http.MethodGet, "demo", "/pack-upgrades/{digest}", "/pack-upgrades/missing", upgraderCookie, "", nil, map[string]string{"digest": "missing"}); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing upgrade status = %d, want 404", recorder.Code)
	}
	events := func() []upgrade.Event {
		t.Helper()
		rec := servePackRoute(t, env, http.MethodGet, "demo", "/pack-upgrades/events", "/pack-upgrades/events?pack_key=demo-pack", upgraderCookie, "", nil, nil)
		var out struct {
			Items []upgrade.Event `json:"items"`
		}
		if envelope := decodeEnvelope(t, rec, &out); !envelope.OK {
			t.Fatalf("list events failed: %s", rec.Body.String())
		}
		return out.Items
	}
	if got := events(); len(got) != 1 || got[0].Type != "upgrade.applied" || got[0].FromVersion != "1.0.0" {
		t.Fatalf("upgrade events = %+v", got)
	}
	if recorder := servePackRoute(t, env, http.MethodPost, "demo", "/pack-upgrades/{digest}/rollback", "/pack-upgrades/"+upgradeDigest+"/rollback", upgraderCookie, origin, nil, map[string]string{"digest": upgradeDigest}); recorder.Code != http.StatusForbidden {
		t.Fatalf("missing rollback approve status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = servePackRoute(t, env, http.MethodPost, "demo", "/pack-upgrades/{digest}/rollback", "/pack-upgrades/"+upgradeDigest+"/rollback", env.adminCookie, origin, nil, map[string]string{"digest": upgradeDigest})
	var rolledBody struct {
		Item upgrade.Applied `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &rolledBody); !envelope.OK || rolledBody.Item.Status != "rolled_back" {
		t.Fatalf("rollback response = %d %s", recorder.Code, recorder.Body.String())
	}
	if recorder := servePackRoute(t, env, http.MethodPost, "demo", "/pack-upgrades/{digest}/rollback", "/pack-upgrades/"+upgradeDigest+"/rollback", env.adminCookie, origin, nil, map[string]string{"digest": upgradeDigest}); recorder.Code != http.StatusConflict {
		t.Fatalf("second rollback status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if got := events(); len(got) != 2 || got[1].Type != "upgrade.rolled_back" {
		t.Fatalf("rollback events = %+v", got)
	}

	audits, err := env.sys.ListAudit(ctx, 200, 0)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	found := map[string]bool{}
	for _, item := range audits {
		found[item.Action] = true
	}
	for _, action := range []string{
		"sitecreator.pack.register", "sitecreator.pack.activate",
		"sitecreator.pack.upgrade.apply", "sitecreator.pack.upgrade.rollback",
	} {
		if !found[action] {
			t.Fatalf("audit action %q not persisted", action)
		}
	}
}
