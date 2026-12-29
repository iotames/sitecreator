package cdpcapture

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/capture"
	"github.com/iotames/sitecreator/lib/quality/browser"
)

func TestCDPCapturerEndToEnd(t *testing.T) {
	if _, err := capture.FindBrowserExecutable(""); err != nil {
		t.Skip("no local Chromium/Edge browser available")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="zh-CN"><head><title>Quality Fixture</title>
<meta name="description" content="fixture"><link rel="canonical" href="https://example.com/">
</head><body><header><h1>Title</h1></header><main><section id="hero">Hello</section></main></body></html>`))
	}))
	defer server.Close()

	store := browser.NewMemoryStore()
	collector := browser.Collector{Capturer: Capturer{FullPage: true}, Store: store}
	env := browser.Environment{BrowserVersion: "local-cdp", OSImage: "local", Locale: "zh-CN", Timezone: "Asia/Shanghai"}
	viewports := []browser.Viewport{{Name: "desktop", Width: 1024, Height: 768, DeviceScaleFactor: 1}}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	bundle, err := collector.Collect(ctx, browser.CollectRequest{
		PageKey: "home", URL: server.URL + "/", SourceCommit: "test", RuntimeVersion: "1.0.0",
		ContentDigest: "content", Environment: env, Viewports: viewports,
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(bundle.Captures) != 1 || bundle.Captures[0].ScreenshotDigest == "" || bundle.Captures[0].Facts.Title != "Quality Fixture" {
		t.Fatalf("unexpected capture: %+v", bundle.Captures)
	}
	if len(bundle.Captures[0].Facts.Layout) == 0 {
		t.Fatalf("expected layout boxes in capture")
	}
	evidence, err := browser.CompareEvidence(bundle, bundle, store, browser.CompareOptions{LayoutTolerance: 2})
	if err != nil {
		t.Fatalf("CompareEvidence: %v", err)
	}
	if evidence.Viewports[0].PixelDiffRatio != 0 || len(evidence.Viewports[0].LayoutChanges) != 0 {
		t.Fatalf("self-compare must be clean: %+v", evidence.Viewports[0])
	}
}
