// Package profile 定义可复用的 Quality Profile、Finding 与 Report 契约。
package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/iotames/sitecreator/lib/experience"
)

// Policy 是质量门禁策略。fail_closed 为默认；warn 只放宽 high 级失败，证据缺失与 critical 仍然阻断。
type Policy string

const (
	PolicyFailClosed Policy = "fail_closed"
	PolicyWarn       Policy = "warn"
)

// Severity 是发现项级别。
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityLow      Severity = "low"
)

// Status 是单条发现项结论，明确区分通过、失败、不适用、跳过、需人工审查和无法判定。
type Status string

const (
	StatusPass          Status = "pass"
	StatusFail          Status = "fail"
	StatusNotApplicable Status = "not_applicable"
	StatusSkipped       Status = "skipped"
	StatusManualReview  Status = "manual_review"
	StatusInconclusive  Status = "inconclusive"
)

// 人工与 Agent 身份类型，以及质量审查角色。
const (
	ActorHuman = "human"
	ActorAgent = "agent"

	RoleQualityReviewer = "quality-reviewer"
)

var (
	ErrAgentCannotApprove = errors.New("quality: agent cannot approve a quality report")
	ErrDigestMismatch     = errors.New("quality: review digest does not match report digest")
	ErrMissingReviewer    = errors.New("quality: human review requires reviewer, role and timestamp")
	ErrInvalidDecision    = errors.New("quality: human review decision must be approved or rejected")
	ErrReportNotFound     = errors.New("quality: report not found")
)

var (
	keyPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

func validSeverity(s Severity) bool {
	switch s {
	case SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow:
		return true
	}
	return false
}

func validStatus(s Status) bool {
	switch s {
	case StatusPass, StatusFail, StatusNotApplicable, StatusSkipped, StatusManualReview, StatusInconclusive:
		return true
	}
	return false
}

// Dimension 是单个质量维度的配置。
type Dimension struct {
	Name         string            `json:"name"`
	Required     bool              `json:"required"`
	Severity     Severity          `json:"severity"`
	Thresholds   map[string]string `json:"thresholds,omitempty"`
	Evidence     []string          `json:"evidence,omitempty"`
	ManualReview bool              `json:"manual_review,omitempty"`
}

// Profile 是一份版本化的质量配置。
type Profile struct {
	Key        string      `json:"key"`
	Version    string      `json:"version"`
	Policy     Policy      `json:"policy"`
	Dimensions []Dimension `json:"dimensions"`
}

// BaseProfile 返回覆盖全部九个基础维度的默认 fail-closed 配置。
func BaseProfile(key string) Profile {
	severity := map[string]Severity{
		experience.QualityFunctional:      SeverityCritical,
		experience.QualityVisual:          SeverityHigh,
		experience.QualityAccessibility:   SeverityCritical,
		experience.QualityPerformance:     SeverityHigh,
		experience.QualityDiscoverability: SeverityHigh,
		experience.QualityContentData:     SeverityHigh,
		experience.QualitySecurityPrivacy: SeverityCritical,
		experience.QualityLocalization:    SeverityHigh,
		experience.QualityResilience:      SeverityHigh,
	}
	dimensions := make([]Dimension, 0, len(experience.BaseQualityDimensions()))
	for _, name := range experience.BaseQualityDimensions() {
		dimensions = append(dimensions, Dimension{Name: name, Required: true, Severity: severity[name]})
	}
	sort.Slice(dimensions, func(i, j int) bool { return dimensions[i].Name < dimensions[j].Name })
	return Profile{Key: key, Version: "1.0.0", Policy: PolicyFailClosed, Dimensions: dimensions}
}

// Dimension 返回指定维度的配置。
func (p Profile) Dimension(name string) (Dimension, bool) {
	for _, dimension := range p.Dimensions {
		if dimension.Name == name {
			return dimension, true
		}
	}
	return Dimension{}, false
}

// RequiredDimensions 返回按名称排序的必需维度。
func (p Profile) RequiredDimensions() []string {
	out := make([]string, 0, len(p.Dimensions))
	for _, d := range p.Dimensions {
		if d.Required {
			out = append(out, d.Name)
		}
	}
	sort.Strings(out)
	return out
}

// Validate 校验 Profile 覆盖全部基础维度且配置合法。
func (p Profile) Validate() error {
	if !keyPattern.MatchString(p.Key) {
		return fmt.Errorf("quality: profile key %q is invalid", p.Key)
	}
	if !versionPattern.MatchString(p.Version) {
		return fmt.Errorf("quality: profile version %q must be semantic version", p.Version)
	}
	switch p.Policy {
	case PolicyFailClosed, PolicyWarn:
	default:
		return fmt.Errorf("quality: unsupported policy %q", p.Policy)
	}
	known := map[string]bool{}
	for _, name := range experience.BaseQualityDimensions() {
		known[name] = true
	}
	seen := map[string]bool{}
	for _, d := range p.Dimensions {
		if !known[d.Name] {
			return fmt.Errorf("quality: unknown dimension %q", d.Name)
		}
		if seen[d.Name] {
			return fmt.Errorf("quality: duplicate dimension %q", d.Name)
		}
		seen[d.Name] = true
		if !validSeverity(d.Severity) {
			return fmt.Errorf("quality: dimension %q has invalid severity %q", d.Name, d.Severity)
		}
		for key, value := range d.Thresholds {
			if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" {
				return fmt.Errorf("quality: dimension %q has empty threshold", d.Name)
			}
		}
	}
	for _, name := range experience.BaseQualityDimensions() {
		if !seen[name] {
			return fmt.Errorf("quality: profile is missing base dimension %q", name)
		}
	}
	return nil
}

// Digest 返回 Profile 的规范化 SHA-256。
func (p Profile) Digest() string {
	clone := p
	clone.Dimensions = append([]Dimension(nil), p.Dimensions...)
	sort.Slice(clone.Dimensions, func(i, j int) bool { return clone.Dimensions[i].Name < clone.Dimensions[j].Name })
	raw, _ := json.Marshal(clone)
	return hashBytes(raw)
}

// EvidenceRef 指向不可变证据（截图、DOM、报告等）。
type EvidenceRef struct {
	Kind        string `json:"kind"`
	Digest      string `json:"digest"`
	Description string `json:"description,omitempty"`
}

// Finding 是一条可复现的质量发现项。
type Finding struct {
	ID               string        `json:"id"`
	Dimension        string        `json:"dimension"`
	Rule             string        `json:"rule"`
	Severity         Severity      `json:"severity"`
	Status           Status        `json:"status"`
	Message          string        `json:"message"`
	Evidence         []EvidenceRef `json:"evidence,omitempty"`
	Evaluator        string        `json:"evaluator"`
	EvaluatorVersion string        `json:"evaluator_version"`
	InputDigest      string        `json:"input_digest"`
}

// EvaluatorRef 记录参与本次评估的 Evaluator 版本。
type EvaluatorRef struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Gate 是 Release Gate 结论。
type Gate struct {
	Passed             bool     `json:"passed"`
	Reasons            []string `json:"reasons,omitempty"`
	BlockingFindings   []string `json:"blocking_findings,omitempty"`
	BlockingDimensions []string `json:"blocking_dimensions,omitempty"`
}

// HumanReview 是独立人类审查事实，不改变 Finding 本身。
type HumanReview struct {
	ReportDigest string    `json:"report_digest"`
	Reviewer     string    `json:"reviewer"`
	Role         string    `json:"role"`
	ActorKind    string    `json:"actor_kind"`
	Decision     string    `json:"decision"`
	Comment      string    `json:"comment,omitempty"`
	ReviewedAt   time.Time `json:"reviewed_at"`
}

// Report 是一次质量评估的可复现输出。
type Report struct {
	ProjectKey         string         `json:"project_key"`
	ProfileKey         string         `json:"profile_key"`
	ProfileVersion     string         `json:"profile_version"`
	ProfileDigest      string         `json:"profile_digest"`
	Policy             Policy         `json:"policy"`
	SourceCommit       string         `json:"source_commit"`
	InputDigest        string         `json:"input_digest"`
	RequiredDimensions []string       `json:"required_dimensions"`
	Evaluators         []EvaluatorRef `json:"evaluators"`
	Findings           []Finding      `json:"findings"`
	Gate               Gate           `json:"gate"`
	GeneratedAt        time.Time      `json:"generated_at"`
	HumanReview        *HumanReview   `json:"human_review,omitempty"`
}

type reportDigestView struct {
	ProjectKey         string         `json:"project_key"`
	ProfileKey         string         `json:"profile_key"`
	ProfileVersion     string         `json:"profile_version"`
	ProfileDigest      string         `json:"profile_digest"`
	Policy             Policy         `json:"policy"`
	SourceCommit       string         `json:"source_commit"`
	InputDigest        string         `json:"input_digest"`
	RequiredDimensions []string       `json:"required_dimensions"`
	Evaluators         []EvaluatorRef `json:"evaluators"`
	Findings           []Finding      `json:"findings"`
}

// Digest 返回报告内容的 SHA-256（不含 GeneratedAt、Gate 与 HumanReview），用于人工审查和 Release 绑定。
func (r Report) Digest() string {
	view := reportDigestView{
		ProjectKey: r.ProjectKey, ProfileKey: r.ProfileKey, ProfileVersion: r.ProfileVersion,
		ProfileDigest: r.ProfileDigest, Policy: r.Policy, SourceCommit: r.SourceCommit,
		InputDigest: r.InputDigest, RequiredDimensions: append([]string(nil), r.RequiredDimensions...),
		Evaluators: append([]EvaluatorRef(nil), r.Evaluators...), Findings: append([]Finding(nil), r.Findings...),
	}
	raw, _ := json.Marshal(view)
	return hashBytes(raw)
}

// NormalizeFinding 填充可复现的 Finding ID（若为空）。
func NormalizeFinding(f Finding) Finding {
	if strings.TrimSpace(f.ID) == "" {
		seed := f.Dimension + "|" + f.Rule + "|" + f.Message + "|" + f.InputDigest
		f.ID = hashBytes([]byte(seed))[:16]
	}
	return f
}

// ValidateHumanReview 校验人工审查身份、角色、精确报告摘要与结论。
func ValidateHumanReview(report Report, review HumanReview) error {
	if review.ActorKind != ActorHuman {
		return ErrAgentCannotApprove
	}
	if strings.TrimSpace(review.Reviewer) == "" || review.Role != RoleQualityReviewer || review.ReviewedAt.IsZero() {
		return ErrMissingReviewer
	}
	if review.ReportDigest != report.Digest() {
		return ErrDigestMismatch
	}
	switch review.Decision {
	case "approved", "rejected":
	default:
		return ErrInvalidDecision
	}
	return nil
}

// ComputeGate 根据报告内容与人工审查结论计算 Release Gate（fail-closed）。
func ComputeGate(report Report, humanApproved bool) Gate {
	gate := Gate{Passed: true}
	reasons := map[string]bool{}
	blockingFindings := map[string]bool{}
	blockingDimensions := map[string]bool{}

	findingsByDimension := map[string][]Finding{}
	for _, f := range report.Findings {
		if !validStatus(f.Status) {
			reasons["unknown finding status "+string(f.Status)] = true
			gate.Passed = false
		}
		findingsByDimension[f.Dimension] = append(findingsByDimension[f.Dimension], f)
	}
	for _, dimension := range report.RequiredDimensions {
		findings := findingsByDimension[dimension]
		if len(findings) == 0 {
			blockingDimensions[dimension] = true
			reasons["dimension "+dimension+" has no evidence"] = true
			gate.Passed = false
			continue
		}
		hasEvidence := false
		for _, f := range findings {
			if f.Status != StatusNotApplicable {
				hasEvidence = true
			}
			switch f.Status {
			case StatusPass:
			case StatusSkipped:
				blockingFindings[f.ID] = true
				blockingDimensions[dimension] = true
				reasons["required test skipped: "+dimension+"/"+f.Rule] = true
				gate.Passed = false
			case StatusInconclusive:
				blockingFindings[f.ID] = true
				blockingDimensions[dimension] = true
				reasons["inconclusive evidence: "+dimension+"/"+f.Rule] = true
				gate.Passed = false
			case StatusManualReview:
				if !humanApproved {
					blockingFindings[f.ID] = true
					blockingDimensions[dimension] = true
					reasons["manual review required: "+dimension+"/"+f.Rule] = true
					gate.Passed = false
				}
			case StatusFail:
				blocking := f.Severity == SeverityCritical ||
					(f.Severity == SeverityHigh && report.Policy != PolicyWarn)
				if blocking {
					blockingFindings[f.ID] = true
					blockingDimensions[dimension] = true
					reasons["failed: "+string(f.Severity)+" "+dimension+"/"+f.Rule] = true
					gate.Passed = false
				}
			}
		}
		if !hasEvidence {
			blockingDimensions[dimension] = true
			reasons["dimension "+dimension+" has no applicable evidence"] = true
			gate.Passed = false
		}
	}
	gate.Reasons = sortedKeys(reasons)
	gate.BlockingFindings = sortedKeys(blockingFindings)
	gate.BlockingDimensions = sortedKeys(blockingDimensions)
	if gate.Passed {
		gate.Reasons = nil
		gate.BlockingFindings = nil
		gate.BlockingDimensions = nil
	}
	return gate
}

// CanonicalDigest 返回任意可 JSON 序列化值的 SHA-256。
func CanonicalDigest(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return hashBytes([]byte(fmt.Sprintf("%v", value)))
	}
	return hashBytes(raw)
}

func hashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
