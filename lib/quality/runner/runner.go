// Package runner 执行 Quality Profile 并产出可复现的质量报告与 Release Gate。
package runner

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/iotames/sitecreator/lib/quality/browser"
	"github.com/iotames/sitecreator/lib/quality/profile"
)

// RouteObservation 是单个路由的验收观测。
type RouteObservation struct {
	Path             string            `json:"path"`
	Status           int               `json:"status"`
	Title            string            `json:"title"`
	MetaDescription  string            `json:"meta_description"`
	Canonical        string            `json:"canonical"`
	H1Count          int               `json:"h1_count"`
	StructuredData   []string          `json:"structured_data,omitempty"`
	InternalLinks    []LinkObservation `json:"internal_links,omitempty"`
	ConsoleErrors    []string          `json:"console_errors,omitempty"`
	NetworkErrors    []string          `json:"network_errors,omitempty"`
	ScreenshotDigest string            `json:"screenshot_digest,omitempty"`
}

// LinkObservation 是站内链接的校验结果。Status 为 0 表示未校验。
type LinkObservation struct {
	From   string `json:"from,omitempty"`
	To     string `json:"to"`
	Status int    `json:"status,omitempty"`
}

// ComponentObservation 是 Component 无障碍契约的观测。
type ComponentObservation struct {
	Key                      string `json:"key"`
	Version                  string `json:"version"`
	HasAccessibilityContract bool   `json:"has_accessibility_contract"`
	Name                     string `json:"name,omitempty"`
	Role                     string `json:"role,omitempty"`
	Keyboard                 string `json:"keyboard,omitempty"`
	Focus                    string `json:"focus,omitempty"`
}

// AccessibilityViolation 是一条自动化无障碍扫描结果。
type AccessibilityViolation struct {
	Rule     string `json:"rule"`
	Impact   string `json:"impact"`
	Selector string `json:"selector,omitempty"`
	Help     string `json:"help,omitempty"`
}

// AccessibilityObservation 是无障碍扫描证据。
type AccessibilityObservation struct {
	Scanned          bool                     `json:"scanned"`
	Violations       []AccessibilityViolation `json:"violations,omitempty"`
	ImagesMissingAlt int                      `json:"images_missing_alt,omitempty"`
}

// ContentEntryObservation 是内容条目的必填字段观测。
type ContentEntryObservation struct {
	Type                  string   `json:"type"`
	Key                   string   `json:"key"`
	MissingRequiredFields []string `json:"missing_required_fields,omitempty"`
}

// ClaimObservation 是公开事实声明的审查状态观测。
type ClaimObservation struct {
	Key       string `json:"key"`
	Status    string `json:"status"`
	Published bool   `json:"published"`
	Source    string `json:"source,omitempty"`
}

// ContentObservation 是内容/数据完整性观测。
type ContentObservation struct {
	Entries []ContentEntryObservation `json:"entries,omitempty"`
	Claims  []ClaimObservation        `json:"claims,omitempty"`
}

// PerformanceObservation 是性能测量结果。
type PerformanceObservation struct {
	Measured bool    `json:"measured"`
	TTFBMs   float64 `json:"ttfb_ms,omitempty"`
	FCMPs    float64 `json:"fcp_ms,omitempty"`
	LoadMs   float64 `json:"load_ms,omitempty"`
}

// SecurityObservation 是安全/隐私扫描证据。
type SecurityObservation struct {
	Scanned        bool     `json:"scanned"`
	SecretLeaks    []string `json:"secret_leaks,omitempty"`
	MissingHeaders []string `json:"missing_headers,omitempty"`
	MixedContent   []string `json:"mixed_content,omitempty"`
}

// ResilienceObservation 是韧性检查证据。
type ResilienceObservation struct {
	ChecksRan               bool `json:"checks_ran"`
	HealthCheckPassed       bool `json:"health_check_passed"`
	NotFoundPageVerified    bool `json:"not_found_page_verified"`
	MaintenancePageVerified bool `json:"maintenance_page_verified,omitempty"`
}

// LocaleObservation 是本地化覆盖观测。
type LocaleObservation struct {
	Locale         string `json:"locale"`
	Required       bool   `json:"required"`
	CoveredRoutes  int    `json:"covered_routes"`
	ExpectedRoutes int    `json:"expected_routes"`
}

// Input 是一次质量评估的全部输入证据。
type Input struct {
	ProjectKey      string                   `json:"project_key"`
	SourceCommit    string                   `json:"source_commit"`
	BlueprintDigest string                   `json:"blueprint_digest,omitempty"`
	RuntimeVersion  string                   `json:"runtime_version,omitempty"`
	ContentDigest   string                   `json:"content_digest,omitempty"`
	Routes          []RouteObservation       `json:"routes,omitempty"`
	Components      []ComponentObservation   `json:"components,omitempty"`
	Accessibility   AccessibilityObservation `json:"accessibility"`
	Content         ContentObservation       `json:"content"`
	Performance     PerformanceObservation   `json:"performance"`
	Security        SecurityObservation      `json:"security"`
	Resilience      ResilienceObservation    `json:"resilience"`
	Locales         []LocaleObservation      `json:"locales,omitempty"`
	Visual          browser.VisualEvidence   `json:"visual"`
	ManualReview    []string                 `json:"manual_review,omitempty"`
}

// Evaluator 评估单个质量维度。
type Evaluator interface {
	Name() string
	Version() string
	Dimension() string
	Evaluate(ctx context.Context, in Input, dim profile.Dimension) ([]profile.Finding, error)
}

// Registry 是显式注册的 Evaluator 集合。
type Registry struct {
	items map[string]Evaluator
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{items: map[string]Evaluator{}}
}

// Register 校验并注册 Evaluator；重名被拒绝。
func (r *Registry) Register(evaluator Evaluator) error {
	if evaluator == nil {
		return errors.New("runner: evaluator is nil")
	}
	name := evaluator.Name()
	if name == "" || evaluator.Version() == "" || evaluator.Dimension() == "" {
		return errors.New("runner: evaluator requires name, version and dimension")
	}
	if _, exists := r.items[name]; exists {
		return fmt.Errorf("runner: duplicate evaluator %q", name)
	}
	r.items[name] = evaluator
	return nil
}

// ForDimension 返回指定维度的 Evaluator（按名称排序）。
func (r *Registry) ForDimension(dimension string) []Evaluator {
	var out []Evaluator
	for _, evaluator := range r.items {
		if evaluator.Dimension() == dimension {
			out = append(out, evaluator)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out
}

// All 返回全部 Evaluator（按名称排序）。
func (r *Registry) All() []Evaluator {
	out := make([]Evaluator, 0, len(r.items))
	for _, evaluator := range r.items {
		out = append(out, evaluator)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out
}

// DefaultRegistry 返回注册了全部内置 Evaluator 的注册表。
func DefaultRegistry() *Registry {
	registry := NewRegistry()
	for _, evaluator := range builtinEvaluators() {
		_ = registry.Register(evaluator)
	}
	return registry
}

// Runner 执行 Profile 并生成 Report。
type Runner struct {
	Profile    profile.Profile
	Evaluators *Registry
	Now        func() time.Time
}

// NewRunner 校验 Profile 并创建 Runner。
func NewRunner(p profile.Profile, registry *Registry) (*Runner, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if registry == nil {
		registry = DefaultRegistry()
	}
	return &Runner{Profile: p, Evaluators: registry, Now: time.Now}, nil
}

// Run 执行所有必需维度并计算 Fail-closed Release Gate。
func (r *Runner) Run(ctx context.Context, in Input) (profile.Report, error) {
	if err := ctx.Err(); err != nil {
		return profile.Report{}, err
	}
	if err := r.Profile.Validate(); err != nil {
		return profile.Report{}, err
	}
	if r.Now == nil {
		r.Now = time.Now
	}
	inputDigest := profile.CanonicalDigest(in)
	report := profile.Report{
		ProjectKey: in.ProjectKey, ProfileKey: r.Profile.Key, ProfileVersion: r.Profile.Version,
		ProfileDigest: r.Profile.Digest(), Policy: r.Profile.Policy, SourceCommit: in.SourceCommit,
		InputDigest: inputDigest, RequiredDimensions: r.Profile.RequiredDimensions(),
		GeneratedAt: r.Now().UTC(),
	}
	dimensions := append([]profile.Dimension(nil), r.Profile.Dimensions...)
	sort.Slice(dimensions, func(i, j int) bool { return dimensions[i].Name < dimensions[j].Name })

	usedEvaluators := map[string]profile.EvaluatorRef{}
	addFindings := func(dim profile.Dimension, evaluatorName, evaluatorVersion string, findings []profile.Finding) {
		for _, f := range findings {
			f.Dimension = dim.Name
			if f.Severity == "" {
				f.Severity = dim.Severity
			}
			f.Evaluator = evaluatorName
			f.EvaluatorVersion = evaluatorVersion
			f.InputDigest = inputDigest
			report.Findings = append(report.Findings, profile.NormalizeFinding(f))
		}
	}
	for _, dim := range dimensions {
		evaluators := r.Evaluators.ForDimension(dim.Name)
		if len(evaluators) == 0 {
			if dim.Required {
				addFindings(dim, "runner", "1.0.0", []profile.Finding{{
					Rule: "runner.no_evaluator", Status: profile.StatusInconclusive,
					Message: "required dimension " + dim.Name + " has no registered evaluator",
				}})
			}
			continue
		}
		for _, evaluator := range evaluators {
			usedEvaluators[evaluator.Name()] = profile.EvaluatorRef{Name: evaluator.Name(), Version: evaluator.Version()}
			findings, err := safeEvaluate(ctx, evaluator, in, dim)
			if err != nil {
				addFindings(dim, evaluator.Name(), evaluator.Version(), []profile.Finding{{
					Rule: "runner.evaluator_error", Status: profile.StatusInconclusive,
					Message: "evaluator failed: " + err.Error(),
				}})
				continue
			}
			addFindings(dim, evaluator.Name(), evaluator.Version(), findings)
		}
		if dim.ManualReview {
			addFindings(dim, "runner", "1.0.0", []profile.Finding{{
				Rule: "runner.manual_review", Status: profile.StatusManualReview,
				Message: "dimension " + dim.Name + " requires human review",
			}})
		}
	}
	for _, reason := range in.ManualReview {
		if reason == "" {
			continue
		}
		report.Findings = append(report.Findings, profile.NormalizeFinding(profile.Finding{
			Dimension: "manual", Rule: "runner.manual_review", Severity: profile.SeverityMedium,
			Status: profile.StatusManualReview, Message: reason, Evaluator: "runner",
			EvaluatorVersion: "1.0.0", InputDigest: inputDigest,
		}))
	}
	for _, ref := range usedEvaluators {
		report.Evaluators = append(report.Evaluators, ref)
	}
	sort.Slice(report.Evaluators, func(i, j int) bool { return report.Evaluators[i].Name < report.Evaluators[j].Name })
	sort.Slice(report.Findings, func(i, j int) bool {
		if report.Findings[i].Dimension != report.Findings[j].Dimension {
			return report.Findings[i].Dimension < report.Findings[j].Dimension
		}
		if report.Findings[i].Rule != report.Findings[j].Rule {
			return report.Findings[i].Rule < report.Findings[j].Rule
		}
		return report.Findings[i].ID < report.Findings[j].ID
	})
	report.Gate = profile.ComputeGate(report, false)
	return report, nil
}

func safeEvaluate(ctx context.Context, evaluator Evaluator, in Input, dim profile.Dimension) (findings []profile.Finding, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return evaluator.Evaluate(ctx, in, dim)
}

// ApplyHumanReview 记录独立人类审查并重新计算 Gate；Agent 或摘要不匹配的审查被拒绝。
func ApplyHumanReview(report profile.Report, review profile.HumanReview) (profile.Report, error) {
	if err := profile.ValidateHumanReview(report, review); err != nil {
		return report, err
	}
	updated := report
	reviewCopy := review
	updated.HumanReview = &reviewCopy
	updated.Gate = profile.ComputeGate(updated, review.Decision == "approved")
	return updated, nil
}
