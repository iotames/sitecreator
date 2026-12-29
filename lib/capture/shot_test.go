package capture

import (
	"bytes"
	"context"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCaptureShotWithBrowser(t *testing.T) {
	if _, err := findBrowserExecutable(""); err != nil {
		t.Skip("no local Chromium/Edge browser available")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html lang="zh-CN"><head><title>Shot Fixture</title>
<meta name="description" content="desc"><link rel="canonical" href="/canonical">
<script type="application/ld+json">{"@type":"WebPage"}</script></head>
<body><header><h1>Title</h1></header><main><section id="hero">Hello</section><a href="/next">Next</a></main>
<script>console.error("boom");</script></body></html>`)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	result, err := CaptureShot(ctx, ShotOptions{URL: server.URL + "/", ViewportWidth: 1024, ViewportHeight: 768, FullPage: true})
	if err != nil {
		t.Fatalf("CaptureShot: %v", err)
	}
	if result.Status != 200 {
		t.Fatalf("status = %d", result.Status)
	}
	if result.Facts.Title != "Shot Fixture" || result.Facts.H1Count != 1 {
		t.Fatalf("facts = %+v", result.Facts)
	}
	if len(result.Facts.StructuredData) != 1 || len(result.Facts.Links) == 0 || len(result.Facts.Boxes) == 0 {
		t.Fatalf("facts missing structured data/links/boxes: %+v", result.Facts)
	}
	if _, err := png.Decode(bytes.NewReader(result.ScreenshotPNG)); err != nil {
		t.Fatalf("screenshot is not valid png: %v", err)
	}
	if len(result.ConsoleErrors) == 0 {
		t.Fatalf("expected console error to be captured")
	}
	if result.BrowserVersion == "" || result.Facts.Timings.LoadMs <= 0 {
		t.Fatalf("missing browser version or timings: %+v", result.Facts.Timings)
	}
}
