package experience

import (
	"fmt"
	"strings"
)

// 质量维度：功能、视觉、无障碍、性能、可发现性、内容/数据、安全/隐私、本地化、韧性。
const (
	QualityFunctional      = "functional"
	QualityVisual          = "visual"
	QualityAccessibility   = "accessibility"
	QualityPerformance     = "performance"
	QualityDiscoverability = "discoverability"
	QualityContentData     = "content_data"
	QualitySecurityPrivacy = "security_privacy"
	QualityLocalization    = "localization"
	QualityResilience      = "resilience"
)

// BaseQualityDimensions 是基础质量配置必须覆盖的维度。
func BaseQualityDimensions() []string {
	return []string{
		QualityAccessibility,
		QualityContentData,
		QualityDiscoverability,
		QualityFunctional,
		QualityLocalization,
		QualityPerformance,
		QualityResilience,
		QualitySecurityPrivacy,
		QualityVisual,
	}
}

// QualityProfile 是项目质量配置：必需维度与策略阈值。
type QualityProfile struct {
	ProfileKey string             `json:"profile_key"`
	Policy     string             `json:"policy,omitempty"`
	Dimensions []QualityDimension `json:"dimensions"`
}

// QualityDimension 是单个质量维度配置。
type QualityDimension struct {
	Name      string `json:"name"`
	Required  bool   `json:"required"`
	Threshold string `json:"threshold,omitempty"`
	Rule      string `json:"rule,omitempty"`
}

// BaseQualityProfile 返回覆盖九个基础维度的默认 fail-closed 配置。
func BaseQualityProfile() *QualityProfile {
	dimensions := make([]QualityDimension, 0, len(BaseQualityDimensions()))
	for _, name := range BaseQualityDimensions() {
		dimensions = append(dimensions, QualityDimension{Name: name, Required: true})
	}
	return &QualityProfile{ProfileKey: "base", Policy: "fail_closed", Dimensions: dimensions}
}

// Validate 校验质量配置覆盖全部基础维度且无未知维度。
func (p QualityProfile) Validate() error {
	if !validToken(p.ProfileKey) {
		return fmt.Errorf("experience: quality profile requires a valid profile_key")
	}
	switch p.Policy {
	case "", "fail_closed", "warn":
	default:
		return fmt.Errorf("experience: quality policy %q is not supported", p.Policy)
	}
	known := make(map[string]bool, len(BaseQualityDimensions()))
	for _, name := range BaseQualityDimensions() {
		known[name] = true
	}
	seen := make(map[string]bool, len(p.Dimensions))
	for _, dimension := range p.Dimensions {
		if !known[dimension.Name] {
			return fmt.Errorf("experience: unknown quality dimension %q", dimension.Name)
		}
		if seen[dimension.Name] {
			return fmt.Errorf("experience: duplicate quality dimension %q", dimension.Name)
		}
		seen[dimension.Name] = true
	}
	for _, name := range BaseQualityDimensions() {
		if !seen[name] {
			return fmt.Errorf("experience: quality profile is missing required dimension %q", name)
		}
	}
	return nil
}

// 验收模式与证据类型。
const (
	AcceptanceAutomated = "automated"
	AcceptanceManual    = "manual"
)

// AcceptanceCase 是可追溯的验收用例。
type AcceptanceCase struct {
	Key               string   `json:"key"`
	Title             string   `json:"title"`
	Requirement       string   `json:"requirement,omitempty"`
	JourneyKeys       []string `json:"journey_keys,omitempty"`
	GoalKeys          []string `json:"goal_keys,omitempty"`
	QualityDimensions []string `json:"quality_dimensions,omitempty"`
	Preconditions     []string `json:"preconditions,omitempty"`
	Steps             []string `json:"steps"`
	Expected          []string `json:"expected"`
	EvidenceTypes     []string `json:"evidence_types"`
	Mode              string   `json:"mode"`
}

var evidenceTypes = map[string]bool{
	"screenshot": true, "dom": true, "network": true, "accessibility": true,
	"performance": true, "seo": true, "content": true, "manual_review": true, "log": true,
}

func validateAcceptance(cases []AcceptanceCase, journeySet map[string]bool, goalList []string) error {
	goalSet := make(map[string]bool, len(goalList))
	for _, key := range goalList {
		goalSet[key] = true
	}
	if err := validateKeys("acceptance case", acceptanceKeys(cases)); err != nil {
		return err
	}
	covered := make(map[string]bool)
	for _, item := range cases {
		if strings.TrimSpace(item.Title) == "" || len(item.Steps) == 0 || len(item.Expected) == 0 || len(item.EvidenceTypes) == 0 {
			return fmt.Errorf("experience: acceptance case %q is incomplete", item.Key)
		}
		switch item.Mode {
		case AcceptanceAutomated, AcceptanceManual:
		default:
			return fmt.Errorf("experience: acceptance case %q has unsupported mode %q", item.Key, item.Mode)
		}
		for _, evidenceType := range item.EvidenceTypes {
			if !evidenceTypes[evidenceType] {
				return fmt.Errorf("experience: acceptance case %q has unsupported evidence type %q", item.Key, evidenceType)
			}
		}
		for _, key := range item.JourneyKeys {
			if !journeySet[key] {
				return fmt.Errorf("experience: acceptance case %q references unknown journey %q", item.Key, key)
			}
			covered[key] = true
		}
		for _, key := range item.GoalKeys {
			if !goalSet[key] {
				return fmt.Errorf("experience: acceptance case %q references unknown goal %q", item.Key, key)
			}
		}
	}
	for key := range journeySet {
		if !covered[key] {
			return fmt.Errorf("experience: journey %q is not bound to any acceptance case", key)
		}
	}
	return nil
}

func acceptanceKeys(items []AcceptanceCase) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Key)
	}
	return out
}

// PlanItem 是从 Blueprint 推导出的实施工作项。
type PlanItem struct {
	Area           string   `json:"area"`
	Key            string   `json:"key"`
	Action         string   `json:"action"`
	DependsOn      []string `json:"depends_on,omitempty"`
	AcceptanceKeys []string `json:"acceptance_keys,omitempty"`
}

// ImplementationPlan 从 Blueprint 生成确定顺序的实施计划骨架。
func (b Blueprint) ImplementationPlan() []PlanItem {
	items := make([]PlanItem, 0)
	if b.DesignSystem != nil {
		items = append(items, PlanItem{Area: "design_system", Key: b.DesignSystem.Version, Action: "freeze design tokens"})
	}
	for _, requirement := range b.Components {
		items = append(items, PlanItem{Area: "component", Key: requirement.Key + "@" + requirement.Version, Action: "implement component manifest"})
	}
	if b.InformationArchitecture != nil {
		for _, route := range b.InformationArchitecture.Routes {
			items = append(items, PlanItem{Area: "route", Key: route.Key, Action: "implement route " + route.Path})
		}
	}
	for _, integration := range b.Integrations {
		items = append(items, PlanItem{Area: "integration", Key: integration.Key, Action: "implement integration " + integration.Direction})
	}
	for _, acceptance := range b.Acceptance {
		items = append(items, PlanItem{Area: "acceptance", Key: acceptance.Key, Action: "verify acceptance case (" + acceptance.Mode + ")", AcceptanceKeys: []string{acceptance.Key}})
	}
	return items
}
