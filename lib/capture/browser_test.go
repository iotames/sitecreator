package capture

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWebSocketFrameRoundTrip(t *testing.T) {
	for _, payload := range [][]byte{
		[]byte("hello"),
		bytes.Repeat([]byte("a"), 200),
		bytes.Repeat([]byte("b"), 70000),
	} {
		var buf bytes.Buffer
		if err := writeWSFrame(&buf, wsOpText, payload); err != nil {
			t.Fatalf("writeWSFrame(%d): %v", len(payload), err)
		}
		fin, opcode, got, err := readWSFrame(&buf)
		if err != nil {
			t.Fatalf("readWSFrame(%d): %v", len(payload), err)
		}
		if !fin || opcode != wsOpText || !bytes.Equal(got, payload) {
			t.Fatalf("frame mismatch for %d bytes: fin=%v opcode=%d len=%d", len(payload), fin, opcode, len(got))
		}
	}
}

func TestCollectWithBrowser(t *testing.T) {
	if _, err := findBrowserExecutable(""); err != nil {
		t.Skip("no local Chromium/Edge browser available")
	}
	server := testSite(t)
	outDir := t.TempDir()
	collector, err := New(Options{
		StartURL: server.URL + "/", OutputDir: outDir, Render: true,
		MaxPages: 10, MaxDepth: 2, MaxAssets: 50, Timeout: 15 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	collector.allowPrivate = true
	manifest, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Mode != "browser" {
		t.Fatalf("mode = %q, want browser", manifest.Mode)
	}
	if len(manifest.Pages) == 0 || manifest.Pages[0].Title != "Jianye Home" {
		t.Fatalf("unexpected pages: %+v", manifest.Pages)
	}
	if manifest.Pages[0].LocalPath == "" || len(manifest.Pages[0].SHA256) != 64 {
		t.Fatalf("page not saved: %+v", manifest.Pages[0])
	}
	assets := map[string]Asset{}
	for _, asset := range manifest.Assets {
		assets[asset.URL] = asset
	}
	for _, suffix := range []string{"/static/site.css", "/static/more.css", "/static/app.js", "/images/logo.svg", "/images/photo.png", "/fonts/demo.woff2"} {
		asset, ok := assets[server.URL+suffix]
		if !ok {
			t.Errorf("missing asset %s: %+v", suffix, manifest.Assets)
			continue
		}
		if asset.Error != "" || asset.LocalPath == "" {
			t.Errorf("asset %s not captured: %+v", suffix, asset)
			continue
		}
		if _, err := os.Stat(filepath.Join(outDir, filepath.FromSlash(asset.LocalPath))); err != nil {
			t.Errorf("asset file missing: %v", err)
		}
	}
	skipped := map[string]string{}
	for _, item := range manifest.Skipped {
		skipped[item.URL] = item.Reason
	}
	if !strings.Contains(skipped["https://outside.invalid/page"], "outside allowed scope") {
		t.Fatalf("external link not recorded as skipped: %+v", manifest.Skipped)
	}
}
