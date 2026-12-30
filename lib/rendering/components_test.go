package rendering

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iotames/sitecreator/lib/analysis"
)

func TestBuiltinComponentsRenderCompositionSafely(t *testing.T) {
	registry, err := NewBuiltinComponentRegistry()
	if err != nil {
		t.Fatal(err)
	}
	catalog := registry.Catalog()
	if len(catalog.Components) < 7 || len(catalog.Sections) < 3 {
		t.Fatalf("builtin catalog incomplete: %#v", catalog)
	}
	composition := PageComposition{PageKey: "home", Sections: []SectionNode{
		{
			Key: "hero-section", ComponentKey: "hero", ComponentVersion: "1.1.0",
			Props: json.RawMessage(`{"eyebrow":"Season","heading":"<script>alert(1)</script>","theme":"dark"}`),
			Slots: map[string][]SectionNode{"content": {{
				Key: "page-section", ComponentKey: "button", ComponentVersion: "1.0.0",
				Props: json.RawMessage(`{"label":"View","href":"javascript:alert(1)"}`),
			}}},
		},
		{
			Key: "content-section", ComponentKey: "cards", ComponentVersion: "1.0.0",
			Props: json.RawMessage(`{"heading":"Features","columns":2,"items":[{"title":"One","text":"Desc","href":"/one"}]}`),
		},
	}}
	html, err := registry.RenderComposition(composition)
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"sc-hero-dark", "Features", "sc-cards-2", `href="/one"`} {
		if !strings.Contains(html, needle) {
			t.Fatalf("composition output missing %q: %s", needle, html)
		}
	}
	if strings.Contains(strings.ToLower(html), "<script") || strings.Contains(html, "javascript:") {
		t.Fatalf("unordered props must be escaped and unsafe URLs rejected: %s", html)
	}
}

func TestRendererCompositionPageUsesSharedRegistryAndDesignTokens(t *testing.T) {
	registry, err := NewBuiltinComponentRegistry()
	if err != nil {
		t.Fatal(err)
	}
	siteDir := t.TempDir()
	writeJSONFile(t, filepath.Join(siteDir, "runtime-manifest.json"), Manifest{
		SchemaVersion: SchemaVersion, ProjectKey: "example", Name: "Example",
		Templates: map[string]string{}, ContentFiles: map[string]string{"site": "content/site.json", "pages": "content/pages.json"},
		Routes: []RouteRecord{{Path: "/", Template: "page", Title: "Example"}},
	})
	site := SiteContent{
		SchemaVersion: SchemaVersion, ProjectKey: "example", Name: "Example",
		DefaultLocale: LocaleEnglish, Locales: DefaultLocaleConfigs(),
		Navigation: []analysis.NavItem{{Text: "Products", URL: "/products", Region: "header", Internal: true}},
		DesignTokens: analysis.DesignTokens{Colors: []analysis.TokenValue{
			{Name: "primary", Value: "#2563eb"},
			{Name: "bad", Value: "red;}body{display:none"},
		}},
	}
	pages := []PageContent{{
		SchemaVersion: SchemaVersion, Route: "/", Template: "page", Title: "Structured",
		Composition: &PageComposition{PageKey: "home", Sections: []SectionNode{{
			Key: "hero-section", ComponentKey: "hero", ComponentVersion: "1.1.0",
			Props: json.RawMessage(`{"heading":"Structured Hero","theme":"light"}`),
		}}},
	}}
	renderer, err := LoadWithComponents(siteDir, site, pages, registry)
	if err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	if err := renderer.RenderRoute(&buffer, "/"); err != nil {
		t.Fatal(err)
	}
	output := buffer.String()
	for _, needle := range []string{"Structured Hero", "--sc-color-primary:#2563eb", `href="/products"`, `<title>Structured</title>`} {
		if !strings.Contains(output, needle) {
			t.Fatalf("composition page missing %q: %s", needle, output)
		}
	}
	if strings.Contains(output, "display:none") {
		t.Fatalf("unsafe design token value leaked into CSS: %s", output)
	}
}
