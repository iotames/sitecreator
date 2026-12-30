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

	"github.com/iotames/sitecreator/lib/rendering"
)

func TestCMSCompositionComponentsCatalogSaveRenderAndPreview(t *testing.T) {
	ctx := context.Background()
	database := newTestDatabase(t)
	adminCookie := newPreviewAdminCookie(t, database)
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

	componentsRoute := registrar.routes["GET /api/sitecreator/cms/components"]
	recorder := httptest.NewRecorder()
	componentsRoute.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/components", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated components status = %d, want 401", recorder.Code)
	}
	recorder = httptest.NewRecorder()
	componentsRoute.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/components", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("components status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var envelope struct {
		Data rendering.ComponentCatalog `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	catalog := envelope.Data
	if len(catalog.Components) < 7 || len(catalog.Sections) < 3 {
		t.Fatalf("unexpected catalog: %s", recorder.Body.String())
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
	document.Composition = &rendering.PageComposition{
		PageKey: "/",
		Sections: []rendering.SectionNode{{
			Key: "page-section", ComponentKey: "hero", ComponentVersion: "1.1.0",
			Props: json.RawMessage(`{"eyebrow":"New season","heading":"Composition Hero","subheading":"Structured runtime","theme":"dark"}`),
			Slots: map[string][]rendering.SectionNode{"content": {{
				Key: "page-section", ComponentKey: "button", ComponentVersion: "1.0.0",
				Props: json.RawMessage(`{"label":"Explore products","href":"/products"}`),
			}}},
		}},
	}
	body, err := json.Marshal(map[string]any{"base_version": pageResponse.Data.Version, "document": document})
	if err != nil {
		t.Fatal(err)
	}
	updateRoute := registrar.routes["PUT /api/sitecreator/cms/page"]
	updateURL := "http://example.test/api/sitecreator/cms/page?project=example&route=%2F"
	recorder = httptest.NewRecorder()
	updateRoute.ServeHTTP(recorder, newRequest(http.MethodPut, updateURL, adminCookie, "http://example.test", body))
	if recorder.Code != http.StatusOK {
		t.Fatalf("update composition status=%d body=%s", recorder.Code, recorder.Body.String())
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
		t.Fatalf("composition update response: %s", recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	pageRoute.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/cms/page?project=example&route=%2F", adminCookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("get page after composition status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"composition"`) || !strings.Contains(recorder.Body.String(), "Composition Hero") {
		t.Fatalf("composition was not persisted: %s", recorder.Body.String())
	}
	revisionRoute := registrar.routes["GET /api/sitecreator/cms/page/revision"]
	recorder = httptest.NewRecorder()
	revisionRoute.ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/page/revision?project=example&route=%2F&version=2", adminCookie, "", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "Composition Hero") {
		t.Fatalf("revision read status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	public := &publicSiteHandler{module: m}
	recorder = httptest.NewRecorder()
	public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test/", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("public composition status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	for _, needle := range []string{`data-component="hero"`, "Composition Hero", `data-slot="content"`, "Explore products", `href="/products"`} {
		if !strings.Contains(recorder.Body.String(), needle) {
			t.Fatalf("public composition missing %q: %s", needle, recorder.Body.String())
		}
	}
	staticPage, err := os.ReadFile(filepath.Join(siteDir, "dist", "index.html"))
	if err != nil {
		t.Fatalf("read static composition output: %v", err)
	}
	if !strings.Contains(string(staticPage), "Composition Hero") {
		t.Fatalf("static composition output mismatch: %s", staticPage)
	}

	previewRoute := registrar.routes["GET /api/sitecreator/cms/preview"]
	recorder = httptest.NewRecorder()
	previewRoute.ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/preview?project=example&route=%2F&locale=en-US", adminCookie, "", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "Composition Hero") {
		t.Fatalf("preview composition status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	document.Composition.Sections[0].ComponentKey = "missing-component"
	invalidBody, err := json.Marshal(map[string]any{"base_version": 2, "document": document})
	if err != nil {
		t.Fatal(err)
	}
	recorder = httptest.NewRecorder()
	updateRoute.ServeHTTP(recorder, newRequest(http.MethodPut, updateURL, adminCookie, "http://example.test", invalidBody))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid composition status=%d, want 422; body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "composition") {
		t.Fatalf("invalid composition error should name composition field: %s", recorder.Body.String())
	}
}
