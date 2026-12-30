package cms

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/lib/rendering"
)

func newPreviewAdminCookie(t *testing.T, database *db.DB) string {
	t.Helper()
	ctx := context.Background()
	if err := system.EnsureSchema(database); err != nil {
		t.Fatal(err)
	}
	sys := system.NewSystem(database, httpapi.NewCatalog(), nil)
	if _, err := sys.Setup(ctx, "admin", "Administrator", "Password123!", "127.0.0.1", "test", "setup", true); err != nil {
		t.Fatal(err)
	}
	cookie, _, _, err := sys.Login(ctx, "admin", "Password123!", "127.0.0.1", "test", "login-admin")
	if err != nil {
		t.Fatal(err)
	}
	return cookie
}

func TestRewritePreviewStaticURLs(t *testing.T) {
	input := "<link href=\"/static/css/site.css\"><style>body{background:url(/static/img/bg.png)}</style>" +
		"<img srcset=\"/static/a.png 1x, /static/b.png 2x\"><a href=\"https://cdn.example.com/static/keep.png\">x</a>"
	got := rewritePreviewStaticURLs(input)
	for _, want := range []string{
		"href=\"/api/sitecreator/cms/preview/static/css/site.css\"",
		"url(/api/sitecreator/cms/preview/static/img/bg.png)",
		"srcset=\"/api/sitecreator/cms/preview/static/a.png 1x, /api/sitecreator/cms/preview/static/b.png 2x\"",
		"https://cdn.example.com/static/keep.png",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("rewritten output missing %q: %s", want, got)
		}
	}
}

func TestStripPreviewScripts(t *testing.T) {
	input := `<html><head><script src="/static/js/site.js"></script><script>window.bad = 1</script></head><body><p>Body</p></body></html>`
	got := stripPreviewScripts(input)
	if strings.Contains(strings.ToLower(got), "<script") || strings.Contains(got, "window.bad") {
		t.Fatalf("preview scripts were not stripped: %s", got)
	}
	if !strings.Contains(got, "<p>Body</p>") {
		t.Fatalf("preview content was changed unexpectedly: %s", got)
	}
}

func TestCMSModulePreviewEndpoint(t *testing.T) {
	ctx := context.Background()
	database := newTestDatabase(t)
	adminCookie := newPreviewAdminCookie(t, database)
	siteDir := writeMirrorSiteFixture(t)
	mustWritePreviewFile(t, siteDir, "static/css/site.css", "body{background:url(/static/img/bg.png)}")
	mustWritePreviewFile(t, siteDir, "static/img/bg.png", "PNGDATA")
	listen := "127.0.0.1:0"
	project := "example"
	m, err := New(database, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.siteDir = &siteDir
	m.siteKey = &project
	m.siteListen = &listen
	enableLocalesForTest(m, rendering.LocaleEnglish, rendering.LocaleChinese)
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	registrar := &testRegistrar{routes: map[string]http.Handler{}}
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}
	previewRoute := registrar.routes["GET /api/sitecreator/cms/preview"]
	previewURL := "http://example.test/api/sitecreator/cms/preview?project=example&route=%2F&locale=en-US"

	recorder := httptest.NewRecorder()
	previewRoute.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, previewURL, nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated preview status = %d, want 401", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	previewRoute.ServeHTTP(recorder, newRequest(http.MethodGet, previewURL, adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("preview status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	heroMarker := "<!--cms:" + hex.EncodeToString([]byte("p:home:hero")) + "-->"
	if !strings.Contains(body, heroMarker+"Original Hero") {
		t.Fatalf("preview missing annotated hero block: %s", body)
	}
	if !strings.Contains(body, "<!--cms:"+hex.EncodeToString([]byte("g:about"))+"-->Global About") {
		t.Fatalf("preview missing annotated global block: %s", body)
	}
	if strings.Contains(body, "@@CMS:") {
		t.Fatalf("preview leaked unresolved marker: %s", body)
	}
	if strings.Contains(strings.ToLower(body), "<script") {
		t.Fatalf("preview must not contain executable scripts: %s", body)
	}
	if got := recorder.Header().Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'none'") || !strings.Contains(got, "frame-ancestors 'self'") {
		t.Fatalf("preview CSP = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("preview Cache-Control = %q", got)
	}

	recorder = httptest.NewRecorder()
	previewRoute.ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/preview?project=example&route=%2F&locale=zh-CN", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("chinese preview status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), heroMarker+"原始标题") {
		t.Fatalf("chinese preview did not use translation: %s", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "<!--cms:"+hex.EncodeToString([]byte("p:home:copy"))+"-->原始正文") {
		t.Fatalf("chinese preview did not use copy translation: %s", recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	previewRoute.ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/preview?project=example&route=%2Fmissing", adminCookie, "", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("missing preview route status = %d, want 404", recorder.Code)
	}

	staticRoute := registrar.routes["GET /api/sitecreator/cms/preview/static/{path...}"]
	staticRequest := newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/preview/static/css/site.css", adminCookie, "", nil)
	staticRequest.SetPathValue("path", "css/site.css")
	recorder = httptest.NewRecorder()
	staticRoute.ServeHTTP(recorder, staticRequest)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "url(/api/sitecreator/cms/preview/static/img/bg.png)") {
		t.Fatalf("preview static css status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); !strings.Contains(got, "text/css") {
		t.Fatalf("preview static css Content-Type = %q", got)
	}

	imageRequest := newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/preview/static/img/bg.png", adminCookie, "", nil)
	imageRequest.SetPathValue("path", "img/bg.png")
	recorder = httptest.NewRecorder()
	staticRoute.ServeHTTP(recorder, imageRequest)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "PNGDATA" {
		t.Fatalf("preview static image status=%d body=%q", recorder.Code, recorder.Body.String())
	}

	traversalRequest := newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/preview/static/../content/pages.json", adminCookie, "", nil)
	traversalRequest.SetPathValue("path", "../content/pages.json")
	recorder = httptest.NewRecorder()
	staticRoute.ServeHTTP(recorder, traversalRequest)
	if recorder.Code != http.StatusNotFound || strings.Contains(recorder.Body.String(), "Original Hero") {
		t.Fatalf("preview static traversal status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	unauthStatic := httptest.NewRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/preview/static/css/site.css", nil)
	recorder = httptest.NewRecorder()
	staticRoute.ServeHTTP(recorder, unauthStatic)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated preview static status = %d, want 401", recorder.Code)
	}

	public := &publicSiteHandler{module: m}
	recorder = httptest.NewRecorder()
	public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test/", nil))
	if recorder.Code != http.StatusOK || strings.Contains(recorder.Body.String(), "<!--cms:") {
		t.Fatalf("public output must stay unannotated: %s", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `<script src="/static/js/mirror.js"></script>`) {
		t.Fatalf("public output must keep its normal script: %s", recorder.Body.String())
	}
}

func mustWritePreviewFile(t *testing.T, root, relative, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
