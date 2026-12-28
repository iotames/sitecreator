package rendering

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func writeCollectionBlockFixture(t *testing.T, withBlock bool) string {
	t.Helper()
	siteDir := t.TempDir()
	writeTestFile(t, siteDir, "templates/mirror/home.html", `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title></head><body><div class="grid"><!--CMS:collection:start:home-products--><a href="/product/old">Old static card</a><!--CMS:collection:end:home-products--></div></body></html>`)
	writeTestFile(t, siteDir, "templates/mirror/product-alpha.html", `<!DOCTYPE html><html><head><title>@@CMS:title@@</title></head><body><img src="/static/source/logo.svg"><img class="avatar" src="/static/source/avatar.jpg" width="22" height="22"><img src="/static/source/alpha.jpg" width="700" height="1050"></body></html>`)
	writeTestFile(t, siteDir, "templates/mirror/product-beta.html", `<!DOCTYPE html><html><head><title>@@CMS:title@@</title></head><body><img src="/static/source/beta.jpg"></body></html>`)
	manifest := Manifest{
		SchemaVersion: SchemaVersion,
		ProjectKey:    "example",
		Name:          "Example",
		Templates:     map[string]string{},
		ContentFiles:  map[string]string{"site": "content/site.json", "pages": "content/pages.json"},
		MirrorTemplates: map[string]string{
			"mirror-home":          "templates/mirror/home.html",
			"mirror-product-alpha": "templates/mirror/product-alpha.html",
			"mirror-product-beta":  "templates/mirror/product-beta.html",
		},
		Routes: []RouteRecord{{Path: "/", Template: "mirror-home", Title: "Home"}},
	}
	writeJSONFile(t, filepath.Join(siteDir, "runtime-manifest.json"), manifest)
	blocks := []CollectionBlock(nil)
	if withBlock {
		blocks = []CollectionBlock{{Key: "home-products", Collection: "products", Limit: 1}}
	}
	site := SiteContent{SchemaVersion: SchemaVersion, ProjectKey: "example", Name: "Example", DefaultLocale: LocaleEnglish, Locales: DefaultLocaleConfigs()}
	pages := []PageContent{
		{SchemaVersion: SchemaVersion, Route: "/", Template: "mirror-home", Title: "Example Home", Mirror: &MirrorPage{Template: "mirror-home", CollectionBlocks: blocks}},
		{SchemaVersion: SchemaVersion, Route: "/product/alpha", Template: "mirror-product-alpha", Title: "Alpha Knit – Example", Description: "Soft women's knit", Collection: "products", Mirror: &MirrorPage{Template: "mirror-product-alpha"}},
		{SchemaVersion: SchemaVersion, Route: "/product/beta", Template: "mirror-product-beta", Title: "Beta Knit – Example", Collection: "products", Mirror: &MirrorPage{Template: "mirror-product-beta"}},
		{SchemaVersion: SchemaVersion, Route: "/blog/post", Template: "mirror-product-beta", Title: "A Post", Collection: "articles", Mirror: &MirrorPage{Template: "mirror-product-beta"}},
	}
	return siteDirWithContent(t, siteDir, site, pages)
}

func siteDirWithContent(t *testing.T, siteDir string, site SiteContent, pages []PageContent) string {
	t.Helper()
	writeJSONFile(t, filepath.Join(siteDir, "content/site.json"), site)
	writeJSONFile(t, filepath.Join(siteDir, "content/pages.json"), pages)
	return siteDir
}

func TestCollectionBlockReplacesFallbackWithItems(t *testing.T) {
	siteDir := writeCollectionBlockFixture(t, true)
	renderer, err := Load(siteDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var english bytes.Buffer
	if err := renderer.RenderRoute(&english, "/"); err != nil {
		t.Fatalf("RenderRoute: %v", err)
	}
	got := english.String()
	for _, want := range []string{
		`data-site-collection="products"`,
		`href="/product/alpha"`,
		"Alpha Knit",
		"Soft women&#39;s knit",
		`src="/static/source/alpha.jpg"`,
		`id="site-collection-styles"`,
		"View details →",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"Old static card", "CMS:collection", "/product/beta", "A Post", "/static/source/logo.svg"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("output should not contain %q:\n%s", unwanted, got)
		}
	}
	if strings.Count(got, `<article class="site-collection-card">`) != 1 {
		t.Fatalf("limit=1 should render one card:\n%s", got)
	}
	var chinese bytes.Buffer
	if err := renderer.RenderRoute(&chinese, "/zh"); err != nil {
		t.Fatalf("RenderRoute zh: %v", err)
	}
	if !strings.Contains(chinese.String(), `href="/zh/product/alpha"`) || !strings.Contains(chinese.String(), "查看详情 →") {
		t.Fatalf("localized output mismatch:\n%s", chinese.String())
	}
}

func TestCollectionBlockUnboundKeepsStaticContent(t *testing.T) {
	siteDir := writeCollectionBlockFixture(t, false)
	renderer, err := Load(siteDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var buffer bytes.Buffer
	if err := renderer.RenderRoute(&buffer, "/"); err != nil {
		t.Fatalf("RenderRoute: %v", err)
	}
	got := buffer.String()
	if !strings.Contains(got, "Old static card") {
		t.Fatalf("static fallback should stay when block is not bound:\n%s", got)
	}
	if strings.Contains(got, "CMS:collection") || strings.Contains(got, "site-collection-styles") {
		t.Fatalf("markers/styles should be stripped when unbound:\n%s", got)
	}
}

func TestCollectionBlockEmptyCollectionShowsNotice(t *testing.T) {
	siteDir := writeCollectionBlockFixture(t, true)
	site, pages, err := LoadContent(siteDir)
	if err != nil {
		t.Fatal(err)
	}
	for index := range pages {
		if pages[index].Collection == "products" {
			pages[index].Collection = "articles"
		}
	}
	renderer, err := LoadWithContent(siteDir, site, pages)
	if err != nil {
		t.Fatalf("LoadWithContent: %v", err)
	}
	var buffer bytes.Buffer
	if err := renderer.RenderRoute(&buffer, "/"); err != nil {
		t.Fatalf("RenderRoute: %v", err)
	}
	got := buffer.String()
	if !strings.Contains(got, "No items published yet.") || strings.Contains(got, "Old static card") {
		t.Fatalf("bound empty collection should show empty notice instead of stale static cards:\n%s", got)
	}
}
