package cms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/rendering"
)

type releaseTestItem struct {
	ID     int64  `json:"id"`
	Digest string `json:"digest"`
	Status string `json:"status"`
	Active bool   `json:"active"`
}

type releaseTestEnvelope struct {
	Data struct {
		Item releaseTestItem `json:"item"`
	} `json:"data"`
}

func TestCMSReleaseApprovalIsolationAndRollback(t *testing.T) {
	ctx := context.Background()
	database := newTestDatabase(t)
	adminCookie := newPreviewAdminCookie(t, database)
	siteDir := writeMirrorSiteFixture(t)
	if err := os.MkdirAll(filepath.Join(siteDir, "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siteDir, "static", "site.css"), []byte("body{color:#123}"), 0o644); err != nil {
		t.Fatal(err)
	}
	listen := "127.0.0.1:0"
	project := "example"
	m, err := New(database, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.siteDir = &siteDir
	m.siteKey = &project
	m.siteListen = &listen
	enableReleaseApprovalForTest(m)
	enableLocalesForTest(m, rendering.LocaleEnglish, rendering.LocaleChinese)
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	registrar := &testRegistrar{routes: map[string]http.Handler{}}
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}
	public := &publicSiteHandler{module: m}
	render := func(path string) (int, string) {
		recorder := httptest.NewRecorder()
		public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test"+path, nil))
		return recorder.Code, recorder.Body.String()
	}

	if code, body := render("/"); code != http.StatusOK || !strings.Contains(body, "Original Hero") {
		t.Fatalf("workspace public render status=%d body=%s", code, body)
	}
	if code, _ := render("/missing"); code != http.StatusNotFound {
		t.Fatalf("unknown route status=%d, want 404", code)
	}

	createURL := "http://example.test/api/sitecreator/cms/releases?project=example"
	createRoute := registrar.routes["POST /api/sitecreator/cms/releases"]
	recorder := httptest.NewRecorder()
	createRoute.ServeHTTP(recorder, newRequest(http.MethodPost, createURL, "", "http://example.test", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated create release status=%d, want 401", recorder.Code)
	}
	recorder = httptest.NewRecorder()
	createRoute.ServeHTTP(recorder, newRequest(http.MethodPost, createURL, adminCookie, "http://example.test", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("create release status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var firstEnvelope releaseTestEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &firstEnvelope); err != nil {
		t.Fatal(err)
	}
	first := firstEnvelope.Data.Item
	if first.Status != "pending" || len(first.Digest) != 64 {
		t.Fatalf("unexpected created release: %#v", first)
	}
	snapshotDir := filepath.Join(siteDir, "releases", first.Digest)
	for _, relative := range []string{"runtime-manifest.json", "release-manifest.json", "content/site.json", "content/pages.json", "templates/mirror/home.html", "static/site.css"} {
		if _, statErr := os.Stat(filepath.Join(snapshotDir, filepath.FromSlash(relative))); statErr != nil {
			t.Fatalf("release snapshot missing %s: %v", relative, statErr)
		}
	}

	releaseAction := func(action string, id int64, body []byte) *httptest.ResponseRecorder {
		route := registrar.routes["POST /api/sitecreator/cms/releases/{id}/"+action]
		if route == nil {
			t.Fatalf("release action route %q not registered", action)
		}
		request := newRequest(http.MethodPost,
			"http://example.test/api/sitecreator/cms/releases/"+jsonNumber(id)+"/"+action+"?project=example",
			adminCookie, "http://example.test", body)
		request.SetPathValue("id", jsonNumber(id))
		recorder := httptest.NewRecorder()
		route.ServeHTTP(recorder, request)
		return recorder
	}
	if code := releaseAction("publish", first.ID, nil).Code; code != http.StatusConflict {
		t.Fatalf("publish pending release status=%d, want 409", code)
	}
	if recorder := releaseAction("approve", first.ID, []byte(`{"note":"内容已核对"}`)); recorder.Code != http.StatusOK {
		t.Fatalf("approve release status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = releaseAction("publish", first.ID, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("publish approved release status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var publishedEnvelope releaseTestEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &publishedEnvelope); err != nil {
		t.Fatal(err)
	}
	if publishedEnvelope.Data.Item.Status != "published" || !publishedEnvelope.Data.Item.Active {
		t.Fatalf("unexpected published release: %#v", publishedEnvelope.Data.Item)
	}
	if code, body := render("/"); code != http.StatusOK || !strings.Contains(body, "Original Hero") {
		t.Fatalf("published public render status=%d body=%s", code, body)
	}
	if code, body := render("/static/site.css"); code != http.StatusOK || !strings.Contains(body, "body{color:#123}") {
		t.Fatalf("published static status=%d body=%s", code, body)
	}
	if code, body := render("/zh"); code != http.StatusOK || !strings.Contains(body, "原始标题") {
		t.Fatalf("published localized render status=%d body=%s", code, body)
	}

	pageRoute := registrar.routes["GET /api/sitecreator/cms/page"]
	recorder = httptest.NewRecorder()
	pageRoute.ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/page?project=example&route=%2F", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("get page status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var pageResponse struct {
		Data struct {
			Version  int64                 `json:"version"`
			Document rendering.PageContent `json:"document"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &pageResponse); err != nil {
		t.Fatal(err)
	}
	document := pageResponse.Data.Document
	document.Mirror.TextBlocks[0].Value = "Edited After Release"
	updateBody, err := json.Marshal(map[string]any{"base_version": pageResponse.Data.Version, "document": document})
	if err != nil {
		t.Fatal(err)
	}
	recorder = httptest.NewRecorder()
	registrar.routes["PUT /api/sitecreator/cms/page"].ServeHTTP(recorder, newRequest(http.MethodPut,
		"http://example.test/api/sitecreator/cms/page?project=example&route=%2F", adminCookie, "http://example.test", updateBody))
	if recorder.Code != http.StatusOK {
		t.Fatalf("update page after release status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if _, body := render("/"); !strings.Contains(body, "Original Hero") || strings.Contains(body, "Edited After Release") {
		t.Fatalf("published release must stay immutable after workspace edit: %s", body)
	}
	previewRecorder := httptest.NewRecorder()
	registrar.routes["GET /api/sitecreator/cms/preview"].ServeHTTP(previewRecorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/preview?project=example&route=%2F", adminCookie, "", nil))
	if previewRecorder.Code != http.StatusOK || !strings.Contains(previewRecorder.Body.String(), "Edited After Release") {
		t.Fatalf("workspace preview should show edited draft: status=%d body=%s", previewRecorder.Code, previewRecorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	createRoute.ServeHTTP(recorder, newRequest(http.MethodPost, createURL, adminCookie, "http://example.test", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("create second release status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var secondEnvelope releaseTestEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &secondEnvelope); err != nil {
		t.Fatal(err)
	}
	second := secondEnvelope.Data.Item
	if second.Digest == first.Digest || second.Status != "pending" {
		t.Fatalf("second release should have new digest: %#v", second)
	}
	if recorder := releaseAction("approve", second.ID, nil); recorder.Code != http.StatusOK {
		t.Fatalf("approve second status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := releaseAction("publish", second.ID, nil); recorder.Code != http.StatusOK {
		t.Fatalf("publish second status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if _, body := render("/"); !strings.Contains(body, "Edited After Release") {
		t.Fatalf("second release should be live: %s", body)
	}
	if recorder := releaseAction("rollback", first.ID, nil); recorder.Code != http.StatusOK {
		t.Fatalf("rollback first status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if _, body := render("/"); !strings.Contains(body, "Original Hero") || strings.Contains(body, "Edited After Release") {
		t.Fatalf("rollback should restore first snapshot: %s", body)
	}

	recorder = httptest.NewRecorder()
	registrar.routes["GET /api/sitecreator/cms/releases"].ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/releases?project=example", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("list releases status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var listResponse struct {
		Data struct {
			Items           []releaseTestItem `json:"items"`
			ActiveReleaseID int64             `json:"active_release_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &listResponse); err != nil {
		t.Fatal(err)
	}
	if len(listResponse.Data.Items) != 2 || listResponse.Data.ActiveReleaseID != first.ID {
		t.Fatalf("release list mismatch: %#v", listResponse.Data)
	}
	recorder = httptest.NewRecorder()
	registrar.routes["GET /api/sitecreator/cms/site"].ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/site?project=example", adminCookie, "", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), first.Digest) {
		t.Fatalf("site payload should expose active release: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func jsonNumber(value int64) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func TestCMSReleasePublishPermissionIsolation(t *testing.T) {
	ctx := context.Background()
	database := newTestDatabase(t)
	if err := system.EnsureSchema(database); err != nil {
		t.Fatal(err)
	}
	sys := system.NewSystem(database, httpapi.NewCatalog(), nil)
	if _, err := sys.Setup(ctx, "admin", "Administrator", "Password123!", "127.0.0.1", "test", "setup", true); err != nil {
		t.Fatal(err)
	}
	adminCookie, _, _, err := sys.Login(ctx, "admin", "Password123!", "127.0.0.1", "test", "login-admin")
	if err != nil {
		t.Fatal(err)
	}
	adminPrincipal, err := sys.Authenticate(ctx, adminCookie)
	if err != nil {
		t.Fatal(err)
	}
	for _, perm := range []module.PermissionMeta{
		{Code: PermissionRead, Name: "查看 SiteCreator 站点内容"},
		{Code: PermissionWrite, Name: "编辑 SiteCreator 站点内容"},
		{Code: PermissionPublish, Name: "审批与发布 SiteCreator 版本"},
	} {
		if err := sys.RegisterPermission(ctx, perm.Code, perm.Name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sys.CreateRole(ctx, adminPrincipal, "content_editor", "内容编辑", "",
		[]string{PermissionRead, PermissionWrite}, "127.0.0.1", "test", "role-editor"); err != nil {
		t.Fatal(err)
	}
	if _, err := sys.CreateUser(ctx, adminPrincipal, "editor", "Editor", "Password123!",
		[]string{"content_editor"}, "127.0.0.1", "test", "user-editor"); err != nil {
		t.Fatal(err)
	}
	editorCookie, _, _, err := sys.Login(ctx, "editor", "Password123!", "127.0.0.1", "test", "login-editor")
	if err != nil {
		t.Fatal(err)
	}

	siteDir := writeMirrorSiteFixture(t)
	listen := "127.0.0.1:0"
	project := "example"
	m, err := New(database, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.siteDir = &siteDir
	m.siteKey = &project
	m.siteListen = &listen
	enableReleaseApprovalForTest(m)
	enableLocalesForTest(m, rendering.LocaleEnglish, rendering.LocaleChinese)
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	registrar := &testRegistrar{routes: map[string]http.Handler{}}
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}

	call := func(pattern, cookie string, body []byte, pathValues map[string]string) *httptest.ResponseRecorder {
		route := registrar.routes[pattern]
		if route == nil {
			t.Fatalf("route %q not registered", pattern)
		}
		request := newRequest(http.MethodPost, "http://example.test/api/sitecreator/cms/releases?project=example",
			cookie, "http://example.test", body)
		for key, value := range pathValues {
			request.SetPathValue(key, value)
		}
		recorder := httptest.NewRecorder()
		route.ServeHTTP(recorder, request)
		return recorder
	}

	created := call("POST /api/sitecreator/cms/releases", editorCookie, nil, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("editor (write) create release status=%d body=%s", created.Code, created.Body.String())
	}
	var envelope releaseTestEnvelope
	if err := json.Unmarshal(created.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	id := jsonNumber(envelope.Data.Item.ID)

	for _, action := range []string{"approve", "reject", "publish", "rollback"} {
		recorder := call("POST /api/sitecreator/cms/releases/{id}/"+action, editorCookie, nil, map[string]string{"id": id})
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("editor without publish permission %s status=%d, want 403; body=%s", action, recorder.Code, recorder.Body.String())
		}
	}
	approve := call("POST /api/sitecreator/cms/releases/{id}/approve", adminCookie, nil, map[string]string{"id": id})
	if approve.Code != http.StatusOK {
		t.Fatalf("admin approve status=%d body=%s", approve.Code, approve.Body.String())
	}
	publish := call("POST /api/sitecreator/cms/releases/{id}/publish", adminCookie, nil, map[string]string{"id": id})
	if publish.Code != http.StatusOK {
		t.Fatalf("admin publish status=%d body=%s", publish.Code, publish.Body.String())
	}
}
