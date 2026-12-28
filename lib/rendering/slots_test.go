package rendering

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSlotFixture(t *testing.T, assetSlots map[string]string) string {
	t.Helper()
	siteDir := t.TempDir()
	home := `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title><link rel="icon" href="data:,"></head><body>
<header><img width="300" height="60" src="/static/source/aa/logo.svg" srcset="/static/source/aa/logo-2x.svg 2x" class="site-logo" alt="Site logo"></header>
<main><h1>@@CMS:p:home:hero@@</h1>
<img width="800" height="600" src="/static/source/bb/hero.jpg" srcset="/static/source/bb/hero-800.jpg 800w" sizes="100vw" alt="Hero">
<div class="bg" style="background-image:url(/static/source/cc/bg.png)"></div></main></body></html>`
	about := `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title><link rel="icon" href="data:,"></head><body>
<img width="300" height="60" src="/static/source/aa/logo.svg" alt="Site logo"></body></html>`
	writeTestFile(t, siteDir, "templates/mirror/home.html", home)
	writeTestFile(t, siteDir, "templates/mirror/about.html", about)
	manifest := Manifest{
		SchemaVersion:   SchemaVersion,
		ProjectKey:      "example",
		Name:            "Example",
		Templates:       map[string]string{},
		ContentFiles:    map[string]string{"site": "content/site.json", "pages": "content/pages.json"},
		MirrorTemplates: map[string]string{"mirror-home": "templates/mirror/home.html", "mirror-about": "templates/mirror/about.html"},
		Routes: []RouteRecord{
			{Path: "/", Template: "mirror-home", Title: "Home"},
			{Path: "/about", Template: "mirror-about", Title: "About"},
		},
	}
	writeJSONFile(t, filepath.Join(siteDir, "runtime-manifest.json"), manifest)
	site := SiteContent{
		SchemaVersion: SchemaVersion,
		ProjectKey:    "example",
		Name:          "Example",
		DefaultLocale: LocaleEnglish,
		Locales:       DefaultLocaleConfigs(),
		AssetSlots:    assetSlots,
	}
	pages := []PageContent{
		{SchemaVersion: SchemaVersion, Route: "/", Template: "mirror-home", Title: "Home", Mirror: &MirrorPage{
			Template: "mirror-home", TextBlocks: []TextBlock{{Key: "p:home:hero", Value: "Hero"}},
		}},
		{SchemaVersion: SchemaVersion, Route: "/about", Template: "mirror-about", Title: "About", Mirror: &MirrorPage{
			Template: "mirror-about", TextBlocks: []TextBlock{}},
		},
	}
	writeJSONFile(t, filepath.Join(siteDir, "content/site.json"), site)
	writeJSONFile(t, filepath.Join(siteDir, "content/pages.json"), pages)
	return siteDir
}

func findSlot(t *testing.T, slots []ImageSlot, key string) ImageSlot {
	t.Helper()
	for _, slot := range slots {
		if slot.Key == key {
			return slot
		}
	}
	t.Fatalf("slot %q not found in %+v", key, slots)
	return ImageSlot{}
}

func TestScanImageSlotsAggregatesBrandSlots(t *testing.T) {
	siteDir := writeSlotFixture(t, nil)
	slots, err := ScanImageSlots(siteDir)
	if err != nil {
		t.Fatalf("ScanImageSlots: %v", err)
	}
	logo := findSlot(t, slots, BrandSlotLogo)
	if logo.Kind != SlotKindLogo || logo.PageCount != 2 || logo.Uses != 2 {
		t.Fatalf("brand logo mismatch: %+v", logo)
	}
	if len(logo.Pages) != 2 || logo.Pages[0] != "/" || logo.Pages[1] != "/about" {
		t.Fatalf("brand logo pages mismatch: %+v", logo.Pages)
	}
	favicon := findSlot(t, slots, BrandSlotFavicon)
	if favicon.Kind != SlotKindFavicon || favicon.PageCount != 2 {
		t.Fatalf("favicon mismatch: %+v", favicon)
	}
	hero := findSlot(t, slots, "/static/source/bb/hero.jpg")
	if hero.Kind != SlotKindImage || hero.PageCount != 1 || hero.Uses != 1 {
		t.Fatalf("hero slot mismatch: %+v", hero)
	}
	bg := findSlot(t, slots, "/static/source/cc/bg.png")
	if bg.Kind != SlotKindBackground || bg.PageCount != 1 {
		t.Fatalf("background slot mismatch: %+v", bg)
	}
	if slots[0].Key != BrandSlotLogo || slots[1].Key != BrandSlotFavicon {
		t.Fatalf("brand slots should lead the list: %+v", slots)
	}
}

func TestRenderMirrorImageSlotsPublicAndPreview(t *testing.T) {
	siteDir := writeSlotFixture(t, map[string]string{
		BrandSlotLogo:                "/static/uploads/new-logo.png",
		BrandSlotFavicon:             "/static/uploads/favicon.png",
		"/static/source/bb/hero.jpg": "/static/uploads/hero-new.jpg",
	})
	renderer, err := Load(siteDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var public bytes.Buffer
	if err := renderer.RenderRoute(&public, "/"); err != nil {
		t.Fatalf("RenderRoute: %v", err)
	}
	html := public.String()
	for _, want := range []string{
		`src="/static/uploads/new-logo.png"`,
		`src="/static/uploads/hero-new.jpg"`,
		`href="/static/uploads/favicon.png"`,
		`url(/static/source/cc/bg.png)`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("public html missing %q:\n%s", want, html)
		}
	}
	for _, unwanted := range []string{
		`/static/source/aa/logo.svg`,
		`srcset=`,
		`sizes=`,
		`/static/source/bb/hero.jpg`,
		`data-cms-slot`,
	} {
		if strings.Contains(html, unwanted) {
			t.Fatalf("public html should not contain %q:\n%s", unwanted, html)
		}
	}

	var about bytes.Buffer
	if err := renderer.RenderRoute(&about, "/about"); err != nil {
		t.Fatalf("RenderRoute about: %v", err)
	}
	if !strings.Contains(about.String(), `src="/static/uploads/new-logo.png"`) {
		t.Fatalf("brand logo binding should apply to all pages: %s", about.String())
	}

	var preview bytes.Buffer
	if err := renderer.RenderRouteWithOptions(&preview, "/", RouteRenderOptions{AnnotateTextBlocks: true}); err != nil {
		t.Fatalf("RenderRouteWithOptions: %v", err)
	}
	previewHTML := preview.String()
	for _, want := range []string{
		`data-cms-slot="/static/source/bb/hero.jpg"`,
		`data-cms-slot="brand:favicon"`,
		`data-cms-slot="/static/source/aa/logo.svg"`,
		`src="/static/uploads/hero-new.jpg"`,
	} {
		if !strings.Contains(previewHTML, want) {
			t.Fatalf("preview html missing %q:\n%s", want, previewHTML)
		}
	}
}

func TestRenderMirrorImageSlotsSpecificBindingBeatsBrand(t *testing.T) {
	siteDir := writeSlotFixture(t, map[string]string{
		BrandSlotLogo:                "/static/uploads/brand-logo.png",
		"/static/source/aa/logo.svg": "/static/uploads/one-page-logo.png",
	})
	renderer, err := Load(siteDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var out bytes.Buffer
	if err := renderer.RenderRoute(&out, "/"); err != nil {
		t.Fatalf("RenderRoute: %v", err)
	}
	if !strings.Contains(out.String(), `src="/static/uploads/one-page-logo.png"`) {
		t.Fatalf("specific slot binding should win over brand binding: %s", out.String())
	}
	_ = os.Remove
}

func TestScanImageSlotsDetectsLogoByFilenameAndAlt(t *testing.T) {
	siteDir := t.TempDir()
	home := `<!DOCTYPE html><html lang="en-US"><head><title>Home</title></head><body>
<header><img src="/static/source/pp/logo.png" alt="Brand"><img src="/static/source/pp/brand.png" alt="Company Logo"></header>
<main><img src="/static/source/pp/hero.jpg" alt="Hero"></main></body></html>`
	about := `<!DOCTYPE html><html lang="en-US"><head><title>About</title></head><body>
<main><img src="/static/source/pp/hero.jpg" alt="Hero"></main></body></html>`
	writeTestFile(t, siteDir, "templates/mirror/home.html", home)
	writeTestFile(t, siteDir, "templates/mirror/about.html", about)
	manifest := Manifest{
		SchemaVersion:   SchemaVersion,
		ProjectKey:      "example",
		Name:            "Example",
		Templates:       map[string]string{},
		ContentFiles:    map[string]string{"site": "content/site.json", "pages": "content/pages.json"},
		MirrorTemplates: map[string]string{"mirror-home": "templates/mirror/home.html", "mirror-about": "templates/mirror/about.html"},
		Routes: []RouteRecord{
			{Path: "/", Template: "mirror-home", Title: "Home"},
			{Path: "/about", Template: "mirror-about", Title: "About"},
		},
	}
	writeJSONFile(t, filepath.Join(siteDir, "runtime-manifest.json"), manifest)
	writeJSONFile(t, filepath.Join(siteDir, "content/site.json"), SiteContent{
		SchemaVersion: SchemaVersion, ProjectKey: "example", Name: "Example", DefaultLocale: LocaleEnglish, Locales: DefaultLocaleConfigs(),
	})
	writeJSONFile(t, filepath.Join(siteDir, "content/pages.json"), []PageContent{})
	slots, err := ScanImageSlots(siteDir)
	if err != nil {
		t.Fatalf("ScanImageSlots: %v", err)
	}
	brandLogo := findSlot(t, slots, BrandSlotLogo)
	if brandLogo.Kind != SlotKindLogo || brandLogo.PageCount != 1 || brandLogo.Uses != 2 {
		t.Fatalf("brand logo should aggregate filename and alt hints: %+v", brandLogo)
	}
	for _, key := range []string{"/static/source/pp/logo.png", "/static/source/pp/brand.png"} {
		if slot := findSlot(t, slots, key); slot.Kind != SlotKindLogo {
			t.Fatalf("slot %s should be logo: %+v", key, slot)
		}
	}
	if hero := findSlot(t, slots, "/static/source/pp/hero.jpg"); hero.Kind != SlotKindImage || hero.PageCount != 2 {
		t.Fatalf("hero slot mismatch: %+v", hero)
	}
}
