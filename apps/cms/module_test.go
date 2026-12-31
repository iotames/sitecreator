package cms

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/analysis"
	"github.com/iotames/sitecreator/lib/rendering"
	_ "modernc.org/sqlite"
)

type testRegistrar struct {
	routes map[string]http.Handler
}

func (r *testRegistrar) Handle(pattern string, handler http.Handler) error {
	r.routes[pattern] = handler
	return nil
}

func (r *testRegistrar) RegisterPage(module.PageMeta) error             { return nil }
func (r *testRegistrar) RegisterPermission(module.PermissionMeta) error { return nil }

func TestModuleRegistersCMSRoutes(t *testing.T) {
	m, err := New(newTestDatabase(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	registrar := &testRegistrar{routes: map[string]http.Handler{}}
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}
	for _, pattern := range []string{
		"GET /api/sitecreator/cms/sites",
		"GET /api/sitecreator/cms/site",
		"PUT /api/sitecreator/cms/site",
		"GET /api/sitecreator/cms/pages",
		"GET /api/sitecreator/cms/page",
		"PUT /api/sitecreator/cms/page",
		"GET /api/sitecreator/cms/page/revisions",
		"POST /api/sitecreator/cms/page/restore",
		"GET /api/sitecreator/cms/preview",
		"GET /api/sitecreator/cms/preview/static/{path...}",
	} {
		if registrar.routes[pattern] == nil {
			t.Errorf("route %q was not registered", pattern)
		}
	}
}

func TestCMSModuleAuthWriteAndPublicRenderFlow(t *testing.T) {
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
	if _, err := sys.CreateUser(ctx, adminPrincipal, "viewer", "Viewer", "Password123!", nil, "127.0.0.1", "test", "create-viewer"); err != nil {
		t.Fatal(err)
	}
	viewerCookie, _, _, err := sys.Login(ctx, "viewer", "Password123!", "127.0.0.1", "test", "login-viewer")
	if err != nil {
		t.Fatal(err)
	}

	siteDir := writeSiteFixture(t)
	listen := "127.0.0.1:0"
	project := "example"
	m, err := New(database, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.siteDir = &siteDir
	m.siteKey = &project
	m.siteListen = &listen
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	registrar := &testRegistrar{routes: map[string]http.Handler{}}
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}

	pagesRoute := registrar.routes["GET /api/sitecreator/cms/pages"]
	recorder := httptest.NewRecorder()
	pagesRoute.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/pages?project=example", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", recorder.Code)
	}
	recorder = httptest.NewRecorder()
	pagesRoute.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/pages?project=example", viewerCookie, "", nil))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("permissionless status = %d, want 403; body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	pagesRoute.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/pages?project=example", adminCookie, "", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"route":"/"`) {
		t.Fatalf("list pages status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	pageRoute := registrar.routes["GET /api/sitecreator/cms/page"]
	recorder = httptest.NewRecorder()
	pageRoute.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/page?project=example&route=%2F", adminCookie, "", nil))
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
	marker := "CMS public runtime marker"
	document.Sections[0].Heading = marker
	body, err := json.Marshal(map[string]any{"base_version": pageResponse.Data.Version, "document": document})
	if err != nil {
		t.Fatal(err)
	}

	updateRoute := registrar.routes["PUT /api/sitecreator/cms/page"]
	updateURL := "http://example.test/api/sitecreator/cms/page?project=example&route=%2F"
	recorder = httptest.NewRecorder()
	updateRoute.ServeHTTP(recorder, newRequest(http.MethodPut, updateURL, adminCookie, "", body))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("write without Origin/Referer status=%d, want 403", recorder.Code)
	}
	recorder = httptest.NewRecorder()
	updateRoute.ServeHTTP(recorder, newRequest(http.MethodPut, updateURL, adminCookie, "http://example.test", body))
	if recorder.Code != http.StatusOK {
		t.Fatalf("update page status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var updateResponse struct {
		Data struct {
			PreviewUpdated bool `json:"preview_updated"`
			Item           struct {
				Version int64 `json:"version"`
			} `json:"item"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &updateResponse); err != nil {
		t.Fatal(err)
	}
	if updateResponse.Data.Item.Version != 2 || !updateResponse.Data.PreviewUpdated {
		t.Fatalf("update response = %s", recorder.Body.String())
	}

	public := &publicSiteHandler{module: m}
	recorder = httptest.NewRecorder()
	public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test/", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), marker) {
		t.Fatalf("public page status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test/static/site.css", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "body{color:#111}") {
		t.Fatalf("public static status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	updateRoute.ServeHTTP(recorder, newRequest(http.MethodPut, updateURL, adminCookie, "http://example.test", body))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("stale update status=%d, want 409; body=%s", recorder.Code, recorder.Body.String())
	}
	restoreBody := []byte(`{"base_version":2,"revision_version":1}`)
	recorder = httptest.NewRecorder()
	registrar.routes["POST /api/sitecreator/cms/page/restore"].ServeHTTP(recorder,
		newRequest(http.MethodPost, "http://example.test/api/sitecreator/cms/page/restore?project=example&route=%2F", adminCookie, "http://example.test", restoreBody))
	if recorder.Code != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test/", nil))
	if recorder.Code != http.StatusOK || strings.Contains(recorder.Body.String(), marker) {
		t.Fatalf("public page after restore status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func newTestDatabase(t *testing.T) *db.DB {
	t.Helper()
	database, err := db.Open("sqlite", filepath.Join(t.TempDir(), "app.db"), system.CoreSource())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func newRequest(method, target, cookie, origin string, body []byte) *http.Request {
	request := httptest.NewRequest(method, target, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Requested-With", "fetch")
	if cookie != "" {
		request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	return request
}

func TestPreviewDirValueAndLegacyCleanup(t *testing.T) {
	siteDir := t.TempDir()
	empty := ""
	m := &Module{siteDir: &siteDir, previewDir: &empty}
	if got := m.PreviewDir(); got != filepath.Join(siteDir, "dist") {
		t.Fatalf("PreviewDir()=%q, want legacy fallback", got)
	}
	custom := filepath.Join(t.TempDir(), "tmp", "dist")
	m.previewDir = &custom
	if got := m.PreviewDir(); got != filepath.Clean(custom) {
		t.Fatalf("PreviewDir()=%q, want %q", got, custom)
	}
	legacyDir := filepath.Join(siteDir, "dist")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "index.html"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cleanupLegacyPreviewDir(siteDir, custom); err != nil {
		t.Fatalf("cleanupLegacyPreviewDir(): %v", err)
	}
	if _, err := os.Stat(legacyDir); !os.IsNotExist(err) {
		t.Fatalf("legacy dist still exists, err=%v", err)
	}
}

func writeSiteFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mustWrite := func(relative, content string) {
		t.Helper()
		target := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("templates/home.html", `<!doctype html><html lang="en"><head><title>{{.Page.Title}}</title></head><body><h1>{{(index .Page.Sections 0).Heading}}</h1><p>{{.Site.Name}}</p></body></html>`)
	mustWrite("static/site.css", "body{color:#111}")
	site := rendering.SiteContent{
		SchemaVersion: rendering.SchemaVersion,
		ProjectKey:    "example",
		Name:          "Example",
		Navigation:    []analysis.NavItem{{Text: "Home", URL: "/", Region: "header", Internal: true}},
	}
	pages := []rendering.PageContent{{
		SchemaVersion: rendering.SchemaVersion,
		Route:         "/",
		Template:      "home",
		Title:         "Example",
		Sections:      []analysis.Section{{Key: "hero", Kind: "hero", Heading: "Initial heading", Text: []string{"Body"}}},
	}}
	manifest := rendering.Manifest{
		SchemaVersion: rendering.SchemaVersion,
		ProjectKey:    "example",
		Name:          "Example",
		Templates:     map[string]string{"home": "templates/home.html"},
		ContentFiles:  map[string]string{"site": "content/site.json", "pages": "content/pages.json"},
		StaticFiles:   []string{"static/site.css"},
		Routes:        []rendering.RouteRecord{{Path: "/", Template: "home", Title: "Example"}},
	}
	for relative, value := range map[string]any{
		"runtime-manifest.json": manifest,
		"content/site.json":     site,
		"content/pages.json":    pages,
	} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		mustWrite(relative, string(encoded))
	}
	return root
}
