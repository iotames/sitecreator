package experience

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// validLocale 接受 BCP 47 风格的小写/区域写法，如 zh-CN、en、pt_BR。
func validLocale(value string) bool {
	if value == "" || len(value) > 35 {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// Normalize 返回一份规范化的 Blueprint 副本：实体按 Key 排序、集合引用排序，
// 有序语义字段（Journey.Steps、Acceptance.Steps）保持原顺序。
func Normalize(b Blueprint) Blueprint {
	raw, err := json.Marshal(b)
	if err != nil {
		return b
	}
	var out Blueprint
	if err := json.Unmarshal(raw, &out); err != nil {
		return b
	}
	sort.Strings(out.Locales)
	sort.Strings(out.Environments)
	sort.Strings(out.Constraints)
	out.Channels = sortedChannels(out.Channels)
	sort.Slice(out.Goals, func(i, j int) bool { return out.Goals[i].Key < out.Goals[j].Key })
	sort.Slice(out.Audiences, func(i, j int) bool { return out.Audiences[i].Key < out.Audiences[j].Key })
	for i := range out.Audiences {
		audience := &out.Audiences[i]
		sort.Strings(audience.Needs)
		sort.Strings(audience.Constraints)
		sort.Strings(audience.Locales)
		audience.Evidence = sortedEvidence(audience.Evidence)
	}
	sort.Slice(out.Journeys, func(i, j int) bool { return out.Journeys[i].Key < out.Journeys[j].Key })
	for i := range out.Journeys {
		journey := &out.Journeys[i]
		journey.AudienceKeys = sortedCopy(journey.AudienceKeys)
		journey.Channels = sortedChannels(journey.Channels)
		sort.Slice(journey.StepBindings, func(a, b int) bool { return journey.StepBindings[a].Step < journey.StepBindings[b].Step })
		for j := range journey.StepBindings {
			binding := &journey.StepBindings[j]
			binding.RouteKeys = sortedCopy(binding.RouteKeys)
			binding.ResourceKeys = sortedCopy(binding.ResourceKeys)
			binding.CapabilityKeys = sortedCopy(binding.CapabilityKeys)
		}
		sort.Slice(journey.DecisionPoints, func(a, b int) bool { return journey.DecisionPoints[a].Step < journey.DecisionPoints[b].Step })
		sort.Slice(journey.Outcomes, func(a, b int) bool { return journey.Outcomes[a].Name < journey.Outcomes[b].Name })
		journey.Evidence = sortedEvidence(journey.Evidence)
	}
	sort.Slice(out.Capabilities, func(i, j int) bool { return out.Capabilities[i].Key < out.Capabilities[j].Key })
	sort.Slice(out.Components, func(i, j int) bool { return out.Components[i].Key < out.Components[j].Key })
	if out.InformationArchitecture != nil {
		ia := out.InformationArchitecture
		sort.Slice(ia.Routes, func(i, j int) bool { return ia.Routes[i].Key < ia.Routes[j].Key })
		for i := range ia.Routes {
			ia.Routes[i].JourneyKeys = sortedCopy(ia.Routes[i].JourneyKeys)
			ia.Routes[i].Locales = sortedCopy(ia.Routes[i].Locales)
		}
		sort.Slice(ia.Resources, func(i, j int) bool { return ia.Resources[i].Key < ia.Resources[j].Key })
		sort.Slice(ia.Navigation, func(i, j int) bool { return ia.Navigation[i].Key < ia.Navigation[j].Key })
		for i := range ia.Navigation {
			ia.Navigation[i].RouteKeys = sortedCopy(ia.Navigation[i].RouteKeys)
		}
		sort.Slice(ia.SearchSurfaces, func(i, j int) bool { return ia.SearchSurfaces[i].Key < ia.SearchSurfaces[j].Key })
		for i := range ia.SearchSurfaces {
			ia.SearchSurfaces[i].RouteKeys = sortedCopy(ia.SearchSurfaces[i].RouteKeys)
			ia.SearchSurfaces[i].ResourceKeys = sortedCopy(ia.SearchSurfaces[i].ResourceKeys)
			ia.SearchSurfaces[i].Fields = sortedCopy(ia.SearchSurfaces[i].Fields)
		}
		sort.Slice(ia.ExternalTargets, func(i, j int) bool { return ia.ExternalTargets[i].Key < ia.ExternalTargets[j].Key })
	}
	if out.DesignSystem != nil {
		sort.Slice(out.DesignSystem.Components, func(i, j int) bool {
			return out.DesignSystem.Components[i].Key < out.DesignSystem.Components[j].Key
		})
		for i := range out.DesignSystem.Components {
			component := &out.DesignSystem.Components[i]
			component.States = sortedCopy(component.States)
			component.TokenRefs = sortedCopy(component.TokenRefs)
			sort.Slice(component.Slots, func(a, b int) bool { return component.Slots[a].Name < component.Slots[b].Name })
			for a := range component.Slots {
				component.Slots[a].AllowedComponents = sortedCopy(component.Slots[a].AllowedComponents)
			}
			sort.Slice(component.Properties, func(a, b int) bool { return component.Properties[a].Name < component.Properties[b].Name })
			sort.Slice(component.Variants, func(a, b int) bool { return component.Variants[a].Name < component.Variants[b].Name })
		}
		out.DesignSystem.Evidence = sortedEvidence(out.DesignSystem.Evidence)
	}
	sort.Slice(out.Integrations, func(i, j int) bool { return out.Integrations[i].Key < out.Integrations[j].Key })
	for i := range out.Integrations {
		out.Integrations[i].AuthScopes = sortedCopy(out.Integrations[i].AuthScopes)
		out.Integrations[i].Operations = sortedCopy(out.Integrations[i].Operations)
		out.Integrations[i].DataCategories = sortedCopy(out.Integrations[i].DataCategories)
	}
	if out.Quality != nil {
		sort.Slice(out.Quality.Dimensions, func(i, j int) bool {
			return out.Quality.Dimensions[i].Name < out.Quality.Dimensions[j].Name
		})
	}
	sort.Slice(out.Acceptance, func(i, j int) bool { return out.Acceptance[i].Key < out.Acceptance[j].Key })
	for i := range out.Acceptance {
		out.Acceptance[i].JourneyKeys = sortedCopy(out.Acceptance[i].JourneyKeys)
		out.Acceptance[i].GoalKeys = sortedCopy(out.Acceptance[i].GoalKeys)
		out.Acceptance[i].QualityDimensions = sortedCopy(out.Acceptance[i].QualityDimensions)
		out.Acceptance[i].EvidenceTypes = sortedCopy(out.Acceptance[i].EvidenceTypes)
	}
	out.Evidence = sortedEvidence(out.Evidence)
	return out
}

func sortedCopy(values []string) []string {
	if len(values) == 0 {
		return values
	}
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

func sortedChannels(values []Channel) []Channel {
	if len(values) == 0 {
		return values
	}
	out := append([]Channel(nil), values...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func sortedEvidence(values []Evidence) []Evidence {
	if len(values) == 0 {
		return values
	}
	out := append([]Evidence(nil), values...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		if out[i].Reference != out[j].Reference {
			return out[i].Reference < out[j].Reference
		}
		return out[i].Status < out[j].Status
	})
	return out
}

// CanonicalJSON 返回规范化 Blueprint 的确定性 JSON（Map Key 由 encoding/json 排序）。
func CanonicalJSON(b Blueprint) ([]byte, error) {
	return json.Marshal(Normalize(b))
}

// Digest 计算规范化 Blueprint 的 SHA-256 十六进制摘要。
func (b Blueprint) Digest() (string, error) {
	canonical, err := CanonicalJSON(b)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

// DigestBlueprintJSON 解析原始 JSON、规范化后返回摘要。
func DigestBlueprintJSON(raw []byte) (string, error) {
	var blueprint Blueprint
	if err := json.Unmarshal(raw, &blueprint); err != nil {
		return "", err
	}
	return blueprint.Digest()
}
