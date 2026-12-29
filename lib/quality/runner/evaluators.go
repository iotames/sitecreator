package runner

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/iotames/sitecreator/lib/experience"
	"github.com/iotames/sitecreator/lib/quality/browser"
	"github.com/iotames/sitecreator/lib/quality/profile"
)

func builtinEvaluators() []Evaluator {
	return []Evaluator{
		functionalEvaluator{}, contentDataEvaluator{}, accessibilityEvaluator{},
		performanceEvaluator{}, discoverabilityEvaluator{}, securityPrivacyEvaluator{},
		localizationEvaluator{}, resilienceEvaluator{}, visualEvaluator{},
	}
}

func finding(rule string, severity profile.Severity, status profile.Status, message string, evidence ...profile.EvidenceRef) profile.Finding {
	return profile.Finding{Rule: rule, Severity: severity, Status: status, Message: message, Evidence: evidence}
}

type functionalEvaluator struct{}

func (functionalEvaluator) Name() string      { return "builtin.functional" }
func (functionalEvaluator) Version() string   { return "1.0.0" }
func (functionalEvaluator) Dimension() string { return experience.QualityFunctional }

func (functionalEvaluator) Evaluate(_ context.Context, in Input, _ profile.Dimension) ([]profile.Finding, error) {
	if len(in.Routes) == 0 {
		return []profile.Finding{finding("functional.no_routes", profile.SeverityHigh, profile.StatusInconclusive, "no route evidence")}, nil
	}
	var findings []profile.Finding
	for _, route := range in.Routes {
		if route.Status == 0 {
			findings = append(findings, finding("functional.route_unprobed", profile.SeverityHigh, profile.StatusInconclusive,
				"route "+route.Path+" was not probed"))
			continue
		}
		if route.Status >= 400 {
			findings = append(findings, finding("functional.route_status", profile.SeverityHigh, profile.StatusFail,
				fmt.Sprintf("route %s returned status %d", route.Path, route.Status)))
		}
		if len(route.ConsoleErrors) > 0 {
			findings = append(findings, finding("functional.console_error", profile.SeverityHigh, profile.StatusFail,
				fmt.Sprintf("route %s has console errors: %s", route.Path, strings.Join(route.ConsoleErrors, "; "))))
		}
		if len(route.NetworkErrors) > 0 {
			findings = append(findings, finding("functional.network_error", profile.SeverityHigh, profile.StatusFail,
				fmt.Sprintf("route %s has network errors: %s", route.Path, strings.Join(route.NetworkErrors, "; "))))
		}
		for _, link := range route.InternalLinks {
			switch {
			case link.Status >= 400:
				findings = append(findings, finding("functional.broken_link", profile.SeverityHigh, profile.StatusFail,
					fmt.Sprintf("route %s links to %s which returned %d", route.Path, link.To, link.Status)))
			case link.Status == 0:
				findings = append(findings, finding("functional.link_unchecked", profile.SeverityHigh, profile.StatusSkipped,
					fmt.Sprintf("route %s link %s was not checked", route.Path, link.To)))
			}
		}
	}
	if len(findings) == 0 {
		findings = append(findings, finding("functional.routes", profile.SeverityHigh, profile.StatusPass,
			fmt.Sprintf("%d route(s) verified without errors", len(in.Routes))))
	}
	return findings, nil
}

type contentDataEvaluator struct{}

func (contentDataEvaluator) Name() string      { return "builtin.content_data" }
func (contentDataEvaluator) Version() string   { return "1.0.0" }
func (contentDataEvaluator) Dimension() string { return experience.QualityContentData }

func (contentDataEvaluator) Evaluate(_ context.Context, in Input, _ profile.Dimension) ([]profile.Finding, error) {
	if len(in.Content.Entries) == 0 && len(in.Content.Claims) == 0 {
		return []profile.Finding{finding("content.no_evidence", profile.SeverityHigh, profile.StatusInconclusive, "no content entries or claims evidence")}, nil
	}
	var findings []profile.Finding
	for _, entry := range in.Content.Entries {
		if len(entry.MissingRequiredFields) > 0 {
			findings = append(findings, finding("content.required_fields", profile.SeverityHigh, profile.StatusFail,
				fmt.Sprintf("%s/%s missing fields: %s", entry.Type, entry.Key, strings.Join(entry.MissingRequiredFields, ", "))))
		}
	}
	for _, claim := range in.Content.Claims {
		if !claim.Published {
			continue
		}
		if claim.Status != "verified" {
			findings = append(findings, finding("content.claim_not_verified", profile.SeverityHigh, profile.StatusFail,
				fmt.Sprintf("published claim %s has status %q", claim.Key, claim.Status)))
			continue
		}
		if strings.TrimSpace(claim.Source) == "" {
			findings = append(findings, finding("content.claim_source_missing", profile.SeverityHigh, profile.StatusFail,
				fmt.Sprintf("verified claim %s has no source", claim.Key)))
		}
	}
	if len(findings) == 0 {
		findings = append(findings, finding("content.complete", profile.SeverityHigh, profile.StatusPass,
			fmt.Sprintf("%d entries and %d claims verified", len(in.Content.Entries), len(in.Content.Claims))))
	}
	return findings, nil
}

type accessibilityEvaluator struct{}

func (accessibilityEvaluator) Name() string      { return "builtin.accessibility" }
func (accessibilityEvaluator) Version() string   { return "1.0.0" }
func (accessibilityEvaluator) Dimension() string { return experience.QualityAccessibility }

func (accessibilityEvaluator) Evaluate(_ context.Context, in Input, _ profile.Dimension) ([]profile.Finding, error) {
	if !in.Accessibility.Scanned {
		return []profile.Finding{finding("accessibility.scan_not_run", profile.SeverityCritical, profile.StatusInconclusive, "accessibility scan was not run")}, nil
	}
	var findings []profile.Finding
	for _, violation := range in.Accessibility.Violations {
		severity := profile.SeverityMedium
		switch strings.ToLower(violation.Impact) {
		case "critical":
			severity = profile.SeverityCritical
		case "serious":
			severity = profile.SeverityHigh
		}
		findings = append(findings, finding("accessibility.violation", severity, profile.StatusFail,
			fmt.Sprintf("%s (%s): %s", violation.Rule, violation.Impact, violation.Help)))
	}
	if in.Accessibility.ImagesMissingAlt > 0 {
		findings = append(findings, finding("accessibility.image_alt", profile.SeverityHigh, profile.StatusFail,
			fmt.Sprintf("%d image(s) missing alt text", in.Accessibility.ImagesMissingAlt)))
	}
	for _, component := range in.Components {
		label := component.Key + "@" + component.Version
		if !component.HasAccessibilityContract {
			findings = append(findings, finding("accessibility.contract_missing", profile.SeverityHigh, profile.StatusFail,
				"component "+label+" has no accessibility contract"))
			continue
		}
		if strings.TrimSpace(component.Name) == "" || strings.TrimSpace(component.Role) == "" ||
			strings.TrimSpace(component.Keyboard) == "" || strings.TrimSpace(component.Focus) == "" {
			findings = append(findings, finding("accessibility.contract_incomplete", profile.SeverityHigh, profile.StatusFail,
				"component "+label+" accessibility contract is incomplete"))
		}
	}
	if len(findings) == 0 {
		findings = append(findings, finding("accessibility.clean", profile.SeverityCritical, profile.StatusPass,
			"accessibility scan passed without violations"))
	}
	return findings, nil
}

type performanceEvaluator struct{}

func (performanceEvaluator) Name() string      { return "builtin.performance" }
func (performanceEvaluator) Version() string   { return "1.0.0" }
func (performanceEvaluator) Dimension() string { return experience.QualityPerformance }

func (performanceEvaluator) Evaluate(_ context.Context, in Input, dim profile.Dimension) ([]profile.Finding, error) {
	if !in.Performance.Measured {
		return []profile.Finding{finding("performance.not_measured", profile.SeverityHigh, profile.StatusInconclusive, "performance timings were not measured")}, nil
	}
	ttfb, err := thresholdFloat(dim, "ttfb_ms", 800)
	if err != nil {
		return nil, err
	}
	fcp, err := thresholdFloat(dim, "fcp_ms", 1800)
	if err != nil {
		return nil, err
	}
	load, err := thresholdFloat(dim, "load_ms", 3000)
	if err != nil {
		return nil, err
	}
	issues := browser.CheckPerformance(browser.PerformanceTimings{
		TTFBMs: in.Performance.TTFBMs, FCMPs: in.Performance.FCMPs, LoadMs: in.Performance.LoadMs,
	}, browser.PerformanceBudget{MaxTTFBMs: ttfb, MaxFCMPs: fcp, MaxLoadMs: load})
	var findings []profile.Finding
	for _, issue := range issues {
		findings = append(findings, finding(issue.Rule, profile.SeverityHigh, profile.StatusFail, issue.Message))
	}
	if len(findings) == 0 {
		findings = append(findings, finding("performance.budget", profile.SeverityHigh, profile.StatusPass,
			fmt.Sprintf("ttfb=%.0fms fcp=%.0fms load=%.0fms within budget", in.Performance.TTFBMs, in.Performance.FCMPs, in.Performance.LoadMs)))
	}
	return findings, nil
}

type discoverabilityEvaluator struct{}

func (discoverabilityEvaluator) Name() string      { return "builtin.discoverability" }
func (discoverabilityEvaluator) Version() string   { return "1.0.0" }
func (discoverabilityEvaluator) Dimension() string { return experience.QualityDiscoverability }

func (discoverabilityEvaluator) Evaluate(_ context.Context, in Input, _ profile.Dimension) ([]profile.Finding, error) {
	if len(in.Routes) == 0 {
		return []profile.Finding{finding("seo.no_routes", profile.SeverityHigh, profile.StatusInconclusive, "no route evidence")}, nil
	}
	var findings []profile.Finding
	for _, route := range in.Routes {
		issues := browser.CheckSEO(browser.PageFacts{
			Title: route.Title, MetaDescription: route.MetaDescription, Canonical: route.Canonical,
			H1Count: route.H1Count, StructuredData: route.StructuredData,
		})
		for _, issue := range issues {
			findings = append(findings, finding(issue.Rule, profile.SeverityHigh, profile.StatusFail, route.Path+": "+issue.Message))
		}
		for _, link := range route.InternalLinks {
			switch {
			case link.Status >= 400:
				findings = append(findings, finding("seo.broken_link", profile.SeverityHigh, profile.StatusFail,
					fmt.Sprintf("%s links to %s which returned %d", route.Path, link.To, link.Status)))
			case link.Status == 0:
				findings = append(findings, finding("seo.link_unchecked", profile.SeverityHigh, profile.StatusSkipped,
					fmt.Sprintf("%s link %s was not checked", route.Path, link.To)))
			}
		}
	}
	if len(findings) == 0 {
		findings = append(findings, finding("seo.valid", profile.SeverityHigh, profile.StatusPass,
			fmt.Sprintf("%d route(s) have complete SEO metadata and checked links", len(in.Routes))))
	}
	return findings, nil
}

type securityPrivacyEvaluator struct{}

func (securityPrivacyEvaluator) Name() string      { return "builtin.security_privacy" }
func (securityPrivacyEvaluator) Version() string   { return "1.0.0" }
func (securityPrivacyEvaluator) Dimension() string { return experience.QualitySecurityPrivacy }

func (securityPrivacyEvaluator) Evaluate(_ context.Context, in Input, _ profile.Dimension) ([]profile.Finding, error) {
	if !in.Security.Scanned {
		return []profile.Finding{finding("security.scan_not_run", profile.SeverityCritical, profile.StatusInconclusive, "security scan was not run")}, nil
	}
	var findings []profile.Finding
	for _, leak := range in.Security.SecretLeaks {
		findings = append(findings, finding("security.secret_leak", profile.SeverityCritical, profile.StatusFail, "secret material leaked: "+leak))
	}
	for _, header := range in.Security.MissingHeaders {
		findings = append(findings, finding("security.missing_header", profile.SeverityHigh, profile.StatusFail, "missing security header: "+header))
	}
	for _, mixed := range in.Security.MixedContent {
		findings = append(findings, finding("security.mixed_content", profile.SeverityHigh, profile.StatusFail, "mixed content: "+mixed))
	}
	if len(findings) == 0 {
		findings = append(findings, finding("security.clean", profile.SeverityCritical, profile.StatusPass,
			"no secret leak, mixed content or missing security header detected"))
	}
	return findings, nil
}

type localizationEvaluator struct{}

func (localizationEvaluator) Name() string      { return "builtin.localization" }
func (localizationEvaluator) Version() string   { return "1.0.0" }
func (localizationEvaluator) Dimension() string { return experience.QualityLocalization }

func (localizationEvaluator) Evaluate(_ context.Context, in Input, _ profile.Dimension) ([]profile.Finding, error) {
	if len(in.Locales) == 0 {
		return []profile.Finding{finding("localization.no_evidence", profile.SeverityHigh, profile.StatusInconclusive, "no locale coverage evidence")}, nil
	}
	var findings []profile.Finding
	required := 0
	for _, locale := range in.Locales {
		if !locale.Required {
			continue
		}
		required++
		if locale.CoveredRoutes < locale.ExpectedRoutes {
			findings = append(findings, finding("localization.coverage", profile.SeverityHigh, profile.StatusFail,
				fmt.Sprintf("locale %s covers %d/%d routes", locale.Locale, locale.CoveredRoutes, locale.ExpectedRoutes)))
		}
	}
	if len(findings) == 0 {
		findings = append(findings, finding("localization.coverage", profile.SeverityHigh, profile.StatusPass,
			fmt.Sprintf("%d required locale(s) fully covered", required)))
	}
	return findings, nil
}

type resilienceEvaluator struct{}

func (resilienceEvaluator) Name() string      { return "builtin.resilience" }
func (resilienceEvaluator) Version() string   { return "1.0.0" }
func (resilienceEvaluator) Dimension() string { return experience.QualityResilience }

func (resilienceEvaluator) Evaluate(_ context.Context, in Input, _ profile.Dimension) ([]profile.Finding, error) {
	if !in.Resilience.ChecksRan {
		return []profile.Finding{finding("resilience.not_run", profile.SeverityHigh, profile.StatusInconclusive, "resilience checks were not run")}, nil
	}
	var findings []profile.Finding
	if !in.Resilience.HealthCheckPassed {
		findings = append(findings, finding("resilience.health", profile.SeverityCritical, profile.StatusFail, "health check failed"))
	}
	if !in.Resilience.NotFoundPageVerified {
		findings = append(findings, finding("resilience.not_found", profile.SeverityMedium, profile.StatusFail, "404 page was not verified"))
	}
	if in.Resilience.HealthCheckPassed {
		findings = append(findings, finding("resilience.health", profile.SeverityCritical, profile.StatusPass, "health check passed"))
	}
	return findings, nil
}

type visualEvaluator struct{}

func (visualEvaluator) Name() string      { return "builtin.visual" }
func (visualEvaluator) Version() string   { return "1.0.0" }
func (visualEvaluator) Dimension() string { return experience.QualityVisual }

func (visualEvaluator) Evaluate(_ context.Context, in Input, dim profile.Dimension) ([]profile.Finding, error) {
	evidence := in.Visual
	if !evidence.Compared {
		return []profile.Finding{finding("visual.not_compared", profile.SeverityHigh, profile.StatusInconclusive, "visual evidence was not compared")}, nil
	}
	if err := browser.ValidateMasks(evidence.Masks); err != nil {
		return []profile.Finding{finding("visual.mask_unreviewed", profile.SeverityHigh, profile.StatusFail, err.Error())}, nil
	}
	threshold, err := thresholdFloat(dim, "pixel_diff_ratio", 0.01)
	if err != nil {
		return nil, err
	}
	var findings []profile.Finding
	if len(evidence.Viewports) == 0 {
		findings = append(findings, finding("visual.no_viewports", profile.SeverityHigh, profile.StatusInconclusive, "visual evidence has no viewports"))
	}
	for _, viewport := range evidence.Viewports {
		if viewport.PixelDiffRatio > threshold {
			findings = append(findings, finding("visual.pixel_diff", profile.SeverityHigh, profile.StatusFail,
				fmt.Sprintf("viewport %s pixel diff %.4f exceeds %.4f", viewport.Viewport.Name, viewport.PixelDiffRatio, threshold),
				profile.EvidenceRef{Kind: "diff", Digest: viewport.DiffScreenshot, Description: "pixel diff for " + viewport.Viewport.Name}))
		}
		if len(viewport.LayoutChanges) > 0 {
			findings = append(findings, finding("visual.layout_change", profile.SeverityHigh, profile.StatusFail,
				fmt.Sprintf("viewport %s has %d layout change(s)", viewport.Viewport.Name, len(viewport.LayoutChanges))))
		}
	}
	if dim.ManualReview && !evidence.ReviewerApproved {
		findings = append(findings, finding("visual.reviewer_approval", profile.SeverityHigh, profile.StatusManualReview,
			"visual fidelity requires human reviewer sign-off"))
	}
	if len(findings) == 0 {
		findings = append(findings, finding("visual.compared", profile.SeverityHigh, profile.StatusPass,
			fmt.Sprintf("%d viewport(s) within threshold %.4f", len(evidence.Viewports), threshold)))
	}
	return findings, nil
}

func thresholdFloat(dim profile.Dimension, key string, fallback float64) (float64, error) {
	raw, ok := dim.Thresholds[key]
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("runner: invalid threshold %s=%q on dimension %s", key, raw, dim.Name)
	}
	return value, nil
}
