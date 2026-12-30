package cms

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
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

func writeEntriesSiteFixture(t *testing.T) string {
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
	mustWrite("templates/mirror/home.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title></head><body><h1>@@CMS:p:home:hero@@</h1><a href="/about-us">About</a></body></html>`)
	mustWrite("templates/mirror/about.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title></head><body><p>@@CMS:p:about:copy@@</p></body></html>`)
	mustWrite("templates/mirror/blog.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title></head><body>
<a href="/">Home</a><a href="/about-us">About</a><a href="/blog">Blog</a>
<a href="/article-one">@@CMS:p:blog:post-one@@</a>
<a href="/product-category/rib-knit">@@CMS:p:blog:cat-one@@</a></body></html>`)
	mustWrite("templates/mirror/article-one.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title></head><body><h1>@@CMS:title@@</h1><p>@@CMS:p:article-one:body@@</p></body></html>`)
	mustWrite("templates/mirror/product-waffle-knit.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title><meta name="description" content="@@CMS:description@@"></head><body>
<h1>@@CMS:title@@</h1><span class="name">@@CMS:p:product-waffle-knit:name@@</span>
<table><tr><th>@@CMS:p:product-waffle-knit:th-comp@@</th><td>@@CMS:p:product-waffle-knit:td-comp@@</td></tr>
<tr><th>@@CMS:p:product-waffle-knit:th-weight@@</th><td>@@CMS:p:product-waffle-knit:td-weight@@</td></tr></table>
<p>@@CMS:p:product-waffle-knit:desc@@</p></body></html>`)
	mustWrite("templates/mirror/product-rib-knit.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title></head><body>
<h1>@@CMS:title@@</h1><span class="name">@@CMS:p:product-rib-knit:name@@</span>
<table><tr><th>@@CMS:p:product-rib-knit:th-comp@@</th><td>@@CMS:p:product-rib-knit:td-comp@@</td></tr></table>
<p>@@CMS:p:product-rib-knit:desc@@</p></body></html>`)
	mustWrite("templates/mirror/product-category-rib.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title></head><body><h1>@@CMS:title@@</h1><span>@@CMS:p:product-category-rib-knit:name@@</span><p>@@CMS:p:product-category-rib-knit:count@@</p></body></html>`)

	site := rendering.SiteContent{
		SchemaVersion: rendering.SchemaVersion,
		ProjectKey:    "example",
		Name:          "Example",
		DefaultLocale: rendering.LocaleEnglish,
		Locales:       rendering.DefaultLocaleConfigs(),
		MirrorBlocks:  []rendering.TextBlock{{Key: "g:about", Label: "A · About", Value: "Global About"}},
		Navigation: []analysis.NavItem{
			{Text: "Home", URL: "/", Region: "header", Internal: true},
			{Text: "About", URL: "/about-us", Region: "header", Internal: true},
			{Text: "Blog", URL: "/blog", Region: "header", Internal: true},
		},
	}
	productWaffle := rendering.PageContent{
		SchemaVersion: rendering.SchemaVersion, Route: "/product/waffle-knit", Template: "mirror-product-waffle-knit",
		Title: "Waffle Knit – Example", Mirror: &rendering.MirrorPage{Template: "mirror-product-waffle-knit", TextBlocks: []rendering.TextBlock{
			{Key: "p:product-waffle-knit:name", Label: "SPAN · Waffle Knit", Value: "Waffle Knit"},
			{Key: "p:product-waffle-knit:th-comp", Label: "TH · Composition", Value: "Composition"},
			{Key: "p:product-waffle-knit:td-comp", Label: "TD · 96% Polyester", Value: "96% Polyester", Translations: map[string]string{rendering.LocaleChinese: "96% Polyester"}},
			{Key: "p:product-waffle-knit:th-weight", Label: "TH · Weight", Value: "Weight"},
			{Key: "p:product-waffle-knit:td-weight", Label: "TD · 270 g/m²", Value: "270 g/m²"},
			{Key: "p:product-waffle-knit:desc", Label: "P · Soft fabric", Value: "Soft fabric"},
		}},
	}
	productWaffle.Mirror.TextBlocks[0].Translations = nil
	productRib := rendering.PageContent{
		SchemaVersion: rendering.SchemaVersion, Route: "/product/rib-knit", Template: "mirror-product-rib-knit",
		Title: "Rib Knit – Example", Mirror: &rendering.MirrorPage{Template: "mirror-product-rib-knit", TextBlocks: []rendering.TextBlock{
			{Key: "p:product-rib-knit:name", Label: "SPAN · Rib Knit", Value: "Rib Knit"},
			{Key: "p:product-rib-knit:th-comp", Label: "TH · Composition", Value: "Composition"},
			{Key: "p:product-rib-knit:td-comp", Label: "TD · 100% Cotton", Value: "100% Cotton"},
			{Key: "p:product-rib-knit:desc", Label: "P · Rib detail", Value: "Rib detail"},
		}},
	}
	pages := []rendering.PageContent{
		{SchemaVersion: rendering.SchemaVersion, Route: "/", Template: "mirror-home", Title: "Example Home", Mirror: &rendering.MirrorPage{Template: "mirror-home", TextBlocks: []rendering.TextBlock{{Key: "p:home:hero", Label: "H1 · Hero", Value: "Original Hero"}}}},
		{SchemaVersion: rendering.SchemaVersion, Route: "/about-us", Template: "mirror-about", Title: "About – Example", Mirror: &rendering.MirrorPage{Template: "mirror-about", TextBlocks: []rendering.TextBlock{{Key: "p:about:copy", Label: "P · Copy", Value: "About copy"}}}},
		{SchemaVersion: rendering.SchemaVersion, Route: "/blog", Template: "mirror-blog", Title: "Blog – Example", Mirror: &rendering.MirrorPage{Template: "mirror-blog", TextBlocks: []rendering.TextBlock{{Key: "p:blog:post-one", Label: "A · Post", Value: "Article One"}, {Key: "p:blog:cat-one", Label: "A · Category", Value: "Rib Knit"}}}},
		{SchemaVersion: rendering.SchemaVersion, Route: "/article-one", Template: "mirror-article-one", Title: "Article One – Example", Description: "Article summary", Mirror: &rendering.MirrorPage{Template: "mirror-article-one", TextBlocks: []rendering.TextBlock{{Key: "p:article-one:body", Label: "P · Body", Value: "Original article body"}}}},
		productWaffle, productRib,
		{SchemaVersion: rendering.SchemaVersion, Route: "/product-category/rib-knit", Template: "mirror-product-category-rib", Title: "Rib Knit – Example", Mirror: &rendering.MirrorPage{Template: "mirror-product-category-rib", TextBlocks: []rendering.TextBlock{
			{Key: "p:product-category-rib-knit:name", Label: "SPAN · Rib Knit", Value: "Rib Knit"},
			{Key: "p:product-category-rib-knit:count", Label: "P · Showing all 2 results", Value: "Showing all 2 results"},
		}}},
	}
	manifest := rendering.Manifest{
		SchemaVersion: rendering.SchemaVersion, ProjectKey: "example", Name: "Example", Templates: map[string]string{},
		ContentFiles: map[string]string{"site": "content/site.json", "pages": "content/pages.json"},
		MirrorTemplates: map[string]string{
			"mirror-home": "templates/mirror/home.html", "mirror-about": "templates/mirror/about.html",
			"mirror-blog": "templates/mirror/blog.html", "mirror-article-one": "templates/mirror/article-one.html",
			"mirror-product-waffle-knit": "templates/mirror/product-waffle-knit.html", "mirror-product-rib-knit": "templates/mirror/product-rib-knit.html",
			"mirror-product-category-rib": "templates/mirror/product-category-rib.html",
		},
		Routes: []rendering.RouteRecord{
			{Path: "/", Template: "mirror-home", Title: "Example Home"},
			{Path: "/about-us", Template: "mirror-about", Title: "About – Example"},
			{Path: "/blog", Template: "mirror-blog", Title: "Blog – Example"},
			{Path: "/article-one", Template: "mirror-article-one", Title: "Article One – Example"},
			{Path: "/product/waffle-knit", Template: "mirror-product-waffle-knit", Title: "Waffle Knit – Example"},
			{Path: "/product/rib-knit", Template: "mirror-product-rib-knit", Title: "Rib Knit – Example"},
			{Path: "/product-category/rib-knit", Template: "mirror-product-category-rib", Title: "Rib Knit – Example"},
		},
	}
	for relative, value := range map[string]any{
		"runtime-manifest.json": manifest, "content/site.json": site, "content/pages.json": pages,
	} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		mustWrite(relative, string(encoded))
	}
	return root
}

func decodeData(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v body=%s", err, recorder.Body.String())
	}
	return payload.Data
}

func TestContentEntriesCRUDAndPublicSync(t *testing.T) {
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
	renderPublic := func(path string) (int, string) {
		recorder := httptest.NewRecorder()
		public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test"+path, nil))
		return recorder.Code, recorder.Body.String()
	}

	// 页面列表带集合归属，可视化装修据此提供“结构化内容”跳转。
	recorder := httptest.NewRecorder()
	registrar.routes["GET /api/sitecreator/cms/pages"].ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/pages?project=example", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("list pages status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	pagesData := decodeData(t, recorder)
	collectionsByRoute := map[string]string{}
	for _, raw := range pagesData["items"].([]any) {
		item := raw.(map[string]any)
		collectionsByRoute[item["route"].(string)] = item["collection"].(string)
	}
	if collectionsByRoute["/product/waffle-knit"] != "products" || collectionsByRoute["/article-one"] != "articles" || collectionsByRoute["/about-us"] != "pages" || collectionsByRoute["/product-category/rib-knit"] != "product-categories" {
		t.Fatalf("unexpected collection mapping: %v", collectionsByRoute)
	}

	// 列表支持按集合与关键词检索。
	recorder = httptest.NewRecorder()
	registrar.routes["GET /api/sitecreator/cms/content/entries"].ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/content/entries?project=example&collection=products&q=waffle", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("list entries status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	listData := decodeData(t, recorder)
	if int(listData["total"].(float64)) != 1 {
		t.Fatalf("expected 1 waffle entry, got %s", recorder.Body.String())
	}

	// 条目详情返回结构化字段。
	recorder = httptest.NewRecorder()
	registrar.routes["GET /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/content/entry?project=example&route=%2Fproduct%2Fwaffle-knit", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("get entry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	entryData := decodeData(t, recorder)
	entryItem := entryData["item"].(map[string]any)
	fields := map[string]string{}
	for _, raw := range entryItem["fields"].([]any) {
		field := raw.(map[string]any)
		fields[field["key"].(string)] = field["value"].(string)
	}
	if fields["p:product-waffle-knit:name"] != "Waffle Knit" || fields["p:product-waffle-knit:td-comp"] != "96% Polyester" || fields["p:product-waffle-knit:td-weight"] != "270 g/m²" {
		t.Fatalf("unexpected product fields: %v", fields)
	}
	version := int64(entryItem["version"].(float64))

	// 结构化更新写入同一页面记录，并同步公开站点默认语言与中文回退。
	updateBody, _ := json.Marshal(map[string]any{
		"base_version": version,
		"title":        "Waffle Knit Updated – Example",
		"description":  "Updated summary",
		"fields": map[string]string{
			"p:product-waffle-knit:name":      "Waffle Knit Updated",
			"p:product-waffle-knit:td-comp":   "100% Cotton",
			"p:product-waffle-knit:td-weight": "300 g/m²",
		},
	})
	updateURL := "http://example.test/api/sitecreator/cms/content/entry?project=example&route=%2Fproduct%2Fwaffle-knit"
	recorder = httptest.NewRecorder()
	registrar.routes["PUT /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodPut, updateURL, adminCookie, "http://example.test", updateBody))
	if recorder.Code != http.StatusOK {
		t.Fatalf("update entry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if code, body := renderPublic("/product/waffle-knit"); code != http.StatusOK || !strings.Contains(body, "100% Cotton") || !strings.Contains(body, "300 g/m²") || !strings.Contains(body, "Waffle Knit Updated – Example") || !strings.Contains(body, "Updated summary") {
		t.Fatalf("public product not synced: status=%d body=%s", code, body)
	}
	if code, body := renderPublic("/zh/product/waffle-knit"); code != http.StatusOK || !strings.Contains(body, "100% Cotton") {
		t.Fatalf("localized public product not synced: status=%d body=%s", code, body)
	}

	// 旧版本重复提交返回 409。
	recorder = httptest.NewRecorder()
	registrar.routes["PUT /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodPut, updateURL, adminCookie, "http://example.test", updateBody))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("stale update status=%d want 409 body=%s", recorder.Code, recorder.Body.String())
	}

	// 未知字段与越权字段被拒绝。
	badBody, _ := json.Marshal(map[string]any{"base_version": version + 1, "title": "X", "fields": map[string]string{"p:unknown:key": "x"}})
	recorder = httptest.NewRecorder()
	registrar.routes["PUT /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodPut, updateURL, adminCookie, "http://example.test", badBody))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field status=%d want 422 body=%s", recorder.Code, recorder.Body.String())
	}

	// 新建条目：克隆同集合模板、写入清单与页面记录，公开站点可访问。
	createBody, _ := json.Marshal(map[string]any{"collection": "products", "title": "New Knit", "slug": "new-knit"})
	recorder = httptest.NewRecorder()
	registrar.routes["POST /api/sitecreator/cms/content/entries"].ServeHTTP(recorder, newRequest(http.MethodPost, "http://example.test/api/sitecreator/cms/content/entries?project=example", adminCookie, "http://example.test", createBody))
	if recorder.Code != http.StatusOK {
		t.Fatalf("create entry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	createdData := decodeData(t, recorder)
	createdItem := createdData["item"].(map[string]any)
	if createdItem["route"] != "/product/new-knit" || createdItem["created"] != true {
		t.Fatalf("unexpected created entry: %v", createdItem)
	}
	createdFields := map[string]string{}
	for _, raw := range createdItem["fields"].([]any) {
		field := raw.(map[string]any)
		createdFields[field["key"].(string)] = field["value"].(string)
	}
	if createdFields["p:product-new-knit:name"] != "New Knit" || createdFields["p:product-new-knit:td-comp"] != "100% Cotton" {
		t.Fatalf("cloned fields mismatch: %v", createdFields)
	}
	if code, body := renderPublic("/product/new-knit"); code != http.StatusOK || !strings.Contains(body, "New Knit") || !strings.Contains(body, "100% Cotton") {
		t.Fatalf("new entry public page not rendered: status=%d body=%s", code, body)
	}
	if _, err := os.Stat(filepath.Join(siteDir, "templates", "mirror", "product-new-knit.html")); err != nil {
		t.Fatalf("cloned template missing: %v", err)
	}

	// 重复 slug 创建被拒绝。
	recorder = httptest.NewRecorder()
	registrar.routes["POST /api/sitecreator/cms/content/entries"].ServeHTTP(recorder, newRequest(http.MethodPost, "http://example.test/api/sitecreator/cms/content/entries?project=example", adminCookie, "http://example.test", createBody))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate slug status=%d want 422 body=%s", recorder.Code, recorder.Body.String())
	}

	// 单页不可删除；产品、产品分类、文章等结构化条目可删除，并同步下线公开页面。
	recorder = httptest.NewRecorder()
	registrar.routes["GET /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/content/entry?project=example&route=%2Fabout-us", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("get page entry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if pageItem := decodeData(t, recorder)["item"].(map[string]any); pageItem["deletable"] != false || pageItem["delete_block_reason"] == nil {
		t.Fatalf("single page should be protected from deletion: %v", pageItem)
	}
	recorder = httptest.NewRecorder()
	registrar.routes["DELETE /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodDelete, "http://example.test/api/sitecreator/cms/content/entry?project=example&route=%2Fabout-us", adminCookie, "http://example.test", nil))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("delete single page status=%d want 422 body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	registrar.routes["GET /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/content/entry?project=example&route=%2Fproduct%2Fwaffle-knit", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("get product entry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if productItem := decodeData(t, recorder)["item"].(map[string]any); productItem["deletable"] != true {
		t.Fatalf("product entry should be deletable: %v", productItem)
	}
	recorder = httptest.NewRecorder()
	registrar.routes["DELETE /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodDelete, "http://example.test/api/sitecreator/cms/content/entry?project=example&route=%2Fproduct%2Fwaffle-knit", adminCookie, "http://example.test", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("delete original product status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if code, _ := renderPublic("/product/waffle-knit"); code != http.StatusNotFound {
		t.Fatalf("deleted original product still rendered: status=%d", code)
	}
	if _, err := os.Stat(filepath.Join(siteDir, "templates", "mirror", "product-waffle-knit.html")); !os.IsNotExist(err) {
		t.Fatalf("original product template not removed: %v", err)
	}
	recorder = httptest.NewRecorder()
	registrar.routes["DELETE /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodDelete, "http://example.test/api/sitecreator/cms/content/entry?project=example&route=%2Fproduct%2Fnew-knit", adminCookie, "http://example.test", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("delete created status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if code, _ := renderPublic("/product/new-knit"); code != http.StatusNotFound {
		t.Fatalf("deleted entry still rendered: status=%d", code)
	}
	if _, err := os.Stat(filepath.Join(siteDir, "templates", "mirror", "product-new-knit.html")); !os.IsNotExist(err) {
		t.Fatalf("cloned template not removed: %v", err)
	}
	manifestRaw, err := os.ReadFile(filepath.Join(siteDir, "runtime-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(manifestRaw), "/product/new-knit") || strings.Contains(string(manifestRaw), "/product/waffle-knit") {
		t.Fatalf("deleted routes still present in manifest: %s", manifestRaw)
	}
}

func TestDeleteEntryBlockedByNavigation(t *testing.T) {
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
	sitePath := filepath.Join(siteDir, "content", "site.json")
	raw, err := os.ReadFile(sitePath)
	if err != nil {
		t.Fatal(err)
	}
	var site rendering.SiteContent
	if err := json.Unmarshal(raw, &site); err != nil {
		t.Fatal(err)
	}
	site.Navigation = append(site.Navigation, analysis.NavItem{Text: "Rib Knit", URL: "/product-category/rib-knit", Region: "footer", Internal: true})
	encoded, err := json.Marshal(site)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sitePath, encoded, 0o644); err != nil {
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
	recorder := httptest.NewRecorder()
	registrar.routes["DELETE /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodDelete, "http://example.test/api/sitecreator/cms/content/entry?project=example&route=%2Fproduct-category%2Frib-knit", adminCookie, "http://example.test", nil))
	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), "导航") {
		t.Fatalf("delete nav-referenced entry status=%d want 422 body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	registrar.routes["GET /api/sitecreator/cms/content/entry"].ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/content/entry?project=example&route=%2Fproduct-category%2Frib-knit", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("get nav entry status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	item := decodeData(t, recorder)["item"].(map[string]any)
	if item["deletable"] != false || !strings.Contains(item["delete_block_reason"].(string), "导航") {
		t.Fatalf("nav-referenced entry should not be deletable: %v", item)
	}
}

func TestAssetListSearchFilterAndPagination(t *testing.T) {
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
	siteDir := writeAssetSiteFixture(t)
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
	upload := registrar.routes["POST /api/sitecreator/cms/assets"]
	for index, name := range []string{"alpha-cover.png", "beta-detail.png", "gamma-cover.png"} {
		recorder := httptest.NewRecorder()
		upload.ServeHTTP(recorder, multipartUploadRequest(t, "http://example.test/api/sitecreator/cms/assets?project=example", adminCookie, "http://example.test", "file", name, variantPNG(t, uint8((index+1)*50), 90, 150)))
		if recorder.Code != http.StatusOK {
			t.Fatalf("upload %s status=%d body=%s", name, recorder.Code, recorder.Body.String())
		}
	}
	listRoute := registrar.routes["GET /api/sitecreator/cms/assets"]
	query := func(raw string) map[string]any {
		t.Helper()
		recorder := httptest.NewRecorder()
		listRoute.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/assets?project=example&"+raw, adminCookie, "", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("list assets %q status=%d body=%s", raw, recorder.Code, recorder.Body.String())
		}
		return decodeData(t, recorder)
	}
	keyword := query("q=cover&page_size=1&page=1")
	if int(keyword["total"].(float64)) != 2 || len(keyword["items"].([]any)) != 1 {
		t.Fatalf("keyword pagination mismatch: %v", keyword)
	}
	second := query("q=cover&page_size=1&page=2")
	if len(second["items"].([]any)) != 1 {
		t.Fatalf("second page mismatch: %v", second)
	}
	unused := query("usage=unused&sort=name&page_size=10")
	items := unused["items"].([]any)
	if len(items) != 3 || items[0].(map[string]any)["filename"] != "alpha-cover.png" {
		t.Fatalf("unused sort mismatch: %v", unused)
	}
	all := query("")
	if int(all["total"].(float64)) != 3 || len(all["items"].([]any)) != 3 {
		t.Fatalf("full list compatibility mismatch: %v", all)
	}
}

func variantPNG(t *testing.T, red, green, blue uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.RGBA{R: red, G: green, B: blue, A: 255})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
