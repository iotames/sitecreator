package experience

import (
	"encoding/json"
	"sort"
)

// ChangeKind 是结构化 Diff 的变更类型。
type ChangeKind string

const (
	ChangeAdded   ChangeKind = "added"
	ChangeRemoved ChangeKind = "removed"
	ChangeChanged ChangeKind = "changed"
)

// SectionChange 是某个章节中一个条目的变更。
type SectionChange struct {
	Section string     `json:"section"`
	Key     string     `json:"key"`
	Change  ChangeKind `json:"change"`
	Before  any        `json:"before,omitempty"`
	After   any        `json:"after,omitempty"`
}

// BlueprintDiff 是两个 Blueprint 版本的结构化差异。
type BlueprintDiff struct {
	Changes []SectionChange `json:"changes"`
}

// Empty 表示两个 Blueprint 在规范化后等价。
func (d BlueprintDiff) Empty() bool { return len(d.Changes) == 0 }

// DiffBlueprints 对目标、Audience、Journey、Route、Schema、Token、集成、质量和验收生成结构化 Diff。
func DiffBlueprints(before, after Blueprint) (BlueprintDiff, error) {
	normalizedBefore, normalizedAfter := Normalize(before), Normalize(after)
	diff := BlueprintDiff{}
	diffKeyed := func(section string, left, right map[string]string) error {
		keys := make(map[string]bool, len(left)+len(right))
		for key := range left {
			keys[key] = true
		}
		for key := range right {
			keys[key] = true
		}
		ordered := make([]string, 0, len(keys))
		for key := range keys {
			ordered = append(ordered, key)
		}
		sort.Strings(ordered)
		for _, key := range ordered {
			leftValue, leftOK := left[key]
			rightValue, rightOK := right[key]
			switch {
			case leftOK && !rightOK:
				diff.Changes = append(diff.Changes, SectionChange{Section: section, Key: key, Change: ChangeRemoved, Before: decodeJSONValue(leftValue)})
			case !leftOK && rightOK:
				diff.Changes = append(diff.Changes, SectionChange{Section: section, Key: key, Change: ChangeAdded, After: decodeJSONValue(rightValue)})
			case leftValue != rightValue:
				diff.Changes = append(diff.Changes, SectionChange{Section: section, Key: key, Change: ChangeChanged, Before: decodeJSONValue(leftValue), After: decodeJSONValue(rightValue)})
			}
		}
		return nil
	}
	encode := func(value any) string {
		raw, _ := json.Marshal(value)
		return string(raw)
	}

	_ = diffKeyed("envelope", map[string]string{
		"identity":     encode([]any{normalizedBefore.ProjectKey, normalizedBefore.ExperienceKey, normalizedBefore.Name, normalizedBefore.Kind}),
		"channels":     encode(normalizedBefore.Channels),
		"locales":      encode(normalizedBefore.Locales),
		"environments": encode(normalizedBefore.Environments),
		"constraints":  encode(normalizedBefore.Constraints),
	}, map[string]string{
		"identity":     encode([]any{normalizedAfter.ProjectKey, normalizedAfter.ExperienceKey, normalizedAfter.Name, normalizedAfter.Kind}),
		"channels":     encode(normalizedAfter.Channels),
		"locales":      encode(normalizedAfter.Locales),
		"environments": encode(normalizedAfter.Environments),
		"constraints":  encode(normalizedAfter.Constraints),
	})

	leftGoals, rightGoals := map[string]string{}, map[string]string{}
	for _, item := range normalizedBefore.Goals {
		leftGoals[item.Key] = encode(item)
	}
	for _, item := range normalizedAfter.Goals {
		rightGoals[item.Key] = encode(item)
	}
	_ = diffKeyed("goals", leftGoals, rightGoals)

	leftAudiences, rightAudiences := map[string]string{}, map[string]string{}
	for _, item := range normalizedBefore.Audiences {
		leftAudiences[item.Key] = encode(item)
	}
	for _, item := range normalizedAfter.Audiences {
		rightAudiences[item.Key] = encode(item)
	}
	_ = diffKeyed("audiences", leftAudiences, rightAudiences)

	leftJourneys, rightJourneys := map[string]string{}, map[string]string{}
	for _, item := range normalizedBefore.Journeys {
		leftJourneys[item.Key] = encode(item)
	}
	for _, item := range normalizedAfter.Journeys {
		rightJourneys[item.Key] = encode(item)
	}
	_ = diffKeyed("journeys", leftJourneys, rightJourneys)

	leftCapabilities, rightCapabilities := map[string]string{}, map[string]string{}
	for _, item := range normalizedBefore.Capabilities {
		leftCapabilities[item.Key] = encode(item)
	}
	for _, item := range normalizedAfter.Capabilities {
		rightCapabilities[item.Key] = encode(item)
	}
	_ = diffKeyed("capabilities", leftCapabilities, rightCapabilities)

	leftComponents, rightComponents := map[string]string{}, map[string]string{}
	for _, item := range normalizedBefore.Components {
		leftComponents[item.Key] = encode(item)
	}
	for _, item := range normalizedAfter.Components {
		rightComponents[item.Key] = encode(item)
	}
	_ = diffKeyed("components", leftComponents, rightComponents)

	leftRoutes, rightRoutes := map[string]string{}, map[string]string{}
	leftResources, rightResources := map[string]string{}, map[string]string{}
	leftNavigation, rightNavigation := map[string]string{}, map[string]string{}
	leftSearch, rightSearch := map[string]string{}, map[string]string{}
	leftExternal, rightExternal := map[string]string{}, map[string]string{}
	if normalizedBefore.InformationArchitecture != nil {
		for _, item := range normalizedBefore.InformationArchitecture.Routes {
			leftRoutes[item.Key] = encode(item)
		}
		for _, item := range normalizedBefore.InformationArchitecture.Resources {
			leftResources[item.Key] = encode(item)
		}
		for _, item := range normalizedBefore.InformationArchitecture.Navigation {
			leftNavigation[item.Key] = encode(item)
		}
		for _, item := range normalizedBefore.InformationArchitecture.SearchSurfaces {
			leftSearch[item.Key] = encode(item)
		}
		for _, item := range normalizedBefore.InformationArchitecture.ExternalTargets {
			leftExternal[item.Key] = encode(item)
		}
	}
	if normalizedAfter.InformationArchitecture != nil {
		for _, item := range normalizedAfter.InformationArchitecture.Routes {
			rightRoutes[item.Key] = encode(item)
		}
		for _, item := range normalizedAfter.InformationArchitecture.Resources {
			rightResources[item.Key] = encode(item)
		}
		for _, item := range normalizedAfter.InformationArchitecture.Navigation {
			rightNavigation[item.Key] = encode(item)
		}
		for _, item := range normalizedAfter.InformationArchitecture.SearchSurfaces {
			rightSearch[item.Key] = encode(item)
		}
		for _, item := range normalizedAfter.InformationArchitecture.ExternalTargets {
			rightExternal[item.Key] = encode(item)
		}
	}
	_ = diffKeyed("routes", leftRoutes, rightRoutes)
	_ = diffKeyed("resources", leftResources, rightResources)
	_ = diffKeyed("navigation", leftNavigation, rightNavigation)
	_ = diffKeyed("search_surfaces", leftSearch, rightSearch)
	_ = diffKeyed("external_targets", leftExternal, rightExternal)

	leftTokens, rightTokens := map[string]string{}, map[string]string{}
	if normalizedBefore.DesignSystem != nil {
		for group, values := range normalizedBefore.DesignSystem.Tokens.Groups() {
			for name, value := range values {
				leftTokens[group+"."+name] = encode(value)
			}
		}
	}
	if normalizedAfter.DesignSystem != nil {
		for group, values := range normalizedAfter.DesignSystem.Tokens.Groups() {
			for name, value := range values {
				rightTokens[group+"."+name] = encode(value)
			}
		}
	}
	_ = diffKeyed("design_tokens", leftTokens, rightTokens)

	leftDesignComponents, rightDesignComponents := map[string]string{}, map[string]string{}
	if normalizedBefore.DesignSystem != nil {
		for _, item := range normalizedBefore.DesignSystem.Components {
			leftDesignComponents[item.Key] = encode(item)
		}
	}
	if normalizedAfter.DesignSystem != nil {
		for _, item := range normalizedAfter.DesignSystem.Components {
			rightDesignComponents[item.Key] = encode(item)
		}
	}
	_ = diffKeyed("design_components", leftDesignComponents, rightDesignComponents)

	leftIntegrations, rightIntegrations := map[string]string{}, map[string]string{}
	for _, item := range normalizedBefore.Integrations {
		leftIntegrations[item.Key] = encode(item)
	}
	for _, item := range normalizedAfter.Integrations {
		rightIntegrations[item.Key] = encode(item)
	}
	_ = diffKeyed("integrations", leftIntegrations, rightIntegrations)

	leftQuality, rightQuality := map[string]string{}, map[string]string{}
	if normalizedBefore.Quality != nil {
		leftQuality["profile"] = encode([]any{normalizedBefore.Quality.ProfileKey, normalizedBefore.Quality.Policy})
		for _, item := range normalizedBefore.Quality.Dimensions {
			leftQuality["dimension."+item.Name] = encode(item)
		}
	}
	if normalizedAfter.Quality != nil {
		rightQuality["profile"] = encode([]any{normalizedAfter.Quality.ProfileKey, normalizedAfter.Quality.Policy})
		for _, item := range normalizedAfter.Quality.Dimensions {
			rightQuality["dimension."+item.Name] = encode(item)
		}
	}
	_ = diffKeyed("quality", leftQuality, rightQuality)

	leftAcceptance, rightAcceptance := map[string]string{}, map[string]string{}
	for _, item := range normalizedBefore.Acceptance {
		leftAcceptance[item.Key] = encode(item)
	}
	for _, item := range normalizedAfter.Acceptance {
		rightAcceptance[item.Key] = encode(item)
	}
	_ = diffKeyed("acceptance", leftAcceptance, rightAcceptance)

	leftEvidence, rightEvidence := map[string]string{}, map[string]string{}
	for _, item := range normalizedBefore.Evidence {
		leftEvidence[item.Source+"|"+item.Reference] = encode(item)
	}
	for _, item := range normalizedAfter.Evidence {
		rightEvidence[item.Source+"|"+item.Reference] = encode(item)
	}
	_ = diffKeyed("evidence", leftEvidence, rightEvidence)
	return diff, nil
}

func decodeJSONValue(raw string) any {
	var value any
	if raw == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return raw
	}
	return value
}
