package browser

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Capturer 是页面证据采集适配器（例如 CDP 实现）。
type Capturer interface {
	Capture(ctx context.Context, request CaptureRequest) (PageCapture, error)
}

// CaptureRequest 描述一次单视口页面采集。
type CaptureRequest struct {
	URL         string
	Environment Environment
	Viewport    Viewport
	Timeout     time.Duration
}

// PageCapture 是采集器返回的原始页面证据。
type PageCapture struct {
	URL             string
	FinalURL        string
	Status          int
	Facts           PageFacts
	ScreenshotPNG   []byte
	DOMHTML         string
	ConsoleErrors   []string
	NetworkFailures []string
	Timings         PerformanceTimings
	BrowserVersion  string
}

// Collector 将多次页面采集保存为内容寻址的不可变证据包。
type Collector struct {
	Capturer Capturer
	Store    ArtifactStore
}

// CollectRequest 描述一次完整证据包采集。
type CollectRequest struct {
	PageKey        string
	URL            string
	SourceCommit   string
	RuntimeVersion string
	ContentDigest  string
	Environment    Environment
	Viewports      []Viewport
}

// Collect 按给定视口采集页面证据并写入不可变 Store。
func (c Collector) Collect(ctx context.Context, request CollectRequest) (EvidenceBundle, error) {
	if c.Capturer == nil || c.Store == nil {
		return EvidenceBundle{}, errors.New("browser: collector requires Capturer and Store")
	}
	if strings.TrimSpace(request.PageKey) == "" || strings.TrimSpace(request.URL) == "" {
		return EvidenceBundle{}, errors.New("browser: page key and url are required")
	}
	if strings.TrimSpace(request.SourceCommit) == "" || strings.TrimSpace(request.RuntimeVersion) == "" || strings.TrimSpace(request.ContentDigest) == "" {
		return EvidenceBundle{}, errors.New("browser: source commit, runtime version and content digest are required")
	}
	if err := request.Environment.Validate(); err != nil {
		return EvidenceBundle{}, err
	}
	if len(request.Viewports) == 0 {
		return EvidenceBundle{}, errors.New("browser: at least one viewport is required")
	}
	seen := map[string]bool{}
	for _, viewport := range request.Viewports {
		if err := viewport.Validate(); err != nil {
			return EvidenceBundle{}, err
		}
		if seen[viewport.Name] {
			return EvidenceBundle{}, fmt.Errorf("browser: duplicate viewport %q", viewport.Name)
		}
		seen[viewport.Name] = true
	}
	bundle := EvidenceBundle{
		PageKey: request.PageKey, URL: request.URL, SourceCommit: request.SourceCommit,
		RuntimeVersion: request.RuntimeVersion, ContentDigest: request.ContentDigest,
		Environment: request.Environment, CreatedAt: time.Now().UTC(),
	}
	for _, viewport := range request.Viewports {
		capture, err := c.Capturer.Capture(ctx, CaptureRequest{
			URL: request.URL, Environment: request.Environment, Viewport: viewport, Timeout: 30 * time.Second,
		})
		if err != nil {
			return EvidenceBundle{}, fmt.Errorf("browser: capture %s: %w", viewport.Name, err)
		}
		screenshotRef, err := c.Store.Put("screenshot", capture.ScreenshotPNG)
		if err != nil {
			return EvidenceBundle{}, err
		}
		domRef, err := c.Store.Put("dom", []byte(capture.DOMHTML))
		if err != nil {
			return EvidenceBundle{}, err
		}
		bundle.Artifacts = append(bundle.Artifacts, screenshotRef, domRef)
		bundle.Captures = append(bundle.Captures, ViewportCapture{
			Viewport: viewport, URL: capture.URL, FinalURL: capture.FinalURL, Status: capture.Status,
			Facts: capture.Facts, ScreenshotDigest: screenshotRef.Digest, DOMDigest: domRef.Digest,
			ConsoleErrors: capture.ConsoleErrors, NetworkFailures: capture.NetworkFailures,
			Timings: capture.Timings, BrowserVersion: capture.BrowserVersion,
		})
	}
	sort.SliceStable(bundle.Artifacts, func(i, j int) bool { return bundle.Artifacts[i].Digest < bundle.Artifacts[j].Digest })
	return bundle, nil
}

// CompareOptions 控制视觉回归对比。
type CompareOptions struct {
	Masks            []Mask
	LayoutTolerance  int
	Threshold        float64
	ReviewerApproved bool
	Reviewer         string
}

// ViewportDiff 是单视口的视觉对比结果。
type ViewportDiff struct {
	Viewport            Viewport       `json:"viewport"`
	BaselineScreenshot  string         `json:"baseline_screenshot"`
	CandidateScreenshot string         `json:"candidate_screenshot"`
	DiffScreenshot      string         `json:"diff_screenshot,omitempty"`
	PixelDiffRatio      float64        `json:"pixel_diff_ratio"`
	ChangedPixels       int            `json:"changed_pixels"`
	TotalPixels         int            `json:"total_pixels"`
	MaskedPixels        int            `json:"masked_pixels"`
	LayoutChanges       []LayoutChange `json:"layout_changes,omitempty"`
}

// VisualEvidence 是视觉回归对比的完整证据。
type VisualEvidence struct {
	Compared         bool           `json:"compared"`
	BaselineDigest   string         `json:"baseline_digest,omitempty"`
	CandidateDigest  string         `json:"candidate_digest,omitempty"`
	Viewports        []ViewportDiff `json:"viewports,omitempty"`
	Masks            []Mask         `json:"masks,omitempty"`
	Threshold        float64        `json:"threshold"`
	LayoutTolerance  int            `json:"layout_tolerance"`
	ReviewerApproved bool           `json:"reviewer_approved,omitempty"`
	Reviewer         string         `json:"reviewer,omitempty"`
}

// CompareEvidence 将 Candidate 证据包与 Baseline 证据包逐视口对比，返回不可变 Diff 证据。
func CompareEvidence(baseline, candidate EvidenceBundle, store ArtifactStore, options CompareOptions) (VisualEvidence, error) {
	if store == nil {
		return VisualEvidence{}, errors.New("browser: compare requires artifact store")
	}
	if err := ValidateMasks(options.Masks); err != nil {
		return VisualEvidence{}, err
	}
	if len(candidate.Captures) == 0 {
		return VisualEvidence{}, errors.New("browser: candidate evidence has no captures")
	}
	baseByViewport := map[string]ViewportCapture{}
	for _, capture := range baseline.Captures {
		baseByViewport[capture.Viewport.Name] = capture
	}
	evidence := VisualEvidence{
		BaselineDigest: baseline.Digest(), CandidateDigest: candidate.Digest(),
		Masks: options.Masks, Threshold: options.Threshold, LayoutTolerance: options.LayoutTolerance,
		ReviewerApproved: options.ReviewerApproved, Reviewer: options.Reviewer,
	}
	for _, capture := range candidate.Captures {
		base, ok := baseByViewport[capture.Viewport.Name]
		if !ok {
			return VisualEvidence{}, fmt.Errorf("browser: baseline is missing viewport %q", capture.Viewport.Name)
		}
		basePNG, err := store.Get(base.ScreenshotDigest)
		if err != nil {
			return VisualEvidence{}, fmt.Errorf("browser: baseline screenshot for %s: %w", capture.Viewport.Name, err)
		}
		candPNG, err := store.Get(capture.ScreenshotDigest)
		if err != nil {
			return VisualEvidence{}, fmt.Errorf("browser: candidate screenshot for %s: %w", capture.Viewport.Name, err)
		}
		diff, err := ComparePNG(basePNG, candPNG, options.Masks)
		if err != nil {
			return VisualEvidence{}, fmt.Errorf("browser: compare %s: %w", capture.Viewport.Name, err)
		}
		diffRef, err := store.Put("diff", diff.DiffPNG)
		if err != nil {
			return VisualEvidence{}, err
		}
		evidence.Viewports = append(evidence.Viewports, ViewportDiff{
			Viewport: capture.Viewport, BaselineScreenshot: base.ScreenshotDigest,
			CandidateScreenshot: capture.ScreenshotDigest, DiffScreenshot: diffRef.Digest,
			PixelDiffRatio: diff.Ratio, ChangedPixels: diff.ChangedPixels, TotalPixels: diff.TotalPixels,
			MaskedPixels:  diff.MaskedPixels,
			LayoutChanges: CompareLayout(base.Facts.Layout, capture.Facts.Layout, options.LayoutTolerance),
		})
	}
	evidence.Compared = true
	return evidence, nil
}
