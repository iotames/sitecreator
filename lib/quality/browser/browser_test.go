package browser

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"
)

func solidPNG(t *testing.T, width, height int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestComparePNGMasksAndRatio(t *testing.T) {
	white := solidPNG(t, 10, 10, color.RGBA{255, 255, 255, 255})
	changed := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			changed.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	changed.SetRGBA(2, 3, color.RGBA{255, 0, 0, 255})
	var cand bytes.Buffer
	if err := png.Encode(&cand, changed); err != nil {
		t.Fatalf("encode: %v", err)
	}
	result, err := ComparePNG(white, cand.Bytes(), nil)
	if err != nil {
		t.Fatalf("ComparePNG: %v", err)
	}
	if result.ChangedPixels != 1 || result.TotalPixels != 100 || result.Ratio != 0.01 {
		t.Fatalf("unexpected diff result: %+v", result)
	}
	if len(result.DiffPNG) == 0 {
		t.Fatalf("diff png missing")
	}
	masked, err := ComparePNG(white, cand.Bytes(), []Mask{{X: 2, Y: 3, Width: 1, Height: 1, Reason: "dynamic clock", ApprovedBy: "alice"}})
	if err != nil {
		t.Fatalf("masked compare: %v", err)
	}
	if masked.ChangedPixels != 0 || masked.Ratio != 0 || masked.MaskedPixels != 1 {
		t.Fatalf("mask should exclude changed pixel: %+v", masked)
	}
	if _, err := ComparePNG(white, cand.Bytes(), []Mask{{X: 2, Y: 3, Width: 1, Height: 1, Reason: "x"}}); err == nil {
		t.Fatalf("mask without approver must be rejected")
	}
	if _, err := ComparePNG(white, solidPNG(t, 5, 5, color.RGBA{255, 255, 255, 255}), nil); err == nil {
		t.Fatalf("size mismatch must be rejected")
	}
}

func TestCompareLayoutAndTolerance(t *testing.T) {
	base := []LayoutBox{{Selector: "header", X: 0, Y: 0, Width: 100, Height: 40}}
	same := CompareLayout(base, base, 2)
	if len(same) != 0 {
		t.Fatalf("identical layout changed: %+v", same)
	}
	moved := []LayoutBox{{Selector: "header", X: 0, Y: 30, Width: 100, Height: 40}}
	changes := CompareLayout(base, moved, 2)
	if len(changes) != 1 || changes[0].Field != "y" {
		t.Fatalf("expected y change, got %+v", changes)
	}
	if small := CompareLayout(base, []LayoutBox{{Selector: "header", X: 0, Y: 2, Width: 100, Height: 40}}, 2); len(small) != 0 {
		t.Fatalf("movement within tolerance should be ignored: %+v", small)
	}
}

func TestCheckSEOPerformanceLinks(t *testing.T) {
	issues := CheckSEO(PageFacts{Title: "t", MetaDescription: "d", Canonical: "/relative", H1Count: 2, StructuredData: []string{"{bad"}})
	if len(issues) < 3 {
		t.Fatalf("expected seo issues for relative canonical, h1 count and invalid structured data, got %+v", issues)
	}
	clean := CheckSEO(PageFacts{Title: "t", MetaDescription: "d", Canonical: "https://example.com/", H1Count: 1, StructuredData: []string{`{"@type":"WebPage"}`}})
	if len(clean) != 0 {
		t.Fatalf("expected clean seo, got %+v", clean)
	}
	if perf := CheckPerformance(PerformanceTimings{TTFBMs: 900, FCMPs: 1000, LoadMs: 1500}, PerformanceBudget{MaxTTFBMs: 800, MaxFCMPs: 2000, MaxLoadMs: 3000}); len(perf) != 1 {
		t.Fatalf("expected one performance issue, got %+v", perf)
	}
	broken, unknown := CheckLinks([]LinkObservation{{Href: "/a", Internal: true, Status: 404}, {Href: "/b", Internal: true, Status: 0}, {Href: "https://x", Internal: false}})
	if len(broken) != 1 || len(unknown) != 1 {
		t.Fatalf("unexpected links classification: broken=%v unknown=%v", broken, unknown)
	}
}

func TestEvidenceDigestExcludesCreatedAt(t *testing.T) {
	a := EvidenceBundle{PageKey: "home", URL: "https://example.com/", SourceCommit: "c", RuntimeVersion: "r", ContentDigest: "d", CreatedAt: time.Now()}
	b := a
	b.CreatedAt = a.CreatedAt.Add(time.Hour)
	if a.Digest() != b.Digest() {
		t.Fatalf("digest must not depend on CreatedAt")
	}
}

type fakeCapturer struct {
	screens map[string][]byte
	layout  map[string][]LayoutBox
}

func (f fakeCapturer) Capture(_ context.Context, request CaptureRequest) (PageCapture, error) {
	return PageCapture{
		URL: request.URL, FinalURL: request.URL, Status: 200,
		Facts: PageFacts{Title: "t", MetaDescription: "d", Canonical: "https://example.com/", H1Count: 1,
			Layout: f.layout[request.Viewport.Name]},
		ScreenshotPNG: f.screens[request.Viewport.Name], DOMHTML: "<html></html>",
		Timings: PerformanceTimings{TTFBMs: 100, FCMPs: 300, LoadMs: 800}, BrowserVersion: "Edge/1",
	}, nil
}

func TestCollectAndCompareEvidence(t *testing.T) {
	store := NewMemoryStore()
	env := Environment{BrowserVersion: "Edge/1", OSImage: "win11", Locale: "zh-CN", Timezone: "Asia/Shanghai"}
	viewports := []Viewport{{Name: "desktop", Width: 100, Height: 100, DeviceScaleFactor: 1}}
	baseCollector := Collector{Capturer: fakeCapturer{
		screens: map[string][]byte{"desktop": solidPNG(t, 10, 10, color.RGBA{255, 255, 255, 255})},
		layout:  map[string][]LayoutBox{"desktop": {{Selector: "header", X: 0, Y: 0, Width: 100, Height: 40}}},
	}, Store: store}
	base, err := baseCollector.Collect(context.Background(), CollectRequest{
		PageKey: "home", URL: "https://example.com/", SourceCommit: "c1", RuntimeVersion: "1.0.0",
		ContentDigest: "d1", Environment: env, Viewports: viewports,
	})
	if err != nil {
		t.Fatalf("collect baseline: %v", err)
	}
	if base.Digest() == "" || len(base.Artifacts) != 2 {
		t.Fatalf("baseline bundle incomplete: %+v", base)
	}
	same := Collector{Capturer: fakeCapturer{
		screens: map[string][]byte{"desktop": solidPNG(t, 10, 10, color.RGBA{255, 255, 255, 255})},
		layout:  map[string][]LayoutBox{"desktop": {{Selector: "header", X: 0, Y: 0, Width: 100, Height: 40}}},
	}, Store: store}
	candidate, err := same.Collect(context.Background(), CollectRequest{
		PageKey: "home", URL: "https://example.com/", SourceCommit: "c2", RuntimeVersion: "1.0.0",
		ContentDigest: "d2", Environment: env, Viewports: viewports,
	})
	if err != nil {
		t.Fatalf("collect candidate: %v", err)
	}
	evidence, err := CompareEvidence(base, candidate, store, CompareOptions{LayoutTolerance: 2})
	if err != nil {
		t.Fatalf("CompareEvidence: %v", err)
	}
	if !evidence.Compared || len(evidence.Viewports) != 1 || evidence.Viewports[0].PixelDiffRatio != 0 {
		t.Fatalf("unexpected visual evidence: %+v", evidence)
	}
	broken, err := CompareEvidence(base, EvidenceBundle{}, store, CompareOptions{})
	if err == nil {
		t.Fatalf("expected error comparing empty candidate, got %+v", broken)
	}
}
