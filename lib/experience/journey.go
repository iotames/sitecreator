package experience

import (
	"fmt"
	"strings"
)

// Audience 是受众的类型化定义：需求、限制、访问类别与 Locale 范围。
type Audience struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Needs       []string   `json:"needs,omitempty"`
	Constraints []string   `json:"constraints,omitempty"`
	AccessClass string     `json:"access_class,omitempty"`
	Locales     []string   `json:"locales,omitempty"`
	Evidence    []Evidence `json:"evidence,omitempty"`
}

// Validate 校验受众定义。
func (a Audience) Validate() error {
	if !validToken(a.Key) {
		return fmt.Errorf("experience: invalid audience key %q", a.Key)
	}
	if strings.TrimSpace(a.Name) == "" {
		return fmt.Errorf("experience: audience %q has no name", a.Key)
	}
	switch a.AccessClass {
	case "", AccessPublic, AccessAuthenticated, AccessPartner, AccessInternal:
	default:
		return fmt.Errorf("experience: audience %q has unsupported access_class %q", a.Key, a.AccessClass)
	}
	if err := validateStringValues("audience locale", a.Locales, validLocale); err != nil {
		return err
	}
	return validateEvidence(a.Evidence)
}

// Access classes 描述受众的访问类别。
const (
	AccessPublic        = "public"
	AccessAuthenticated = "authenticated"
	AccessPartner       = "partner"
	AccessInternal      = "internal"
)

// Journey 描述用户或机器旅程：Actor、Trigger、有序步骤、决策、替代/失败路径与成功结果。
type Journey struct {
	Key            string               `json:"key"`
	Name           string               `json:"name"`
	Actor          string               `json:"actor"`
	Trigger        string               `json:"trigger"`
	Steps          []string             `json:"steps"`
	SuccessOutcome string               `json:"success_outcome"`
	AudienceKeys   []string             `json:"audience_keys,omitempty"`
	Channels       []Channel            `json:"channels,omitempty"`
	StepBindings   []JourneyStepBinding `json:"step_bindings,omitempty"`
	DecisionPoints []DecisionPoint      `json:"decision_points,omitempty"`
	Alternatives   []AlternativePath    `json:"alternatives,omitempty"`
	FailurePaths   []FailurePath        `json:"failure_paths,omitempty"`
	Outcomes       []MeasuredOutcome    `json:"outcomes,omitempty"`
	Evidence       []Evidence           `json:"evidence,omitempty"`
}

// JourneyStepBinding 把 Journey 的某一步绑定到 Route/Resource/Capability 引用。
type JourneyStepBinding struct {
	Step           int      `json:"step"`
	RouteKeys      []string `json:"route_keys,omitempty"`
	ResourceKeys   []string `json:"resource_keys,omitempty"`
	CapabilityKeys []string `json:"capability_keys,omitempty"`
}

// DecisionPoint 描述旅程中的决策节点。Branches 为下一步或分支名。
type DecisionPoint struct {
	Step     int      `json:"step"`
	Question string   `json:"question"`
	Branches []string `json:"branches"`
}

// AlternativePath 描述替代路径（如跳过、稍后回来）。
type AlternativePath struct {
	Trigger string   `json:"trigger"`
	Steps   []string `json:"steps"`
	Outcome string   `json:"outcome"`
}

// FailurePath 描述失败路径与恢复方式。
type FailurePath struct {
	Trigger  string `json:"trigger"`
	Recovery string `json:"recovery"`
	Outcome  string `json:"outcome"`
}

// MeasuredOutcome 是可衡量的旅程结果。
type MeasuredOutcome struct {
	Name    string `json:"name"`
	Measure string `json:"measure"`
	Target  string `json:"target,omitempty"`
}

// Validate 校验旅程的完整性（不涉及 IA 引用，引用校验在 Blueprint.validateRelations）。
func (j Journey) Validate() error {
	if !validToken(j.Key) {
		return fmt.Errorf("experience: invalid journey key %q", j.Key)
	}
	if strings.TrimSpace(j.Name) == "" ||
		strings.TrimSpace(j.Actor) == "" ||
		strings.TrimSpace(j.Trigger) == "" ||
		strings.TrimSpace(j.SuccessOutcome) == "" ||
		len(j.Steps) == 0 {
		return fmt.Errorf("experience: journey %q is incomplete", j.Key)
	}
	for _, step := range j.Steps {
		if strings.TrimSpace(step) == "" {
			return fmt.Errorf("experience: journey %q contains an empty step", j.Key)
		}
	}
	if err := validateUniqueChannels(j.Channels); err != nil {
		return err
	}
	for _, decision := range j.DecisionPoints {
		if decision.Step < 0 || decision.Step >= len(j.Steps) {
			return fmt.Errorf("experience: journey %q decision point out of range: %d", j.Key, decision.Step)
		}
		if strings.TrimSpace(decision.Question) == "" || len(decision.Branches) < 2 {
			return fmt.Errorf("experience: journey %q decision point requires a question and at least two branches", j.Key)
		}
	}
	for _, alternative := range j.Alternatives {
		if strings.TrimSpace(alternative.Trigger) == "" || strings.TrimSpace(alternative.Outcome) == "" || len(alternative.Steps) == 0 {
			return fmt.Errorf("experience: journey %q alternative path is incomplete", j.Key)
		}
	}
	for _, failure := range j.FailurePaths {
		if strings.TrimSpace(failure.Trigger) == "" || strings.TrimSpace(failure.Recovery) == "" || strings.TrimSpace(failure.Outcome) == "" {
			return fmt.Errorf("experience: journey %q failure path is incomplete", j.Key)
		}
	}
	for _, outcome := range j.Outcomes {
		if strings.TrimSpace(outcome.Name) == "" || strings.TrimSpace(outcome.Measure) == "" {
			return fmt.Errorf("experience: journey %q outcome requires a name and measure", j.Key)
		}
	}
	return validateEvidence(j.Evidence)
}
