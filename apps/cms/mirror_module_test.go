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
	"github.com/iotames/sitecreator/lib/analysis"
	"github.com/iotames/sitecreator/lib/rendering"
)

func TestCMSModuleMirrorTextEditFlow(t *testing.T) {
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

	pageRoute := registrar.routes["GET /api/sitecreator/cms/page"]
	recorder := httptest.NewRecorder()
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
	if pageResponse.Data.Document.Mirror == nil || len(pageResponse.Data.Document.Mirror.TextBlocks) != 2 {
		t.Fatalf("mirror document not returned by API: %s", recorder.Body.String())
	}

	document := pageResponse.Data.Document
	document.Mirror.TextBlocks[0].Value = "Edited English Hero"
	document.Mirror.TextBlocks[0].Translations["zh-CN"] = "修改后的中文标题"
	document.Mirror.TextBlocks[1].Translations["zh-CN"] = ""
	body, err := json.Marshal(map[string]any{"base_version": pageResponse.Data.Version, "document": document})
	if err != nil {
		t.Fatal(err)
	}
	updateRoute := registrar.routes["PUT /api/sitecreator/cms/page"]
	updateURL := "http://example.test/api/sitecreator/cms/page?project=example&route=%2F"
	recorder = httptest.NewRecorder()
	updateRoute.ServeHTTP(recorder, newRequest(http.MethodPut, updateURL, adminCookie, "http://example.test", body))
	if recorder.Code != http.StatusOK {
		t.Fatalf("update page status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	render := func(path string) string {
		recorder := httptest.NewRecorder()
		public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test"+path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("public %s status=%d", path, recorder.Code)
		}
		return recorder.Body.String()
	}
	english := render("/")
	if !strings.Contains(english, "Edited English Hero") || !strings.Contains(english, "Global About") {
		t.Fatalf("english mirror output mismatch: %s", english)
	}
	chinese := render("/zh")
	if !strings.Contains(chinese, "修改后的中文标题") || !strings.Contains(chinese, "Original Copy") {
		t.Fatalf("chinese mirror output should use translation and fallback: %s", chinese)
	}
	if !strings.Contains(chinese, `href="/zh/about-us"`) {
		t.Fatalf("chinese internal links were not localized: %s", chinese)
	}

	siteRoute := registrar.routes["GET /api/sitecreator/cms/site"]
	recorder = httptest.NewRecorder()
	siteRoute.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/site?project=example", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("get site status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var siteResponse struct {
		Data struct {
			Version  int64                 `json:"version"`
			Document rendering.SiteContent `json:"document"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &siteResponse); err != nil {
		t.Fatal(err)
	}
	siteDoc := siteResponse.Data.Document
	siteDoc.MirrorBlocks[0].Value = "Updated Global About"
	siteBody, err := json.Marshal(map[string]any{"base_version": siteResponse.Data.Version, "document": siteDoc})
	if err != nil {
		t.Fatal(err)
	}
	recorder = httptest.NewRecorder()
	registrar.routes["PUT /api/sitecreator/cms/site"].ServeHTTP(recorder,
		newRequest(http.MethodPut, "http://example.test/api/sitecreator/cms/site?project=example", adminCookie, "http://example.test", siteBody))
	if recorder.Code != http.StatusOK {
		t.Fatalf("update site status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(render("/"), "Updated Global About") {
		t.Fatal("global text block update did not reach public page")
	}
}

func writeMirrorSiteFixture(t *testing.T) string {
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
	mustWrite("templates/mirror/home.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title><script src="/static/js/mirror.js"></script></head><body>
<header><a href="/about-us">@@CMS:g:about@@</a><div class="gtranslate_wrapper">@@CMS:locale-switcher@@</div></header>
<main><h1>@@CMS:p:home:hero@@</h1><p>@@CMS:p:home:copy@@</p></main></body></html>`)
	site := rendering.SiteContent{
		SchemaVersion: rendering.SchemaVersion,
		ProjectKey:    "example",
		Name:          "Example",
		DefaultLocale: rendering.LocaleEnglish,
		Locales:       rendering.DefaultLocaleConfigs(),
		MirrorBlocks: []rendering.TextBlock{{
			Key: "g:about", Label: "A", Original: "About", Value: "Global About",
			Translations: map[string]string{rendering.LocaleChinese: "关于"},
		}},
	}
	pages := []rendering.PageContent{{
		SchemaVersion: rendering.SchemaVersion,
		Route:         "/",
		Template:      "mirror-home",
		Title:         "Example",
		Sections:      []analysis.Section{},
		Translations:  map[string]rendering.PageLocalization{rendering.LocaleChinese: {Title: "示例"}},
		Mirror: &rendering.MirrorPage{
			Template: "mirror-home",
			TextBlocks: []rendering.TextBlock{
				{Key: "p:home:hero", Original: "Hero", Value: "Original Hero", Translations: map[string]string{rendering.LocaleChinese: "原始标题"}},
				{Key: "p:home:copy", Original: "Copy", Value: "Original Copy", Translations: map[string]string{rendering.LocaleChinese: "原始正文"}},
			},
		},
	}}
	manifest := rendering.Manifest{
		SchemaVersion:   rendering.SchemaVersion,
		ProjectKey:      "example",
		Name:            "Example",
		Templates:       map[string]string{},
		ContentFiles:    map[string]string{"site": "content/site.json", "pages": "content/pages.json"},
		MirrorTemplates: map[string]string{"mirror-home": "templates/mirror/home.html"},
		Routes:          []rendering.RouteRecord{{Path: "/", Template: "mirror-home", Title: "Example"}},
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
