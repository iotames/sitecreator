package cms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/httpapi"
)

func TestCollectionBlockBindRendersNewEntries(t *testing.T) {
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
	siteDir := writeEntriesSiteFixture(t)
	homeTemplate := filepath.Join(siteDir, "templates", "mirror", "home.html")
	homeHTML := `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title></head><body><aside class="side"><ul class="side-list"><li><a href="/product/waffle-knit">W</a></li></ul></aside><main><div class="cms-grid"><a class="card" href="/product/waffle-knit">Waffle</a><a class="card" href="/product/rib-knit">Rib</a></div></main></body></html>`
	if err := os.WriteFile(homeTemplate, []byte(homeHTML), 0o644); err != nil {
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
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	registrar := &testRegistrar{routes: map[string]http.Handler{}}
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}
	public := &publicSiteHandler{module: m}
	renderPublic := func(path string) (int, string) {
		recorder := httptest.NewRecorder()
		public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test"+path, nil))
		return recorder.Code, recorder.Body.String()
	}
	pageVersion := func() int64 {
		recorder := httptest.NewRecorder()
		registrar.routes["GET /api/sitecreator/cms/page"].ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/page?project=example&route=%2F", adminCookie, "", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("get page status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		return int64(decodeData(t, recorder)["version"].(float64))
	}

	bindBody, _ := json.Marshal(map[string]any{"collection": "products", "limit": 12, "base_version": pageVersion()})
	recorder := httptest.NewRecorder()
	registrar.routes["POST /api/sitecreator/cms/content/collection-blocks/bind"].ServeHTTP(recorder, newRequest(http.MethodPost, "http://example.test/api/sitecreator/cms/content/collection-blocks/bind?project=example&route=%2F", adminCookie, "http://example.test", bindBody))
	if recorder.Code != http.StatusOK {
		t.Fatalf("bind status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	data := decodeData(t, recorder)
	block := data["block"].(map[string]any)
	if block["key"] != "products-1" || block["collection"] != "products" {
		t.Fatalf("unexpected bound block: %v", block)
	}
	templateAfterBind, err := os.ReadFile(homeTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(templateAfterBind), `<div class="cms-grid"><!--CMS:collection:start:products-1-->`) {
		t.Fatalf("expected markers inside detected product grid, got: %s", templateAfterBind)
	}
	status, body := renderPublic("/")
	if status != http.StatusOK {
		t.Fatalf("public home status=%d", status)
	}
	for _, want := range []string{`data-site-collection="products"`, `href="/product/rib-knit"`, `href="/product/waffle-knit"`, "Rib Knit"} {
		if !strings.Contains(body, want) {
			t.Fatalf("public home missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, `<a class="card"`) {
		t.Fatalf("static fallback cards should be replaced by dynamic cards:\n%s", body)
	}

	// 再次绑定同一集合应被拒绝（幂等保护：避免重复包裹同一区域）。
	recorder = httptest.NewRecorder()
	registrar.routes["POST /api/sitecreator/cms/content/collection-blocks/bind"].ServeHTTP(recorder, newRequest(http.MethodPost, "http://example.test/api/sitecreator/cms/content/collection-blocks/bind?project=example&route=%2F", adminCookie, "http://example.test", bindBody))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate bind status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	// 新建产品后，首页动态列表自动收录。
	createBody, _ := json.Marshal(map[string]any{"collection": "products", "title": "New Knit – Example", "slug": "new-knit"})
	recorder = httptest.NewRecorder()
	registrar.routes["POST /api/sitecreator/cms/content/entries"].ServeHTTP(recorder, newRequest(http.MethodPost, "http://example.test/api/sitecreator/cms/content/entries?project=example", adminCookie, "http://example.test", createBody))
	if recorder.Code != http.StatusOK && recorder.Code != http.StatusCreated {
		t.Fatalf("create entry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	status, body = renderPublic("/")
	if status != http.StatusOK || !strings.Contains(body, `href="/product/new-knit"`) {
		t.Fatalf("new entry should appear in dynamic list (status=%d):\n%s", status, body)
	}

	// 删除产品后，首页动态列表自动移除。
	deletePath := "/api/sitecreator/cms/content/entry?project=example&route=" + url.QueryEscape("/product/new-knit")
	recorder = httptest.NewRecorder()
	registrar.routes["DELETE /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodDelete, "http://example.test"+deletePath, adminCookie, "http://example.test", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("delete entry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	_, body = renderPublic("/")
	if strings.Contains(body, "/product/new-knit") {
		t.Fatalf("deleted entry should disappear from dynamic list:\n%s", body)
	}

	// 取消绑定后模板恢复静态内容，不再带标记或动态区块。
	unbindPath := "/api/sitecreator/cms/content/collection-blocks?project=example&route=%2F&key=products-1&base_version=" + strconvVersion(pageVersion())
	recorder = httptest.NewRecorder()
	registrar.routes["DELETE /api/sitecreator/cms/content/collection-blocks"].ServeHTTP(recorder, newRequest(http.MethodDelete, "http://example.test"+unbindPath, adminCookie, "http://example.test", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("unbind status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	templateAfterUnbind, err := os.ReadFile(homeTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(templateAfterUnbind), "CMS:collection") || !strings.Contains(string(templateAfterUnbind), `<a class="card" href="/product/waffle-knit">`) {
		t.Fatalf("template should be restored to static content: %s", templateAfterUnbind)
	}
	_, body = renderPublic("/")
	if strings.Contains(body, "data-site-collection") {
		t.Fatalf("unbound page should not render dynamic block:\n%s", body)
	}
}

func strconvVersion(version int64) string {
	encoded, _ := json.Marshal(version)
	return string(encoded)
}
