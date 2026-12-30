package factory

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/delivery/deploy"
	"github.com/iotames/sitecreator/lib/delivery/release"
	"github.com/iotames/sitecreator/lib/quality/browser"
	"github.com/iotames/sitecreator/lib/quality/profile"
	"github.com/iotames/sitecreator/lib/quality/runner"
)

func serveDeliveryRoute(t *testing.T, env *runtimeHTTPEnvironment, method, project, patternSuffix, targetSuffix, cookie, origin string, body any, pathValues map[string]string) *httptest.ResponseRecorder {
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

func passingQualityInput() runner.Input {
	return runner.Input{
		ProjectKey: "demo", SourceCommit: "abc1234", BlueprintDigest: "bp", RuntimeVersion: "1.0.0", ContentDigest: "c1",
		Routes: []runner.RouteObservation{{
			Path: "/", Status: 200, Title: "Demo", MetaDescription: "desc", Canonical: "https://example.com/", H1Count: 1,
			InternalLinks: []runner.LinkObservation{{From: "/", To: "/about", Status: 200}},
		}},
		Components:    []runner.ComponentObservation{{Key: "hero", Version: "1.0.0", HasAccessibilityContract: true, Name: "Hero", Role: "region", Keyboard: "none", Focus: "none"}},
		Accessibility: runner.AccessibilityObservation{Scanned: true},
		Content: runner.ContentObservation{
			Entries: []runner.ContentEntryObservation{{Type: "product", Key: "p1"}},
			Claims:  []runner.ClaimObservation{{Key: "claim-1", Status: "verified", Published: true, Source: "https://source.example"}},
		},
		Performance: runner.PerformanceObservation{Measured: true, TTFBMs: 100, FCMPs: 500, LoadMs: 1000},
		Security:    runner.SecurityObservation{Scanned: true},
		Resilience:  runner.ResilienceObservation{ChecksRan: true, HealthCheckPassed: true, NotFoundPageVerified: true},
		Locales:     []runner.LocaleObservation{{Locale: "zh-CN", Required: true, CoveredRoutes: 1, ExpectedRoutes: 1}},
		Visual: browser.VisualEvidence{
			Compared: true, CandidateDigest: "c", BaselineDigest: "b",
			Viewports: []browser.ViewportDiff{{Viewport: browser.Viewport{Name: "desktop", Width: 1440, Height: 900}, PixelDiffRatio: 0.001}},
		},
	}
}

func TestQualityReleaseDeployRollbackHTTPFlow(t *testing.T) {
	env := newRuntimeHTTPEnvironment(t, &runtimeTestExecutor{spec: agent.ExecutorSpec{
		Key: "provider.delivery", Version: "1", Description: "delivery HTTP test executor",
		Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
		DefaultTimeoutMillis: 10000, MaxTimeoutMillis: 60000,
	}})
	origin := "http://example.test"

	// 认证、权限、项目隔离与 CSRF。
	if recorder := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/quality/reports", "/quality/reports", "", "", nil, nil); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated quality list status = %d, want 401", recorder.Code)
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/quality/reports", "/quality/reports", env.viewerCookie, "", nil, nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer quality list status = %d, want 403", recorder.Code)
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodGet, "other", "/quality/reports", "/quality/reports", env.adminCookie, "", nil, nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project quality list status = %d, want 404", recorder.Code)
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/quality/reports", "/quality/reports", env.adminCookie, "", map[string]any{"profile_key": "base"}, nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF evaluate status = %d, want 403", recorder.Code)
	}

	// 质量评估：非法 Profile 422，通过输入生成 Gate 通过的报告。
	invalid := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/quality/reports", "/quality/reports", env.adminCookie, origin, map[string]any{"profile_key": "Bad Key!"}, nil)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid profile status = %d body=%s", invalid.Code, invalid.Body.String())
	}
	scope := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/quality/reports", "/quality/reports", env.adminCookie, origin, map[string]any{
		"profile_key": "base", "input": func() runner.Input { in := passingQualityInput(); in.ProjectKey = "other"; return in }(),
	}, nil)
	if scope.Code != http.StatusUnprocessableEntity {
		t.Fatalf("scope mismatch status = %d body=%s", scope.Code, scope.Body.String())
	}
	evaluated := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/quality/reports", "/quality/reports", env.adminCookie, origin, map[string]any{
		"profile_key": "base", "input": passingQualityInput(),
	}, nil)
	if evaluated.Code != http.StatusOK {
		t.Fatalf("evaluate status = %d body=%s", evaluated.Code, evaluated.Body.String())
	}
	var evaluatedBody struct {
		Item profile.Report `json:"item"`
	}
	if envelope := decodeEnvelope(t, evaluated, &evaluatedBody); !envelope.OK || !evaluatedBody.Item.Gate.Passed || evaluatedBody.Item.Digest() == "" {
		t.Fatalf("evaluated report = %+v", evaluatedBody.Item)
	}
	reportDigest := evaluatedBody.Item.Digest()

	blocked := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/quality/reports", "/quality/reports", env.adminCookie, origin, map[string]any{
		"profile_key": "base", "input": runner.Input{ProjectKey: "demo", SourceCommit: "abc1234"},
	}, nil)
	var blockedBody struct {
		Item profile.Report `json:"item"`
	}
	if envelope := decodeEnvelope(t, blocked, &blockedBody); !envelope.OK || blockedBody.Item.Gate.Passed {
		t.Fatalf("incomplete input must not pass gate: %+v", blockedBody.Item)
	}
	blockedDigest := blockedBody.Item.Digest()

	list := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/quality/reports", "/quality/reports?source_commit=abc1234", env.adminCookie, "", nil, nil)
	var listBody struct {
		Items []profile.Report `json:"items"`
	}
	if envelope := decodeEnvelope(t, list, &listBody); !envelope.OK || len(listBody.Items) != 2 {
		t.Fatalf("quality list = %d items", len(listBody.Items))
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/quality/reports", "/quality/reports?limit=bad", env.adminCookie, "", nil, nil); recorder.Code != http.StatusBadRequest {
		t.Fatalf("invalid limit status = %d, want 400", recorder.Code)
	}
	getReport := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/quality/reports/{digest}", "/quality/reports/"+reportDigest, env.adminCookie, "", nil, map[string]string{"digest": reportDigest})
	if getReport.Code != http.StatusOK {
		t.Fatalf("get quality report status = %d body=%s", getReport.Code, getReport.Body.String())
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/quality/reports/{digest}", "/quality/reports/missing", env.adminCookie, "", nil, map[string]string{"digest": "missing"}); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing quality report status = %d, want 404", recorder.Code)
	}
	findings := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/quality/reports/{digest}/findings", "/quality/reports/"+reportDigest+"/findings", env.adminCookie, "", nil, map[string]string{"digest": reportDigest})
	var findingsBody struct {
		Items []profile.Finding `json:"items"`
	}
	if envelope := decodeEnvelope(t, findings, &findingsBody); !envelope.OK || len(findingsBody.Items) == 0 {
		t.Fatalf("findings = %d", len(findingsBody.Items))
	}

	// 人工审查：viewer 无审查权限 403，非法决策 422，管理员批准成功。
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/quality/reports/{digest}/reviews", "/quality/reports/"+reportDigest+"/reviews", env.viewerCookie, origin, map[string]any{"decision": "approved"}, map[string]string{"digest": reportDigest}); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer review status = %d, want 403", recorder.Code)
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/quality/reports/{digest}/reviews", "/quality/reports/"+reportDigest+"/reviews", env.adminCookie, origin, map[string]any{"decision": "bogus"}, map[string]string{"digest": reportDigest}); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid decision status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	reviewed := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/quality/reports/{digest}/reviews", "/quality/reports/"+reportDigest+"/reviews", env.adminCookie, origin, map[string]any{"decision": "approved", "comment": "人工审查通过"}, map[string]string{"digest": reportDigest})
	var reviewedBody struct {
		Item profile.Report `json:"item"`
	}
	if envelope := decodeEnvelope(t, reviewed, &reviewedBody); !envelope.OK || reviewedBody.Item.HumanReview == nil || reviewedBody.Item.HumanReview.Reviewer != "admin" || !reviewedBody.Item.Gate.Passed {
		t.Fatalf("reviewed report = %+v", reviewedBody.Item)
	}

	// Release 创建：门禁未通过阻止；通过后创建不可变 Release 与确定性 Bundle。
	createBody := func(digest, contentDigest string) map[string]any {
		return map[string]any{
			"source_commit": "abc1234", "pack_set_digest": "pack", "runtime_version": "1.0.0",
			"component_versions": map[string]string{"hero": "1.0.0"}, "content_digest": contentDigest,
			"config_digest": "config-1", "quality_report_digest": digest,
			"environments": []string{"staging", "production"},
			"files":        map[string]string{"index.html": base64.StdEncoding.EncodeToString([]byte("hello " + contentDigest))},
		}
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/releases", "/releases", env.adminCookie, origin, createBody(blockedDigest, "content-blocked"), nil); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blocked gate release status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/releases", "/releases", env.adminCookie, origin, createBody("missing", "content-missing"), nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing report release status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	createdRecorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/releases", "/releases", env.adminCookie, origin, createBody(reportDigest, "content-a"), nil)
	if createdRecorder.Code != http.StatusOK {
		t.Fatalf("create release status = %d body=%s", createdRecorder.Code, createdRecorder.Body.String())
	}
	var createdBody struct {
		Item struct {
			Digest       string           `json:"digest"`
			BundleDigest string           `json:"bundle_digest"`
			Manifest     release.Manifest `json:"manifest"`
		} `json:"item"`
	}
	if envelope := decodeEnvelope(t, createdRecorder, &createdBody); !envelope.OK || createdBody.Item.Digest == "" || createdBody.Item.BundleDigest == "" {
		t.Fatalf("created release = %+v", createdBody.Item)
	}
	releaseA := createdBody.Item.Digest

	// 同一输入重复创建幂等：同一 Release Digest。
	repeat := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/releases", "/releases", env.adminCookie, origin, createBody(reportDigest, "content-a"), nil)
	var repeatBody struct {
		Item struct {
			Digest string `json:"digest"`
		} `json:"item"`
	}
	if envelope := decodeEnvelope(t, repeat, &repeatBody); !envelope.OK || repeatBody.Item.Digest != releaseA {
		t.Fatalf("repeat create digest = %q, want %q", repeatBody.Item.Digest, releaseA)
	}
	// 第二个 Release（不同内容）用于回滚验证。
	secondRecorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", "/releases", "/releases", env.adminCookie, origin, createBody(reportDigest, "content-b"), nil)
	var secondBody struct {
		Item struct {
			Digest string `json:"digest"`
		} `json:"item"`
	}
	if envelope := decodeEnvelope(t, secondRecorder, &secondBody); !envelope.OK || secondBody.Item.Digest == "" || secondBody.Item.Digest == releaseA {
		t.Fatalf("second release = %+v", secondBody.Item)
	}
	releaseB := secondBody.Item.Digest

	if recorder := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/releases/{digest}", "/releases/"+releaseA, env.adminCookie, "", nil, map[string]string{"digest": releaseA}); recorder.Code != http.StatusOK {
		t.Fatalf("get release status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/releases/{digest}", "/releases/missing", env.adminCookie, "", nil, map[string]string{"digest": "missing"}); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing release status = %d, want 404", recorder.Code)
	}
	listReleases := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/releases", "/releases", env.adminCookie, "", nil, nil)
	var releasesBody struct {
		Items []struct {
			Digest string `json:"digest"`
		} `json:"items"`
	}
	if envelope := decodeEnvelope(t, listReleases, &releasesBody); !envelope.OK || len(releasesBody.Items) != 2 {
		t.Fatalf("release list = %d", len(releasesBody.Items))
	}

	// 人工审批：viewer 403，未声明环境 422，staging/production 通过。
	approvePath := "/releases/{digest}/approvals"
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", approvePath, "/releases/"+releaseA+"/approvals", env.viewerCookie, origin, map[string]any{"environment": "staging"}, map[string]string{"digest": releaseA}); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer approve status = %d, want 403", recorder.Code)
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", approvePath, "/releases/"+releaseA+"/approvals", env.adminCookie, origin, map[string]any{"environment": "nowhere"}, map[string]string{"digest": releaseA}); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("undeclared environment status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	for _, environment := range []string{"staging", "production"} {
		recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", approvePath, "/releases/"+releaseA+"/approvals", env.adminCookie, origin, map[string]any{"environment": environment}, map[string]string{"digest": releaseA})
		var body struct {
			Item release.Approval `json:"item"`
		}
		if envelope := decodeEnvelope(t, recorder, &body); !envelope.OK || body.Item.Environment != environment || body.Item.Approver != "admin" || body.Item.Role != release.RoleReleaseApprover {
			t.Fatalf("approval %s = %+v code=%d", environment, body.Item, recorder.Code)
		}
	}
	approvals := serveDeliveryRoute(t, env, http.MethodGet, "demo", approvePath, "/releases/"+releaseA+"/approvals", env.adminCookie, "", nil, map[string]string{"digest": releaseA})
	var approvalsBody struct {
		Items []release.Approval `json:"items"`
	}
	if envelope := decodeEnvelope(t, approvals, &approvalsBody); !envelope.OK || len(approvalsBody.Items) != 2 {
		t.Fatalf("approvals = %d", len(approvalsBody.Items))
	}

	// 部署：未审批环境 409，viewer 403，生产与预发成功。
	deployPattern := "/environments/{environment}/deploy"
	deployTarget := func(environment string) string {
		return "/environments/" + environment + "/deploy"
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", deployPattern, deployTarget("staging"), env.viewerCookie, origin, map[string]any{"release_digest": releaseA}, map[string]string{"environment": "staging"}); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer deploy status = %d, want 403", recorder.Code)
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", deployPattern, deployTarget("staging"), env.adminCookie, origin, map[string]any{"release_digest": releaseB}, map[string]string{"environment": "staging"}); recorder.Code != http.StatusConflict {
		t.Fatalf("unapproved deploy status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	deployed := serveDeliveryRoute(t, env, http.MethodPost, "demo", deployPattern, deployTarget("staging"), env.adminCookie, origin, map[string]any{"release_digest": releaseA}, map[string]string{"environment": "staging"})
	var deployedBody struct {
		Item deploy.Deployment `json:"item"`
	}
	if envelope := decodeEnvelope(t, deployed, &deployedBody); !envelope.OK || deployedBody.Item.Status != "healthy" || deployedBody.Item.Action != "deploy" {
		t.Fatalf("deploy = %+v code=%d body=%s", deployedBody.Item, deployed.Code, deployed.Body.String())
	}
	productionDeploy := serveDeliveryRoute(t, env, http.MethodPost, "demo", deployPattern, deployTarget("production"), env.adminCookie, origin, map[string]any{"release_digest": releaseA}, map[string]string{"environment": "production"})
	if productionDeploy.Code != http.StatusOK {
		t.Fatalf("production deploy status = %d body=%s", productionDeploy.Code, productionDeploy.Body.String())
	}

	// 环境视图：激活 Release、部署记录与事件。
	environmentView := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/environments/{environment}", "/environments/staging", env.adminCookie, "", nil, map[string]string{"environment": "staging"})
	var environmentBody struct {
		Environment string                `json:"environment"`
		Active      *deploy.ActiveRelease `json:"active"`
		Deployments []deploy.Deployment   `json:"deployments"`
		Events      []deploy.Event        `json:"events"`
	}
	if envelope := decodeEnvelope(t, environmentView, &environmentBody); !envelope.OK || environmentBody.Active == nil || environmentBody.Active.ReleaseDigest != releaseA || len(environmentBody.Deployments) != 1 || len(environmentBody.Events) == 0 {
		t.Fatalf("environment view = %+v", environmentBody)
	}
	freshEnvironment := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/environments/{environment}", "/environments/preview", env.adminCookie, "", nil, map[string]string{"environment": "preview"})
	var freshBody struct {
		Active *deploy.ActiveRelease `json:"active"`
	}
	if envelope := decodeEnvelope(t, freshEnvironment, &freshBody); !envelope.OK || freshBody.Active != nil {
		t.Fatalf("empty environment active = %+v", freshBody.Active)
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/environments/{environment}/deployments", "/environments/staging/deployments", env.adminCookie, "", nil, map[string]string{"environment": "staging"}); recorder.Code != http.StatusOK {
		t.Fatalf("deployments list status = %d", recorder.Code)
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/environments/{environment}/events", "/environments/staging/events", env.adminCookie, "", nil, map[string]string{"environment": "staging"}); recorder.Code != http.StatusOK {
		t.Fatalf("environment events status = %d", recorder.Code)
	}

	// 先部署第二个 Release，再回滚到第一个不可变 Release。
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", approvePath, "/releases/"+releaseB+"/approvals", env.adminCookie, origin, map[string]any{"environment": "staging"}, map[string]string{"digest": releaseB}); recorder.Code != http.StatusOK {
		t.Fatalf("approve release B status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveDeliveryRoute(t, env, http.MethodPost, "demo", deployPattern, deployTarget("staging"), env.adminCookie, origin, map[string]any{"release_digest": releaseB}, map[string]string{"environment": "staging"}); recorder.Code != http.StatusOK {
		t.Fatalf("deploy release B status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	rollbackPattern := "/environments/{environment}/rollback"
	rollback := serveDeliveryRoute(t, env, http.MethodPost, "demo", rollbackPattern, "/environments/staging/rollback", env.adminCookie, origin, map[string]any{"release_digest": releaseA}, map[string]string{"environment": "staging"})
	var rollbackBody struct {
		Item deploy.Deployment `json:"item"`
	}
	if envelope := decodeEnvelope(t, rollback, &rollbackBody); !envelope.OK || rollbackBody.Item.Action != "rollback" || rollbackBody.Item.ToReleaseDigest != releaseA || rollbackBody.Item.Status != "healthy" {
		t.Fatalf("rollback = %+v code=%d body=%s", rollbackBody.Item, rollback.Code, rollback.Body.String())
	}
	afterRollback := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/environments/{environment}", "/environments/staging", env.adminCookie, "", nil, map[string]string{"environment": "staging"})
	if envelope := decodeEnvelope(t, afterRollback, &environmentBody); !envelope.OK || environmentBody.Active == nil || environmentBody.Active.ReleaseDigest != releaseA || len(environmentBody.Deployments) != 3 {
		t.Fatalf("environment after rollback = %+v", environmentBody)
	}

	// Release 审计事件与 EasyAdmin 写审计。
	releaseEvents := serveDeliveryRoute(t, env, http.MethodGet, "demo", "/releases/{digest}/events", "/releases/"+releaseA+"/events", env.adminCookie, "", nil, map[string]string{"digest": releaseA})
	var eventsBody struct {
		Items []release.Event `json:"items"`
	}
	if envelope := decodeEnvelope(t, releaseEvents, &eventsBody); !envelope.OK || len(eventsBody.Items) != 3 {
		t.Fatalf("release events = %d", len(eventsBody.Items))
	}
	audits, err := env.sys.ListAudit(context.Background(), 200, 0)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	found := map[string]bool{}
	for _, item := range audits {
		found[item.Action] = true
	}
	for _, action := range []string{
		"sitecreator.quality.report.evaluate", "sitecreator.quality.report.review",
		"sitecreator.release.create", "sitecreator.release.approve", "sitecreator.release.deploy", "sitecreator.release.rollback",
	} {
		if !found[action] {
			t.Fatalf("audit action %q not persisted", action)
		}
	}
}
