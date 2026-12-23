package rendering

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/analysis"
	"github.com/iotames/sitecreator/lib/capture"
)

func TestGenerateAndRenderStaticSite(t *testing.T) {
	captureDir := t.TempDir()
	writeTestFile(t, captureDir, "raw/pages/home.html", `<!doctype html><html lang="en"><head><title>Example Home</title></head><body>
<header><nav><a href="https://example.com/product/alpha/">Products</a></nav></header>
<main><section id="hero"><h1>Example Studio</h1><p>Build a clear digital experience.</p><a class="btn" href="https://example.com/contact-us/">Contact</a></section>
<section id="featured"><h2>Featured</h2><div class="grid">
<article class="card"><img src="https://example.com/cover.jpg" alt="Alpha"><h3>Alpha</h3><p>Alpha summary</p><a href="https://example.com/product/alpha/">View</a></article>
<article class="card"><h3>Beta</h3><p>Beta summary</p><a href="https://example.com/product/beta/">View</a></article>
</div></section></main></body></html>`)
	writeTestFile(t, captureDir, "raw/pages/product.html", `<!doctype html><html lang="en"><head><title>Alpha</title></head><body><main>
<section><h2>Alpha</h2><p>Alpha overview.</p><h2>Specifications</h2><table><tbody><tr><th>Weight</th><td>200 gsm</td></tr></tbody></table></section></main></body></html>`)
	writeTestFile(t, captureDir, "raw/pages/contact.html", `<!doctype html><html lang="en"><head><title>Contact</title></head><body><main>
<h1>Contact Us</h1><form action="https://example.com/source-submit" method="post"><label for="email">Email</label><input id="email" name="email" type="email" required><button>Send</button></form></main></body></html>`)
	writeTestFile(t, captureDir, "raw/assets/css/site.css", `:root{--brand:#405040}body{color:#1f261f;font-family:Arial,sans-serif}`)
	writeTestFile(t, captureDir, "raw/assets/images/cover.jpg", "fixture-image-bytes")
	manifest := capture.Manifest{
		GeneratedAt: time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC), StartURL: "https://example.com/", Mode: "http",
		Pages: []capture.Page{
			{URL: "https://example.com/", FinalURL: "https://example.com/", Title: "Example Home", LocalPath: "raw/pages/home.html"},
			{URL: "https://example.com/product/alpha/", FinalURL: "https://example.com/product/alpha/", Title: "Alpha", LocalPath: "raw/pages/product.html"},
			{URL: "https://example.com/contact-us/", FinalURL: "https://example.com/contact-us/", Title: "Contact", LocalPath: "raw/pages/contact.html"},
		},
		Assets: []capture.Asset{
			{URL: "https://example.com/assets/site.css", Kind: "stylesheet", LocalPath: "raw/assets/css/site.css"},
			{URL: "https://example.com/cover.jpg", Kind: "image", LocalPath: "raw/assets/images/cover.jpg"},
		},
		Stats: capture.Stats{PageCount: 3, AssetCount: 2},
	}
	manifestBody, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, captureDir, "manifest.json", string(manifestBody))
	if _, err := analysis.Run(context.Background(), analysis.Options{CaptureDir: captureDir, ProjectKey: "example", Name: "Example"}); err != nil {
		t.Fatalf("analysis.Run: %v", err)
	}
	siteDir := filepath.Join(t.TempDir(), "site")
	generated, err := Generate(context.Background(), Options{CaptureDir: captureDir, OutputDir: siteDir, RenderPreview: true})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(generated.Routes) != 3 {
		t.Fatalf("routes = %d, want 3", len(generated.Routes))
	}
	for _, relative := range []string{
		"runtime-manifest.json", "content/site.json", "content/pages.json", "content/catalog_items.json",
		"templates/_partials.html", "templates/home.html", "static/css/site.css", "static/js/app.js",
		"static/media/images/cover.jpg", "dist/index.html", "dist/product/alpha/index.html", "dist/contact-us/index.html",
	} {
		if _, err := os.Stat(filepath.Join(siteDir, filepath.FromSlash(relative))); err != nil {
			t.Fatalf("missing generated file %s: %v", relative, err)
		}
	}
	renderer, err := Load(siteDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var home bytes.Buffer
	if err := renderer.RenderRoute(&home, "/"); err != nil {
		t.Fatalf("RenderRoute: %v", err)
	}
	html := home.String()
	for _, expected := range []string{"Example Studio", `href="/product/alpha"`, `src="/static/media/images/cover.jpg"`, `class="site-header"`} {
		if !strings.Contains(html, expected) {
			t.Fatalf("rendered home missing %q", expected)
		}
	}
	var contact bytes.Buffer
	if err := renderer.RenderRoute(&contact, "/contact-us"); err != nil {
		t.Fatalf("RenderRoute contact: %v", err)
	}
	contactHTML := contact.String()
	if !strings.Contains(contactHTML, `action="/forms/`) || strings.Contains(contactHTML, "source-submit") {
		t.Fatalf("contact form action was not isolated: %s", contactHTML)
	}
	assets, err := os.ReadFile(filepath.Join(siteDir, "content", "assets.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(assets), `"rights_state": "unknown"`) {
		t.Fatalf("asset rights state missing: %s", assets)
	}

	site, pages, err := LoadContent(siteDir)
	if err != nil {
		t.Fatalf("LoadContent: %v", err)
	}
	var edited bool
	for index := range pages {
		if pages[index].Route != "/" {
			continue
		}
		pages[index].Title = "Edited Home"
		pages[index].Sections[0].Heading = "CMS Edited Heading"
		edited = true
	}
	if !edited {
		t.Fatal("home page was not generated")
	}
	dynamic, err := LoadWithContent(siteDir, site, pages)
	if err != nil {
		t.Fatalf("LoadWithContent: %v", err)
	}
	home.Reset()
	if err := dynamic.RenderRoute(&home, "/"); err != nil {
		t.Fatalf("RenderRoute with CMS content: %v", err)
	}
	if !strings.Contains(home.String(), "CMS Edited Heading") {
		t.Fatalf("dynamic renderer did not use provided content: %s", home.String())
	}
	if err := ExportContent(siteDir, site, pages); err != nil {
		t.Fatalf("ExportContent: %v", err)
	}
	reloaded, err := Load(siteDir)
	if err != nil {
		t.Fatalf("Load exported content: %v", err)
	}
	home.Reset()
	if err := reloaded.RenderRoute(&home, "/"); err != nil {
		t.Fatalf("RenderRoute exported home: %v", err)
	}
	if !strings.Contains(home.String(), "CMS Edited Heading") {
		t.Fatalf("exported content was not reloaded: %s", home.String())
	}
	runtimeManifest, err := LoadManifest(siteDir)
	if err != nil {
		t.Fatalf("LoadManifest after export: %v", err)
	}
	if len(runtimeManifest.Routes) == 0 || runtimeManifest.Routes[0].Title != "Edited Home" {
		t.Fatalf("runtime manifest was not synchronized: %#v", runtimeManifest.Routes)
	}
}

func writeTestFile(t *testing.T, root, relative, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
