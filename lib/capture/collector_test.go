package capture

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testSite(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	write := func(contentType, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			_, _ = io.WriteString(w, body)
		}
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html><head><title>Jianye Home</title>
<link rel="stylesheet" href="/static/site.css">
<link rel="icon" href="/images/favicon.ico">
<style>.hero{background:url('/images/inline-bg.png')}</style>
</head><body>
<a href="/about.html">About</a>
<a href="https://outside.invalid/page">Outside</a>
<a href="/download.pdf">Catalog</a>
<img src="/images/logo.svg" style="background:url(/images/inline-bg.png)">
<script src="/static/app.js"></script>
</body></html>`)
	})
	mux.HandleFunc("/about.html", write("text/html", `<!doctype html><html><head><title>About</title></head><body><a href="/">Home</a><img src="/images/logo.svg"></body></html>`))
	mux.HandleFunc("/static/site.css", write("text/css", `@import "/static/more.css"; .hero{background:url("/fonts/demo.woff2")}`))
	mux.HandleFunc("/static/more.css", write("text/css", `.card{background:url("../images/photo.png")}`))
	mux.HandleFunc("/static/app.js", write("application/javascript", `console.log("ok");`))
	mux.HandleFunc("/images/logo.svg", write("image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
	mux.HandleFunc("/images/inline-bg.png", write("image/png", "png-inline-bg"))
	mux.HandleFunc("/images/photo.png", write("image/png", "png-photo"))
	mux.HandleFunc("/images/favicon.ico", write("image/x-icon", "ico"))
	mux.HandleFunc("/fonts/demo.woff2", write("font/woff2", "woff2-font"))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestCollectPagesAndAssets(t *testing.T) {
	server := testSite(t)
	outDir := t.TempDir()
	collector, err := New(Options{
		StartURL: server.URL + "/", OutputDir: outDir,
		MaxPages: 10, MaxDepth: 2, MaxAssets: 50, Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	collector.allowPrivate = true
	manifest, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Pages) != 2 {
		t.Fatalf("pages = %d, want 2: %+v", len(manifest.Pages), manifest.Pages)
	}
	titles := map[string]string{}
	for _, page := range manifest.Pages {
		titles[page.URL] = page.Title
		if page.StatusCode != http.StatusOK || page.LocalPath == "" || len(page.SHA256) != 64 {
			t.Errorf("unexpected page: %+v", page)
		}
		data, readErr := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(page.LocalPath)))
		if readErr != nil || len(data) == 0 {
			t.Errorf("page file %s: %v", page.LocalPath, readErr)
		}
	}
	if titles[server.URL+"/"] != "Jianye Home" || titles[server.URL+"/about.html"] != "About" {
		t.Fatalf("unexpected titles: %+v", titles)
	}

	assets := map[string]Asset{}
	for _, asset := range manifest.Assets {
		assets[asset.URL] = asset
	}
	wantKinds := map[string]string{
		"/static/site.css":      "stylesheet",
		"/static/more.css":      "stylesheet",
		"/static/app.js":        "script",
		"/images/logo.svg":      "image",
		"/images/photo.png":     "image",
		"/images/inline-bg.png": "image",
		"/images/favicon.ico":   "icon",
		"/fonts/demo.woff2":     "font",
	}
	for suffix, kind := range wantKinds {
		asset, ok := assets[server.URL+suffix]
		if !ok {
			t.Errorf("missing asset %s", suffix)
			continue
		}
		if asset.Kind != kind {
			t.Errorf("asset %s kind = %q, want %q", suffix, asset.Kind, kind)
		}
		if asset.Error != "" || asset.LocalPath == "" || len(asset.SHA256) != 64 || len(asset.Referrers) == 0 {
			t.Errorf("asset %s was not captured correctly: %+v", suffix, asset)
		}
		if _, statErr := os.Stat(filepath.Join(outDir, filepath.FromSlash(asset.LocalPath))); statErr != nil {
			t.Errorf("asset %s file missing: %v", suffix, statErr)
		}
	}
	if manifest.Stats.PageCount != 2 || manifest.Stats.AssetErrorCount != 0 {
		t.Fatalf("unexpected stats: %+v", manifest.Stats)
	}
	skipped := map[string]string{}
	for _, item := range manifest.Skipped {
		skipped[item.URL] = item.Reason
	}
	if !strings.Contains(skipped["https://outside.invalid/page"], "outside allowed scope") {
		t.Fatalf("external link was not recorded as skipped: %+v", manifest.Skipped)
	}
	if _, ok := skipped[server.URL+"/download.pdf"]; ok {
		t.Fatalf("binary link must not be recorded as a skipped page: %+v", manifest.Skipped)
	}

	loaded, err := LoadManifest(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Pages) != len(manifest.Pages) || len(loaded.Assets) != len(manifest.Assets) {
		t.Fatalf("manifest round-trip mismatch: %+v", loaded.Stats)
	}
}

func TestCollectRefusesNonPublicAddressByDefault(t *testing.T) {
	server := testSite(t)
	collector, err := New(Options{StartURL: server.URL + "/", OutputDir: t.TempDir(), Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = collector.Collect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "non-public address") {
		t.Fatalf("Collect error = %v, want non-public address refusal", err)
	}
}

func TestNormalizeURLAndCSSRefs(t *testing.T) {
	base := mustParseURL(t, "https://example.com/products/a/")
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"/about#team", "https://example.com/about", true},
		{"breeze-rib-knit", "https://example.com/products/a/breeze-rib-knit", true},
		{"//cdn.example.com/a.css", "https://cdn.example.com/a.css", true},
		{"https://EXAMPLE.com#frag", "https://example.com/", true},
		{"javascript:void(0)", "", false},
		{"mailto:sales@example.com", "", false},
		{"#top", "", false},
	}
	for _, tc := range cases {
		got, ok := normalizeURL(base, tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Errorf("normalizeURL(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
	refs := parseCSSRefs(mustParseURL(t, "https://example.com/static/site.css"),
		`@import "more.css"; .a{background:url('../img/bg.png')} .b{src:url(data:font/woff2;base64,AAA)}`)
	if len(refs) != 2 {
		t.Fatalf("CSS refs = %+v, want 2", refs)
	}
	if refs[0].URL != "https://example.com/static/more.css" || refs[0].Kind != "stylesheet" {
		t.Errorf("unexpected import ref: %+v", refs[0])
	}
	if refs[1].URL != "https://example.com/img/bg.png" || refs[1].Kind != "image" {
		t.Errorf("unexpected url ref: %+v", refs[1])
	}
	for _, ref := range refs {
		if strings.HasPrefix(ref.URL, "data:") {
			t.Errorf("data URL must be skipped: %+v", ref)
		}
	}
}

func TestFileNameForURLKeepsExtension(t *testing.T) {
	cases := []struct {
		raw, defaultExt, suffix string
	}{
		{"https://example.com/static/site.css?ver=1", "", ".css"},
		{"https://example.com/images/logo.svg", "", ".svg"},
		{"https://example.com/", ".html", ".html"},
		{"https://example.com/font.woff2", "", ".woff2"},
	}
	for _, tc := range cases {
		got := fileNameForURL(tc.raw, tc.defaultExt)
		if !strings.HasSuffix(got, tc.suffix) {
			t.Errorf("fileNameForURL(%q) = %q, want suffix %q", tc.raw, got, tc.suffix)
		}
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
