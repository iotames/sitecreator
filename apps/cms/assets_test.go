package cms

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/lib/rendering"
)

func writeAssetSiteFixture(t *testing.T) string {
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
	mustWrite("templates/mirror/home.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title><link rel="icon" href="data:,"></head><body>
<header><img src="/static/source/aa/logo.svg" srcset="/static/source/aa/logo-2x.svg 2x" class="site-logo" alt="Site logo"></header>
<main><h1>@@CMS:g:about@@</h1><img src="/static/source/bb/hero.jpg" srcset="/static/source/bb/hero-800.jpg 800w" alt="Hero"></main></body></html>`)
	mustWrite("templates/mirror/about.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title><link rel="icon" href="data:,"></head><body>
<img src="/static/source/aa/logo.svg" alt="Site logo"></body></html>`)
	site := rendering.SiteContent{
		SchemaVersion: rendering.SchemaVersion,
		ProjectKey:    "example",
		Name:          "Example",
		DefaultLocale: rendering.LocaleEnglish,
		Locales:       rendering.DefaultLocaleConfigs(),
		MirrorBlocks:  []rendering.TextBlock{{Key: "g:about", Value: "Global About"}},
	}
	pages := []rendering.PageContent{
		{SchemaVersion: rendering.SchemaVersion, Route: "/", Template: "mirror-home", Title: "Home", Mirror: &rendering.MirrorPage{Template: "mirror-home", TextBlocks: []rendering.TextBlock{}}},
		{SchemaVersion: rendering.SchemaVersion, Route: "/about", Template: "mirror-about", Title: "About", Mirror: &rendering.MirrorPage{Template: "mirror-about", TextBlocks: []rendering.TextBlock{}}},
	}
	manifest := rendering.Manifest{
		SchemaVersion:   rendering.SchemaVersion,
		ProjectKey:      "example",
		Name:            "Example",
		Templates:       map[string]string{},
		ContentFiles:    map[string]string{"site": "content/site.json", "pages": "content/pages.json"},
		MirrorTemplates: map[string]string{"mirror-home": "templates/mirror/home.html", "mirror-about": "templates/mirror/about.html"},
		Routes: []rendering.RouteRecord{
			{Path: "/", Template: "mirror-home", Title: "Home"},
			{Path: "/about", Template: "mirror-about", Title: "About"},
		},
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

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.RGBA{R: 30, G: 120, B: 200, A: 255})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func multipartUploadRequest(t *testing.T, target, cookie, origin, field, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, target, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("X-Requested-With", "fetch")
	request.Header.Set("Origin", origin)
	request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	return request
}

func TestAssetUploadSlotBindingAndDeleteGuard(t *testing.T) {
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
	public := &publicSiteHandler{module: m}

	// 槽位清单：品牌 Logo / Favicon 与普通图片槽位都可识别。
	slotsRoute := registrar.routes["GET /api/sitecreator/cms/asset-slots"]
	recorder := httptest.NewRecorder()
	slotsRoute.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/asset-slots?project=example", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("asset-slots status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var slotsResponse struct {
		Data struct {
			Items []slotPayload `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &slotsResponse); err != nil {
		t.Fatal(err)
	}
	keys := map[string]slotPayload{}
	for _, item := range slotsResponse.Data.Items {
		keys[item.Key] = item
	}
	if logo, ok := keys[rendering.BrandSlotLogo]; !ok || logo.PageCount != 2 || logo.Uses != 2 {
		t.Fatalf("brand logo slot mismatch: %+v", keys)
	}
	if _, ok := keys[rendering.BrandSlotFavicon]; !ok {
		t.Fatalf("brand favicon slot missing: %+v", keys)
	}
	if hero, ok := keys["/static/source/bb/hero.jpg"]; !ok || hero.PageCount != 1 {
		t.Fatalf("hero slot mismatch: %+v", keys)
	}

	// 上传 PNG：首次创建，重复上传复用；SVG 被拒绝。
	uploadRoute := registrar.routes["POST /api/sitecreator/cms/assets"]
	uploadURL := "http://example.test/api/sitecreator/cms/assets?project=example"
	pngData := tinyPNG(t)
	recorder = httptest.NewRecorder()
	uploadRoute.ServeHTTP(recorder, multipartUploadRequest(t, uploadURL, adminCookie, "http://example.test", "file", "brand-logo.png", pngData))
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var uploadResponse struct {
		Data struct {
			Item    map[string]any `json:"item"`
			Created bool           `json:"created"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &uploadResponse); err != nil {
		t.Fatal(err)
	}
	assetID := int64(uploadResponse.Data.Item["id"].(float64))
	assetURL := uploadResponse.Data.Item["url"].(string)
	if !uploadResponse.Data.Created || assetID <= 0 || !strings.HasPrefix(assetURL, "/static/uploads/") {
		t.Fatalf("upload response mismatch: %s", recorder.Body.String())
	}
	if width := uploadResponse.Data.Item["width"].(float64); width != 3 {
		t.Fatalf("upload should record image width 3, got %v", width)
	}
	recorder = httptest.NewRecorder()
	uploadRoute.ServeHTTP(recorder, multipartUploadRequest(t, uploadURL, adminCookie, "http://example.test", "file", "brand-logo-copy.png", pngData))
	if recorder.Code != http.StatusOK {
		t.Fatalf("duplicate upload status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &uploadResponse); err != nil {
		t.Fatal(err)
	}
	if uploadResponse.Data.Created || int64(uploadResponse.Data.Item["id"].(float64)) != assetID {
		t.Fatalf("duplicate upload should reuse asset: %s", recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	uploadRoute.ServeHTTP(recorder, multipartUploadRequest(t, uploadURL, adminCookie, "http://example.test", "file", "evil.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("svg upload should be rejected, status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	// 绑定品牌 Logo：站点版本递增，公开站点全部页面换图且移除旧 srcset。
	setSlotRoute := registrar.routes["PUT /api/sitecreator/cms/asset-slots"]
	body, _ := json.Marshal(map[string]any{"slot_key": rendering.BrandSlotLogo, "asset_id": assetID})
	recorder = httptest.NewRecorder()
	setSlotRoute.ServeHTTP(recorder, newRequest(http.MethodPut, "http://example.test/api/sitecreator/cms/asset-slots?project=example", adminCookie, "http://example.test", body))
	if recorder.Code != http.StatusOK {
		t.Fatalf("set slot status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var setSlotResponse struct {
		Data struct {
			Item struct {
				Version  int64                 `json:"version"`
				Document rendering.SiteContent `json:"document"`
			} `json:"item"`
			Slots []slotPayload `json:"slots"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &setSlotResponse); err != nil {
		t.Fatal(err)
	}
	if setSlotResponse.Data.Item.Version != 2 || setSlotResponse.Data.Item.Document.AssetSlots[rendering.BrandSlotLogo] != assetURL {
		t.Fatalf("slot binding did not bump site version: %s", recorder.Body.String())
	}
	render := func(path string) string {
		rec := httptest.NewRecorder()
		public.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.test"+path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("public %s status=%d", path, rec.Code)
		}
		return rec.Body.String()
	}
	for _, path := range []string{"/", "/about"} {
		html := render(path)
		if !strings.Contains(html, `src="`+assetURL+`"`) {
			t.Fatalf("public %s should use uploaded logo: %s", path, html)
		}
		if strings.Contains(html, "/static/source/aa/logo.svg") || strings.Contains(html, "logo-2x.svg") {
			t.Fatalf("public %s should replace logo and drop stale srcset: %s", path, html)
		}
	}

	// 被引用素材不可删除；解绑后可删除且清理文件。
	deleteRoute := registrar.routes["DELETE /api/sitecreator/cms/assets/{id}"]
	var deleteHandler http.Handler = deleteRoute
	recordDelete := func(id string) *httptest.ResponseRecorder {
		req := newRequest(http.MethodDelete, "http://example.test/api/sitecreator/cms/assets/"+id+"?project=example", adminCookie, "http://example.test", nil)
		req.SetPathValue("id", id)
		rec := httptest.NewRecorder()
		deleteHandler.ServeHTTP(rec, req)
		return rec
	}
	if rec := recordDelete("1"); rec.Code != http.StatusConflict {
		t.Fatalf("delete referenced asset status=%d body=%s", rec.Code, rec.Body.String())
	}
	clearBody, _ := json.Marshal(map[string]any{"slot_key": rendering.BrandSlotLogo, "asset_id": 0})
	recorder = httptest.NewRecorder()
	setSlotRoute.ServeHTTP(recorder, newRequest(http.MethodPut, "http://example.test/api/sitecreator/cms/asset-slots?project=example", adminCookie, "http://example.test", clearBody))
	if recorder.Code != http.StatusOK {
		t.Fatalf("clear slot status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(render("/"), assetURL) {
		t.Fatalf("clearing slot should restore original logo: %s", render("/"))
	}
	if rec := recordDelete("1"); rec.Code != http.StatusOK {
		t.Fatalf("delete unused asset status=%d body=%s", rec.Code, rec.Body.String())
	}
	filePath := filepath.Join(siteDir, "static", "uploads", filepath.Base(assetURL))
	if _, err := os.Stat(filePath); !os.IsNotExist(err) {
		t.Fatalf("asset file should be removed after delete, stat err=%v", err)
	}

	// 旧入口 302 到单一工作台。
	redirectRoute := registrar.routes["GET /sitecreator/cms/visual"]
	recorder = httptest.NewRecorder()
	redirectRoute.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test/sitecreator/cms/visual", nil))
	if recorder.Code != http.StatusFound || recorder.Header().Get("Location") != "/sitecreator/cms?tab=pages&view=visual" {
		t.Fatalf("legacy visual redirect mismatch: status=%d location=%q", recorder.Code, recorder.Header().Get("Location"))
	}
}
