package analysis

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/capture"
)

func TestRunAnalyzesCaptureAndBuildsBlueprint(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "raw/pages/home.html", `<!doctype html><html><head><title>Example Home</title><style>:root{--brand:#123456}</style></head><body>
<header><nav><a href="/products/">Products</a></nav></header>
<main>
<section id="hero"><h1>Build Better Experiences</h1><p>Hero copy</p><a class="btn" href="/contact-us/">Contact</a></section>
<section id="collections"><h2>Collections</h2><div class="grid">
<article class="card"><img src="/img/a.jpg" alt="Alpha"><h3>Alpha</h3><p>Alpha summary</p><a href="/product/alpha/">View</a><dl><dt>Weight</dt><dd>200 gsm</dd></dl></article>
<article class="card"><img src="/img/b.jpg" alt="Beta"><h3>Beta</h3><p>Beta summary</p><a href="/product/beta/">View</a><dl><dt>Weight</dt><dd>180 gsm</dd></dl></article>
</div></section>
</main><footer><a href="/privacy/">Privacy</a></footer></body></html>`)
	writeFixture(t, root, "raw/pages/category.html", `<!doctype html><html><head><title>Rib Fabrics</title></head><body><main>
<section><h1>Rib Fabrics</h1><div class="grid">
<article class="card"><h3>Alpha</h3><p>Alpha summary</p><a href="/product/alpha/">View</a></article>
<article class="card"><h3>Beta</h3><p>Beta summary</p><a href="/product/beta/">View</a></article>
</div></section></main></body></html>`)
	writeFixture(t, root, "raw/pages/product.html", `<!doctype html><html><head><title>Alpha Product</title></head><body><main>
<section class="details"><h2>Alpha Product</h2><p>Product overview for Alpha.</p>
<h2>Specifications</h2><table><tbody><tr><th>Weight</th><td>200 gsm</td></tr><tr><th>Width</th><td>150 cm</td></tr></tbody></table>
<h2>Frequently Asked Questions</h2><h3>Is it available?</h3><p>Yes, subject to stock confirmation.</p>
<h2>Related Products</h2><div class="grid">
<article class="card"><h3>Beta</h3><p>Beta summary</p><a href="/product/beta/">View</a></article>
<article class="card"><h3>Gamma</h3><p>Gamma summary</p><a href="/product/gamma/">View</a></article>
</div></section></main></body></html>`)
	writeFixture(t, root, "raw/pages/contact.html", `<!doctype html><html><head><title>Contact</title></head><body><main>
<h1>Contact Us</h1><p>Tell us what you need.</p>
<form action="/contact-us/" method="post"><label for="email">Email</label><input id="email" name="email" type="email" required><button type="submit">Send</button></form>
</main></body></html>`)
	writeFixture(t, root, "raw/assets/site.css", `:root{--brand:#123456;--font-body:"Inter",sans-serif}body{color:#fff;font-family:"Inter",Arial,sans-serif}@media (max-width: 768px){body{margin:0}}`)

	manifest := capture.Manifest{
		GeneratedAt: time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC),
		StartURL:    "https://example.com/",
		Mode:        "http",
		Pages: []capture.Page{
			{URL: "https://example.com/", FinalURL: "https://example.com/", Title: "Example Home", LocalPath: "raw/pages/home.html", Depth: 0},
			{URL: "https://example.com/product-category/rib/", FinalURL: "https://example.com/product-category/rib/", Title: "Rib Fabrics", LocalPath: "raw/pages/category.html", Depth: 1},
			{URL: "https://example.com/product/alpha/", FinalURL: "https://example.com/product/alpha/", Title: "Alpha Product", LocalPath: "raw/pages/product.html", Depth: 1},
			{URL: "https://example.com/contact-us/", FinalURL: "https://example.com/contact-us/", Title: "Contact", LocalPath: "raw/pages/contact.html", Depth: 1},
		},
		Assets: []capture.Asset{{URL: "https://example.com/site.css", Kind: "stylesheet", ContentType: "text/css", LocalPath: "raw/assets/site.css"}},
		Stats:  capture.Stats{PageCount: 4, AssetCount: 1},
	}
	manifestBody, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "manifest.json", string(manifestBody))

	result, err := Run(context.Background(), Options{CaptureDir: root, ProjectKey: "example-site", Name: "Example"})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(result.Report.Pages) != 4 {
		t.Fatalf("pages = %d, want 4", len(result.Report.Pages))
	}
	templates := make(map[string]string)
	for _, page := range result.Report.Pages {
		templates[page.FinalURL] = page.Template
	}
	if templates["https://example.com/"] != "home" || templates["https://example.com/product/alpha/"] != "catalog_item" || templates["https://example.com/contact-us/"] != "contact" || templates["https://example.com/product-category/rib/"] != "catalog_category" {
		t.Fatalf("unexpected templates: %#v", templates)
	}

	home := result.Report.Pages[0]
	if !hasSection(home.Sections, "hero") || !hasSection(home.Sections, "card_grid") {
		t.Fatalf("home section kinds = %#v", sectionKinds(home.Sections))
	}
	grid := findSection(home.Sections, "card_grid")
	if len(grid.Cards) != 2 || grid.Cards[0].Title != "Alpha" || len(grid.Cards[0].Meta) != 1 || grid.Cards[0].Meta[0].Label != "Weight" {
		t.Fatalf("unexpected home cards: %#v", grid.Cards)
	}
	product := result.Report.Pages[2]
	for _, kind := range []string{"rich_text", "spec_table", "faq", "card_grid"} {
		if !hasSection(product.Sections, kind) {
			t.Fatalf("product missing %s section, got %#v", kind, sectionKinds(product.Sections))
		}
	}
	faq := findSection(product.Sections, "faq")
	if len(faq.FAQs) != 1 || faq.FAQs[0].Question != "Is it available?" || faq.FAQs[0].Answer != "Yes, subject to stock confirmation." {
		t.Fatalf("unexpected faq: %#v", faq.FAQs)
	}
	contact := result.Report.Pages[3]
	if !hasSection(contact.Sections, "contact_form") || len(contact.Forms) != 1 || len(contact.Forms[0].Fields) != 1 {
		t.Fatalf("unexpected contact analysis: sections=%#v forms=%#v", sectionKinds(contact.Sections), contact.Forms)
	}
	field := contact.Forms[0].Fields[0]
	if field.Name != "email" || field.Label != "Email" || field.Type != "email" || !field.Required {
		t.Fatalf("unexpected form field: %#v", field)
	}
	if len(result.Report.Navigation) < 2 {
		t.Fatalf("navigation = %#v", result.Report.Navigation)
	}
	if len(result.Report.DesignTokens.CSSVariables) == 0 || len(result.Report.DesignTokens.FontFamilies) == 0 || len(result.Report.DesignTokens.Colors) == 0 || len(result.Report.DesignTokens.Breakpoints) == 0 {
		t.Fatalf("design tokens incomplete: %#v", result.Report.DesignTokens)
	}
	if len(result.Blueprint.Routes) != 4 || len(result.Blueprint.Forms) != 1 {
		t.Fatalf("blueprint routes=%d forms=%d", len(result.Blueprint.Routes), len(result.Blueprint.Forms))
	}
	for _, key := range []string{"site_settings", "page", "collection", "catalog_item", "form_definition", "faq"} {
		if !hasContentType(result.Blueprint.ContentTypes, key) {
			t.Fatalf("blueprint missing content type %s", key)
		}
	}
	if _, err := LoadReport(result.AnalysisPath); err != nil {
		t.Fatalf("LoadReport() error = %v", err)
	}
	if _, err := LoadBlueprint(result.BlueprintPath); err != nil {
		t.Fatalf("LoadBlueprint() error = %v", err)
	}
}

func TestSafeCapturePathRejectsTraversal(t *testing.T) {
	if _, err := safeCapturePath(t.TempDir(), "../outside.html"); err == nil {
		t.Fatal("expected traversal error")
	}
}

func writeFixture(t *testing.T, root, relative, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasSection(sections []Section, kind string) bool {
	return findSection(sections, kind).Kind == kind
}

func findSection(sections []Section, kind string) Section {
	for _, section := range sections {
		if section.Kind == kind {
			return section
		}
	}
	return Section{}
}

func sectionKinds(sections []Section) []string {
	kinds := make([]string, 0, len(sections))
	for _, section := range sections {
		kinds = append(kinds, section.Kind)
	}
	return kinds
}

func hasContentType(specs []ContentTypeSpec, key string) bool {
	for _, spec := range specs {
		if spec.Key == key {
			return true
		}
	}
	return false
}
