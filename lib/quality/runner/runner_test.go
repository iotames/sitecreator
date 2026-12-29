package runner

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/quality/browser"
	"github.com/iotames/sitecreator/lib/quality/profile"
)

func passingInput() Input {
	return Input{
		ProjectKey: "jianye", SourceCommit: "abc123", BlueprintDigest: "bp", RuntimeVersion: "1.0.0", ContentDigest: "c1",
		Routes: []RouteObservation{{
			Path: "/", Status: 200, Title: "Jianye", MetaDescription: "desc",
			Canonical: "https://example.com/", H1Count: 1,
			InternalLinks: []LinkObservation{{From: "/", To: "/about", Status: 200}},
		}},
		Components:    []ComponentObservation{{Key: "hero", Version: "1.0.0", HasAccessibilityContract: true, Name: "Hero", Role: "region", Keyboard: "none", Focus: "none"}},
		Accessibility: AccessibilityObservation{Scanned: true},
		Content: ContentObservation{
			Entries: []ContentEntryObservation{{Type: "product", Key: "p1"}},
			Claims:  []ClaimObservation{{Key: "claim-1", Status: "verified", Published: true, Source: "https://source.example"}},
		},
		Performance: PerformanceObservation{Measured: true, TTFBMs: 100, FCMPs: 500, LoadMs: 1000},
		Security:    SecurityObservation{Scanned: true},
		Resilience:  ResilienceObservation{ChecksRan: true, HealthCheckPassed: true, NotFoundPageVerified: true},
		Locales:     []LocaleObservation{{Locale: "zh-CN", Required: true, CoveredRoutes: 1, ExpectedRoutes: 1}},
		Visual:      browser.VisualEvidence{Compared: true, CandidateDigest: "c", BaselineDigest: "b", Viewports: []browser.ViewportDiff{{Viewport: browser.Viewport{Name: "desktop", Width: 1440, Height: 900}, PixelDiffRatio: 0.001}}},
	}
}

func runWith(t *testing.T, p profile.Profile, in Input) profile.Report {
	t.Helper()
	runner, err := NewRunner(p, nil)
	if err != nil {
		t.Fatalf("NewRunner: %v", err)
	}
	runner.Now = func() time.Time { return time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC) }
	report, err := runner.Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return report
}

func TestPassingReportGatesPassedAndIsReproducible(t *testing.T) {
	p := profile.BaseProfile("jianye-base")
	report := runWith(t, p, passingInput())
	if !report.Gate.Passed {
		t.Fatalf("expected gate passed, reasons=%v", report.Gate.Reasons)
	}
	second := runWith(t, p, passingInput())
	if report.Digest() != second.Digest() {
		t.Fatalf("report digest is not reproducible")
	}
	if report.InputDigest == "" || report.ProfileDigest != p.Digest() {
		t.Fatalf("missing provenance digests")
	}
	if len(report.Evaluators) == 0 {
		t.Fatalf("missing evaluator versions")
	}
	for _, f := range report.Findings {
		if f.Evaluator == "" || f.EvaluatorVersion == "" || f.InputDigest != report.InputDigest || f.ID == "" {
			t.Fatalf("finding missing provenance: %+v", f)
		}
	}
}

func TestMissingEvidenceIsFailClosed(t *testing.T) {
	in := passingInput()
	in.Security.Scanned = false
	report := runWith(t, profile.BaseProfile("jianye-base"), in)
	if report.Gate.Passed {
		t.Fatalf("expected blocked when security scan was not run")
	}
	if len(report.Gate.BlockingDimensions) == 0 || !contains(report.Gate.BlockingDimensions, "security_privacy") {
		t.Fatalf("security_privacy should be blocking, got %v", report.Gate.BlockingDimensions)
	}
}

func TestSkippedRequiredTestBlocks(t *testing.T) {
	in := passingInput()
	in.Routes[0].InternalLinks = []LinkObservation{{From: "/", To: "/unchecked", Status: 0}}
	report := runWith(t, profile.BaseProfile("jianye-base"), in)
	if report.Gate.Passed {
		t.Fatalf("expected blocked when a required link check is skipped")
	}
	found := false
	for _, f := range report.Findings {
		if f.Rule == "functional.link_unchecked" && f.Status == profile.StatusSkipped {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected skipped finding")
	}
}

func TestCriticalFindingBlocksEvenInWarnPolicy(t *testing.T) {
	p := profile.BaseProfile("jianye-warn")
	p.Policy = profile.PolicyWarn
	in := passingInput()
	in.Security.SecretLeaks = []string{"token"}
	report := runWith(t, p, in)
	if report.Gate.Passed {
		t.Fatalf("critical secret leak must block even under warn policy")
	}
}

func TestHighFindingRespectsWarnPolicy(t *testing.T) {
	in := passingInput()
	in.Performance = PerformanceObservation{Measured: true, TTFBMs: 5000, FCMPs: 500, LoadMs: 1000}
	failClosed := runWith(t, profile.BaseProfile("jianye-base"), in)
	if failClosed.Gate.Passed {
		t.Fatalf("high performance failure must block fail_closed profile")
	}
	warnProfile := profile.BaseProfile("jianye-warn")
	warnProfile.Policy = profile.PolicyWarn
	warned := runWith(t, warnProfile, in)
	if !warned.Gate.Passed {
		t.Fatalf("high performance failure should not block warn policy, reasons=%v", warned.Gate.Reasons)
	}
}

func TestManualReviewRequiresHumanApproval(t *testing.T) {
	p := profile.BaseProfile("jianye-base")
	for i := range p.Dimensions {
		if p.Dimensions[i].Name == "visual" {
			p.Dimensions[i].ManualReview = true
		}
	}
	in := passingInput()
	in.Visual.ReviewerApproved = false
	report := runWith(t, p, in)
	if report.Gate.Passed {
		t.Fatalf("manual review must block gate")
	}
	review := profile.HumanReview{
		ReportDigest: report.Digest(), Reviewer: "alice", Role: profile.RoleQualityReviewer,
		ActorKind: profile.ActorHuman, Decision: "approved", ReviewedAt: time.Now().UTC(),
	}
	agentReview := review
	agentReview.ActorKind = profile.ActorAgent
	if _, err := ApplyHumanReview(report, agentReview); !errors.Is(err, profile.ErrAgentCannotApprove) {
		t.Fatalf("agent review must be rejected, got %v", err)
	}
	wrongDigest := review
	wrongDigest.ReportDigest = strings.Repeat("0", 64)
	if _, err := ApplyHumanReview(report, wrongDigest); !errors.Is(err, profile.ErrDigestMismatch) {
		t.Fatalf("mismatched digest must be rejected, got %v", err)
	}
	approved, err := ApplyHumanReview(report, review)
	if err != nil {
		t.Fatalf("ApplyHumanReview: %v", err)
	}
	if !approved.Gate.Passed || approved.HumanReview == nil {
		t.Fatalf("expected gate passed after human approval, reasons=%v", approved.Gate.Reasons)
	}
}

func TestEvaluatorErrorIsInconclusive(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(errorEvaluator{}); err != nil {
		t.Fatalf("register: %v", err)
	}
	runner, err := NewRunner(profile.BaseProfile("jianye-base"), registry)
	if err != nil {
		t.Fatalf("NewRunner: %v", err)
	}
	report, err := runner.Run(context.Background(), passingInput())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Gate.Passed {
		t.Fatalf("evaluator error must block gate")
	}
	for _, f := range report.Findings {
		if f.Rule == "runner.evaluator_error" && f.Status == profile.StatusInconclusive {
			return
		}
	}
	t.Fatalf("expected evaluator_error finding")
}

type errorEvaluator struct{}

func (errorEvaluator) Name() string      { return "test.error" }
func (errorEvaluator) Version() string   { return "1.0.0" }
func (errorEvaluator) Dimension() string { return "functional" }
func (errorEvaluator) Evaluate(context.Context, Input, profile.Dimension) ([]profile.Finding, error) {
	return nil, errors.New("boom")
}

func TestProfileValidation(t *testing.T) {
	p := profile.BaseProfile("jianye")
	if err := p.Validate(); err != nil {
		t.Fatalf("base profile invalid: %v", err)
	}
	missing := profile.BaseProfile("jianye")
	missing.Dimensions = missing.Dimensions[:len(missing.Dimensions)-1]
	if err := missing.Validate(); err == nil {
		t.Fatalf("expected error for missing dimension")
	}
	dup := profile.BaseProfile("jianye")
	dup.Dimensions = append(dup.Dimensions, dup.Dimensions[0])
	if err := dup.Validate(); err == nil {
		t.Fatalf("expected error for duplicate dimension")
	}
	if _, err := NewRunner(profile.Profile{Key: "x"}, nil); err == nil {
		t.Fatalf("expected error for invalid profile")
	}
}

func TestDuplicateEvaluatorRejected(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(functionalEvaluator{}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := registry.Register(functionalEvaluator{}); err == nil {
		t.Fatalf("expected duplicate evaluator error")
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
