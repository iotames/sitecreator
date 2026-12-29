package experience

import (
	"fmt"
	"strings"
)

// CurrentSchemaVersion 是 Blueprint Envelope 当前接受的 schema 版本。
const CurrentSchemaVersion = "1"

// Blueprint 是与渠道无关的数字体验规划契约。
// 领域内容 Schema 与 UI 组件通过 ID/版本引用，不折叠进这个共享对象。
type Blueprint struct {
	SchemaVersion           string                   `json:"schema_version"`
	ProjectKey              string                   `json:"project_key"`
	ExperienceKey           string                   `json:"experience_key"`
	Name                    string                   `json:"name"`
	Kind                    Kind                     `json:"kind"`
	Channels                []Channel                `json:"channels"`
	Locales                 []string                 `json:"locales,omitempty"`
	Environments            []string                 `json:"environments,omitempty"`
	Goals                   []Goal                   `json:"goals"`
	Audiences               []Audience               `json:"audiences"`
	Journeys                []Journey                `json:"journeys"`
	Capabilities            []Capability             `json:"capabilities,omitempty"`
	Constraints             []string                 `json:"constraints,omitempty"`
	Components              []ComponentRequirement   `json:"components,omitempty"`
	InformationArchitecture *InformationArchitecture `json:"information_architecture,omitempty"`
	DesignSystem            *DesignSystem            `json:"design_system,omitempty"`
	Integrations            []IntegrationRequirement `json:"integrations,omitempty"`
	Quality                 *QualityProfile          `json:"quality,omitempty"`
	Acceptance              []AcceptanceCase         `json:"acceptance,omitempty"`
	Evidence                []Evidence               `json:"evidence,omitempty"`
}

// Goal expresses an outcome, not an implementation task.
type Goal struct {
	Key         string `json:"key"`
	Description string `json:"description"`
	Measure     string `json:"measure,omitempty"`
}

// Capability is a versioned reference to an independently governed capability pack.
type Capability struct {
	Key     string `json:"key"`
	Version string `json:"version"`
}

// Validate 校验业务完整性（区别于 ValidateSchema 的结构校验）。
func (b Blueprint) Validate(catalog *Catalog) error {
	if b.SchemaVersion != CurrentSchemaVersion {
		return fmt.Errorf("experience: unsupported blueprint schema version %q", b.SchemaVersion)
	}
	if !validToken(b.ProjectKey) || !validToken(b.ExperienceKey) {
		return fmt.Errorf("experience: project_key and experience_key must be lower-case tokens")
	}
	if strings.TrimSpace(b.Name) == "" {
		return fmt.Errorf("experience: name is required")
	}
	if _, ok := catalog.Lookup(b.Kind); !ok {
		return fmt.Errorf("experience: unknown experience kind %q", b.Kind)
	}
	if len(b.Channels) == 0 {
		return fmt.Errorf("experience: at least one delivery channel is required")
	}
	if err := validateUniqueChannels(b.Channels); err != nil {
		return err
	}
	if err := validateStringValues("locale", b.Locales, validLocale); err != nil {
		return err
	}
	if err := validateUniqueTokens("environment", b.Environments); err != nil {
		return err
	}
	if len(b.Goals) == 0 {
		return fmt.Errorf("experience: at least one measurable goal is required")
	}
	if len(b.Audiences) == 0 {
		return fmt.Errorf("experience: at least one audience is required")
	}
	if err := validateKeys("goal", goalKeys(b.Goals)); err != nil {
		return err
	}
	if err := validateKeys("audience", audienceKeys(b.Audiences)); err != nil {
		return err
	}
	if err := validateKeys("journey", journeyKeys(b.Journeys)); err != nil {
		return err
	}
	for _, goal := range b.Goals {
		if strings.TrimSpace(goal.Description) == "" || strings.TrimSpace(goal.Measure) == "" {
			return fmt.Errorf("experience: goal %q requires a description and measure", goal.Key)
		}
	}
	for _, audience := range b.Audiences {
		if err := audience.Validate(); err != nil {
			return err
		}
	}
	for _, journey := range b.Journeys {
		if err := journey.Validate(); err != nil {
			return err
		}
	}
	for _, capability := range b.Capabilities {
		if !validToken(capability.Key) || strings.TrimSpace(capability.Version) == "" {
			return fmt.Errorf("experience: capability references require a valid key and version")
		}
	}
	if err := validateEvidence(b.Evidence); err != nil {
		return err
	}
	if err := b.validateRelations(); err != nil {
		return err
	}
	if err := ensureNoSecretMaterialJSON(b); err != nil {
		return err
	}
	return nil
}

func validateUniqueChannels(channels []Channel) error {
	seen := make(map[Channel]bool, len(channels))
	for _, channel := range channels {
		if !validChannel(channel) {
			return fmt.Errorf("experience: unsupported channel %q", channel)
		}
		if seen[channel] {
			return fmt.Errorf("experience: duplicate channel %q", channel)
		}
		seen[channel] = true
	}
	return nil
}

func validateKeys(kind string, keys []string) error {
	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		if !validToken(key) {
			return fmt.Errorf("experience: invalid %s key %q", kind, key)
		}
		if seen[key] {
			return fmt.Errorf("experience: duplicate %s key %q", kind, key)
		}
		seen[key] = true
	}
	return nil
}

func validateUniqueTokens(kind string, values []string) error {
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if !validToken(value) {
			return fmt.Errorf("experience: invalid %s %q", kind, value)
		}
		if seen[value] {
			return fmt.Errorf("experience: duplicate %s %q", kind, value)
		}
		seen[value] = true
	}
	return nil
}

func validateStringValues(kind string, values []string, valid func(string) bool) error {
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if !valid(value) {
			return fmt.Errorf("experience: invalid %s %q", kind, value)
		}
		if seen[value] {
			return fmt.Errorf("experience: duplicate %s %q", kind, value)
		}
		seen[value] = true
	}
	return nil
}

func goalKeys(items []Goal) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	return keys
}

func audienceKeys(items []Audience) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	return keys
}

func journeyKeys(items []Journey) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	return keys
}

// validateRelations 校验跨章节引用：旅程→IA/Capability、组件需求→DesignSystem、验收→旅程/目标。
func (b Blueprint) validateRelations() error {
	journeySet := make(map[string]bool, len(b.Journeys))
	for _, journey := range b.Journeys {
		journeySet[journey.Key] = true
	}
	audienceSet := make(map[string]bool, len(b.Audiences))
	for _, audience := range b.Audiences {
		audienceSet[audience.Key] = true
	}
	capabilitySet := make(map[string]bool, len(b.Capabilities))
	for _, capability := range b.Capabilities {
		capabilitySet[capability.Key] = true
	}
	routeSet := map[string]bool{}
	resourceSet := map[string]bool{}
	if b.InformationArchitecture != nil {
		routeSet = routeKeySet(b.InformationArchitecture.Routes)
		resourceSet = resourceKeySet(b.InformationArchitecture.Resources)
	}
	for _, journey := range b.Journeys {
		for _, audienceKey := range journey.AudienceKeys {
			if !audienceSet[audienceKey] {
				return fmt.Errorf("experience: journey %q references unknown audience %q", journey.Key, audienceKey)
			}
		}
		for _, binding := range journey.StepBindings {
			if binding.Step < 0 || binding.Step >= len(journey.Steps) {
				return fmt.Errorf("experience: journey %q step binding out of range: %d", journey.Key, binding.Step)
			}
			for _, key := range binding.RouteKeys {
				if !routeSet[key] {
					return fmt.Errorf("experience: journey %q references unknown route %q", journey.Key, key)
				}
			}
			for _, key := range binding.ResourceKeys {
				if !resourceSet[key] {
					return fmt.Errorf("experience: journey %q references unknown resource %q", journey.Key, key)
				}
			}
			for _, key := range binding.CapabilityKeys {
				if !capabilitySet[key] {
					return fmt.Errorf("experience: journey %q references unknown capability %q", journey.Key, key)
				}
			}
		}
	}
	if b.InformationArchitecture != nil {
		if err := validateInformationArchitecture(*b.InformationArchitecture, journeySet, capabilitySet, b.Channels, b.Locales); err != nil {
			return err
		}
		for _, journey := range b.Journeys {
			if len(journey.StepBindings) == 0 {
				return fmt.Errorf("experience: journey %q must bind at least one step to an information route or resource", journey.Key)
			}
			if len(journey.FailurePaths) == 0 && len(journey.Alternatives) == 0 {
				return fmt.Errorf("experience: journey %q requires at least one failure or alternative path", journey.Key)
			}
		}
	}
	if b.DesignSystem != nil {
		if err := b.DesignSystem.Validate(); err != nil {
			return err
		}
		for _, requirement := range b.Components {
			if !validToken(requirement.Key) || strings.TrimSpace(requirement.Version) == "" {
				return fmt.Errorf("experience: component requirement requires a valid key and version")
			}
			component, ok := b.DesignSystem.Component(requirement.Key)
			if !ok {
				return fmt.Errorf("experience: component requirement %q is not defined in design system", requirement.Key)
			}
			if !compatibleVersion(requirement.Version, component.Version) {
				return fmt.Errorf("experience: component %q requirement version %q is incompatible with manifest %q", requirement.Key, requirement.Version, component.Version)
			}
		}
	}
	for _, integration := range b.Integrations {
		if err := integration.Validate(capabilitySet); err != nil {
			return err
		}
	}
	if b.Quality != nil {
		if err := b.Quality.Validate(); err != nil {
			return err
		}
	}
	if len(b.Acceptance) > 0 {
		if err := validateAcceptance(b.Acceptance, journeySet, goalKeys(b.Goals)); err != nil {
			return err
		}
	}
	return nil
}
