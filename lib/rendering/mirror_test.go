package rendering

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeMirrorFixture(t *testing.T) string {
	t.Helper()
	siteDir := t.TempDir()
	template := `<!DOCTYPE html><html lang="en-US"><head><title>@@CMS:title@@</title><meta name="description" content="@@CMS:description@@"></head><body>
<header><nav><a href="/about-us">@@CMS:g:nav-about@@</a></nav><div class="gtranslate_wrapper">@@CMS:locale-switcher@@</div></header>
<main><h1>@@CMS:p:home:hero@@</h1><p>@@CMS:p:home:copy@@</p><a href="/product/alpha?x=1#top">More</a></main>
</body></html>`
	writeTestFile(t, siteDir, "templates/mirror/home.html", template)
	manifest := Manifest{
		SchemaVersion:   SchemaVersion,
		ProjectKey:      "example",
		Name:            "Example",
		Templates:       map[string]string{},
		ContentFiles:    map[string]string{"site": "content/site.json", "pages": "content/pages.json"},
		MirrorTemplates: map[string]string{"mirror-home": "templates/mirror/home.html"},
		Routes:          []RouteRecord{{Path: "/", Template: "mirror-home", Title: "Home"}},
	}
	writeJSONFile(t, filepath.Join(siteDir, "runtime-manifest.json"), manifest)
	site := SiteContent{
		SchemaVersion: SchemaVersion,
		ProjectKey:    "example",
		Name:          "Example",
		DefaultLocale: LocaleEnglish,
		Locales:       DefaultLocaleConfigs(),
		MirrorBlocks: []TextBlock{
			{Key: "g:nav-about", Value: "About", Translations: map[string]string{LocaleChinese: "关于我们"}},
		},
	}
	pages := []PageContent{
		{
			SchemaVersion: SchemaVersion,
			Route:         "/",
			Template:      "mirror-home",
			Title:         "Example Home",
			Description:   "Example description",
			Translations:  map[string]PageLocalization{LocaleChinese: {Title: "示例首页", Description: "示例描述"}},
			Mirror: &MirrorPage{
				Template: "mirror-home",
				TextBlocks: []TextBlock{
					{Key: "p:home:hero", Value: "Original Hero", Translations: map[string]string{LocaleChinese: "原始标题"}},
					{Key: "p:home:copy", Value: "Original Copy", Translations: map[string]string{LocaleChinese: ""}},
				},
			},
		},
	}
	writeJSONFile(t, filepath.Join(siteDir, "content/site.json"), site)
	writeJSONFile(t, filepath.Join(siteDir, "content/pages.json"), pages)
	return siteDir
}

func writeJSONFile(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMirrorRenderReplacesTextAndLocalizesLinks(t *testing.T) {
	siteDir := writeMirrorFixture(t)
	renderer, err := Load(siteDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	var english bytes.Buffer
	if err := renderer.RenderRoute(&english, "/"); err != nil {
		t.Fatalf("RenderRoute en: %v", err)
	}
	got := english.String()
	for _, want := range []string{
		"<title>Example Home</title>",
		`content="Example description"`,
		"Original Hero",
		"Original Copy",
		`href="/about-us"`,
		`href="/product/alpha?x=1#top"`,
		`lang="en-US"`,
		`class="site-locale-link" href="/zh"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("english output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "@@CMS:") {
		t.Fatalf("unresolved marker leaked into output: %s", got)
	}

	var chinese bytes.Buffer
	if err := renderer.RenderRoute(&chinese, "/zh"); err != nil {
		t.Fatalf("RenderRoute zh: %v", err)
	}
	gotZh := chinese.String()
	for _, want := range []string{
		"<title>示例首页</title>",
		`content="示例描述"`,
		"原始标题",
		"Original Copy", // 空翻译回退英文
		`href="/zh/about-us"`,
		`href="/zh/product/alpha?x=1#top"`,
		`lang="zh-CN"`,
		`class="site-locale-link" href="/"`,
	} {
		if !strings.Contains(gotZh, want) {
			t.Fatalf("chinese output missing %q:\n%s", want, gotZh)
		}
	}
}

func TestMirrorRenderEscapesText(t *testing.T) {
	siteDir := writeMirrorFixture(t)
	site, pages, err := LoadContent(siteDir)
	if err != nil {
		t.Fatal(err)
	}
	pages[0].Mirror.TextBlocks[0].Value = `<script>alert("x")</script> & more`
	renderer, err := LoadWithContent(siteDir, site, pages)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := renderer.RenderRoute(&out, "/"); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	if strings.Contains(html, `<script>alert`) {
		t.Fatalf("unescaped text leaked into HTML: %s", html)
	}
	if !strings.Contains(html, `&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt; &amp; more`) {
		t.Fatalf("escaped text not found: %s", html)
	}
}

func TestMirrorRenderAnnotatesTextBlocksForPreview(t *testing.T) {
	siteDir := writeMirrorFixture(t)
	renderer, err := Load(siteDir)
	if err != nil {
		t.Fatal(err)
	}
	var preview bytes.Buffer
	if err := renderer.RenderRouteWithOptions(&preview, "/", RouteRenderOptions{AnnotateTextBlocks: true}); err != nil {
		t.Fatal(err)
	}
	got := preview.String()
	for _, key := range []string{"g:nav-about", "p:home:hero", "p:home:copy"} {
		if !strings.Contains(got, cmsBlockMarker(key)) {
			t.Fatalf("preview output missing marker for %q: %s", key, got)
		}
	}
	if !strings.Contains(got, cmsBlockMarker("p:home:hero")+"Original Hero") {
		t.Fatalf("preview marker is not adjacent to block text: %s", got)
	}
	if strings.Contains(got, cmsBlockMarker("description")) {
		t.Fatalf("meta description attribute must not be annotated: %s", got)
	}
	if !strings.Contains(got, `<meta name="description" content="Example description">`) {
		t.Fatalf("meta description replacement changed: %s", got)
	}
	if strings.Contains(got, "@@CMS:") {
		t.Fatalf("unresolved marker leaked into preview: %s", got)
	}

	var public bytes.Buffer
	if err := renderer.RenderRoute(&public, "/"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(public.String(), "<!--cms:") {
		t.Fatalf("public output must stay unannotated: %s", public.String())
	}

	var chinese bytes.Buffer
	if err := renderer.RenderRouteWithOptions(&chinese, "/zh", RouteRenderOptions{AnnotateTextBlocks: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(chinese.String(), cmsBlockMarker("p:home:copy")+"Original Copy") {
		t.Fatalf("preview translation fallback mismatch: %s", chinese.String())
	}
}
