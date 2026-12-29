package browser

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// Issue 是浏览器证据检查发现的问题。
type Issue struct {
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// CheckPerformance 按预算检查耗时；预算为 0 的项不检查。未测量（所有耗时 <= 0）时返回 not_measured 标记由调用方判定。
func CheckPerformance(timings PerformanceTimings, budget PerformanceBudget) []Issue {
	var issues []Issue
	if budget.MaxTTFBMs > 0 && timings.TTFBMs > budget.MaxTTFBMs {
		issues = append(issues, Issue{Rule: "performance.ttfb", Message: fmt.Sprintf("ttfb %.0fms exceeds budget %.0fms", timings.TTFBMs, budget.MaxTTFBMs)})
	}
	if budget.MaxFCMPs > 0 && timings.FCMPs > budget.MaxFCMPs {
		issues = append(issues, Issue{Rule: "performance.fcp", Message: fmt.Sprintf("fcp %.0fms exceeds budget %.0fms", timings.FCMPs, budget.MaxFCMPs)})
	}
	if budget.MaxLoadMs > 0 && timings.LoadMs > budget.MaxLoadMs {
		issues = append(issues, Issue{Rule: "performance.load", Message: fmt.Sprintf("load %.0fms exceeds budget %.0fms", timings.LoadMs, budget.MaxLoadMs)})
	}
	return issues
}

// Measured 表示采集到了至少一项耗时。
func (t PerformanceTimings) Measured() bool {
	return t.TTFBMs > 0 || t.FCMPs > 0 || t.LoadMs > 0 || t.DCMMs > 0
}

// CheckSEO 校验 Canonical/Meta/结构化数据/H1 等站内 SEO 要求。
func CheckSEO(facts PageFacts) []Issue {
	var issues []Issue
	if strings.TrimSpace(facts.Title) == "" {
		issues = append(issues, Issue{Rule: "seo.title_missing", Message: "page title is empty"})
	}
	if strings.TrimSpace(facts.MetaDescription) == "" {
		issues = append(issues, Issue{Rule: "seo.description_missing", Message: "meta description is empty"})
	}
	if strings.TrimSpace(facts.Canonical) == "" {
		issues = append(issues, Issue{Rule: "seo.canonical_missing", Message: "canonical link is missing"})
	} else if parsed, err := url.Parse(strings.TrimSpace(facts.Canonical)); err != nil || !parsed.IsAbs() || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		issues = append(issues, Issue{Rule: "seo.canonical_invalid", Message: "canonical link must be an absolute http(s) URL"})
	}
	if facts.H1Count != 1 {
		issues = append(issues, Issue{Rule: "seo.h1_count", Message: fmt.Sprintf("expected exactly one h1, found %d", facts.H1Count)})
	}
	for i, raw := range facts.StructuredData {
		var value any
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			issues = append(issues, Issue{Rule: "seo.structured_data_invalid", Message: fmt.Sprintf("structured data block %d is not valid JSON", i)})
		}
	}
	return issues
}

// CheckLinks 返回已确认的坏链接与尚未校验的站内链接。
func CheckLinks(links []LinkObservation) (broken []LinkObservation, unknown []LinkObservation) {
	for _, link := range links {
		if !link.Internal {
			continue
		}
		switch {
		case link.Status >= 400:
			broken = append(broken, link)
		case link.Status == 0:
			unknown = append(unknown, link)
		}
	}
	return broken, unknown
}
