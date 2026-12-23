package rendering

import (
	"bytes"
	"testing"

	"github.com/iotames/sitecreator/lib/analysis"
)

func TestLocaleRouteAndFallbackResolution(t *testing.T) {
	site := NormalizeSiteContent(SiteContent{
		Name: "Example", Language: LocaleChinese,
		Locales: []LocaleConfig{
			{Code: LocaleEnglish, Enabled: true},
			{Code: LocaleChinese, Enabled: true},
		},
		Translations: map[string]SiteLocalization{
			LocaleChinese: {Name: "示例", Navigation: []analysis.NavItem{{Text: "产品", URL: "/products"}}},
		},
	})
	if site.DefaultLocale != LocaleChinese {
		t.Fatalf("default locale = %q, want zh-CN", site.DefaultLocale)
	}
	english := ResolveSiteLocale(site, LocaleEnglish)
	if english.Name != "Example" || english.Navigation != nil {
		t.Fatalf("missing translation must fall back to base content: %#v", english)
	}
	chinese := ResolveSiteLocale(site, LocaleChinese)
	if chinese.Name != "示例" || len(chinese.Navigation) != 1 {
		t.Fatalf("Chinese translation was not applied: %#v", chinese)
	}

	page := PageContent{
		Route: "/products", Title: "Products",
		Translations: map[string]PageLocalization{
			LocaleChinese: {Title: "产品"},
		},
	}
	if got := ResolvePageLocale(page, LocaleEnglish, LocaleChinese).Title; got != "Products" {
		t.Fatalf("English fallback title = %q, want base title", got)
	}
	if got := ResolvePageLocale(page, LocaleChinese, LocaleChinese).Title; got != "产品" {
		t.Fatalf("Chinese title = %q, want 产品", got)
	}

	if got := RouteForLocale("/", LocaleEnglish, LocaleChinese); got != "/en" {
		t.Fatalf("English home route = %q", got)
	}
	if got := RouteForLocale("/products", LocaleChinese, LocaleChinese); got != "/products" {
		t.Fatalf("default Chinese route = %q", got)
	}
	route, locale, prefixed := ResolveRequestRoute("/en/products/", site)
	if route != "/products" || locale != LocaleEnglish || !prefixed {
		t.Fatalf("resolved request = %q %q %v", route, locale, prefixed)
	}
	if got := LocalizeURL("/products?x=1#top", LocaleEnglish, LocaleChinese); got != "/en/products?x=1#top" {
		t.Fatalf("localized URL = %q", got)
	}
}

func TestRendererLocalizesRouteAndCanonicalOnSwitch(t *testing.T) {
	site := NodeContentForLocaleTest()
	siteDir := t.TempDir()
	writeTestFile(t, siteDir, "runtime-manifest.json", `{"templates":{"home.html":"templates/home.html"},"partials":["templates/_partials.html"],"routes":[{"path":"/","template":"home.html"}]}`)
	writeTestFile(t, siteDir, "templates/_partials.html", `{{define "document-start"}}<!doctype html><html lang="{{siteLang .Site}}"><head><title>{{.Page.Title}}</title><link rel="canonical" href="{{localizeURL .Route .Locale .DefaultLocale}}">{{range .LanguageLinks}}<link rel="alternate" hreflang="{{.Code}}" href="{{.URL}}">{{end}}</head><body>{{end}}{{define "document-end"}}<a data-home href="{{localizeURL "/" .Locale .DefaultLocale}}">home</a>{{if eq .Locale "zh-CN"}}中文{{else}}English{{end}}</body></html>{{end}}`)
	writeTestFile(t, siteDir, "templates/home.html", `{{template "document-start" .}}{{template "document-end" .}}`)
	page := PageContent{Route: "/", Template: "home.html", Title: "Base title", Translations: map[string]PageLocalization{LocaleChinese: {Title: "中文标题"}}}
	renderer, err := LoadWithContent(siteDir, site, []PageContent{page})
	if err != nil {
		t.Fatal(err)
	}
	var english, chinese bytes.Buffer
	if err := renderer.RenderRoute(&english, "/"); err != nil {
		t.Fatal(err)
	}
	if err := renderer.RenderRoute(&chinese, "/zh/"); err != nil {
		t.Fatal(err)
	}
	dynamic, err := LoadWithContent(siteDir, site, []PageContent{page})
	if err != nil {
		t.Fatal(err)
	}
	chinese.Reset()
	if err := dynamic.RenderRoute(&chinese, "/zh/"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(english.Bytes(), []byte(`lang="en-US"`)) || !bytes.Contains(english.Bytes(), []byte(`href="/zh"`)) {
		t.Fatalf("English page did not expose Chinese switch: %s", english.String())
	}
	if !bytes.Contains(chinese.Bytes(), []byte(`<title>中文标题</title>`)) || !bytes.Contains(chinese.Bytes(), []byte(`canonical" href="/zh"`)) {
		t.Fatalf("Chinese page was not localized: %s", chinese.String())
	}
}

func NodeContentForLocaleTest() SiteContent {
	return NormalizeSiteContent(SiteContent{
		Name: "Example", Language: LocaleEnglish,
		Locales: []LocaleConfig{{Code: LocaleEnglish, Enabled: true}, {Code: LocaleChinese, Enabled: true}},
	})
}
