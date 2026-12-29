package experience

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// DesignSystem 是一套带版本的语义 Token 与组件契约，与具体站点模板无关。
type DesignSystem struct {
	Version    string              `json:"version"`
	Tokens     TokenSet            `json:"tokens"`
	Components []ComponentContract `json:"components,omitempty"`
	Evidence   []Evidence          `json:"evidence,omitempty"`
}

// TokenSet 为全局品牌 Token；组件局部默认值放在 ComponentContract.Defaults。
type TokenSet struct {
	Color      map[string]string `json:"color,omitempty"`
	Typography map[string]string `json:"typography,omitempty"`
	Spacing    map[string]string `json:"spacing,omitempty"`
	Size       map[string]string `json:"size,omitempty"`
	Border     map[string]string `json:"border,omitempty"`
	ZIndex     map[string]string `json:"z_index,omitempty"`
	Motion     map[string]string `json:"motion,omitempty"`
	Breakpoint map[string]string `json:"breakpoint,omitempty"`
}

var tokenGroups = map[string]map[string]string{
	"color":      nil,
	"typography": nil,
	"spacing":    nil,
	"size":       nil,
	"border":     nil,
	"z_index":    nil,
	"motion":     nil,
	"breakpoint": nil,
}

// Groups 返回确定顺序的 Token 分组视图。
func (t TokenSet) Groups() map[string]map[string]string {
	return map[string]map[string]string{
		"color":      t.Color,
		"typography": t.Typography,
		"spacing":    t.Spacing,
		"size":       t.Size,
		"border":     t.Border,
		"z_index":    t.ZIndex,
		"motion":     t.Motion,
		"breakpoint": t.Breakpoint,
	}
}

// Lookup 解析 "group.name" 形式的 Token 引用。
func (t TokenSet) Lookup(reference string) (string, bool) {
	group, name, ok := strings.Cut(reference, ".")
	if !ok || group == "" || name == "" {
		return "", false
	}
	values, ok := t.Groups()[group]
	if !ok {
		return "", false
	}
	value, ok := values[name]
	return value, ok
}

// ComponentContract 定义组件身份/版本、Slots、Variants、Properties、States、无障碍与响应式行为。
type ComponentContract struct {
	Key           string                `json:"key"`
	Version       string                `json:"version"`
	Slots         []ComponentSlot       `json:"slots,omitempty"`
	Variants      []ComponentVariant    `json:"variants,omitempty"`
	Properties    []ComponentProperty   `json:"properties,omitempty"`
	States        []string              `json:"states,omitempty"`
	Defaults      map[string]string     `json:"defaults,omitempty"`
	TokenRefs     []string              `json:"token_refs,omitempty"`
	Accessibility AccessibilityContract `json:"accessibility"`
	Responsive    []ResponsiveRule      `json:"responsive,omitempty"`
}

// ComponentSlot 是可插入子组件的位置。
type ComponentSlot struct {
	Name              string   `json:"name"`
	Required          bool     `json:"required,omitempty"`
	AllowedComponents []string `json:"allowed_components,omitempty"`
}

// ComponentVariant 是命名变体及其属性取值。
type ComponentVariant struct {
	Name       string            `json:"name"`
	Properties map[string]string `json:"properties,omitempty"`
}

// ComponentProperty 声明组件属性类型与可选枚举。
type ComponentProperty struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Required bool     `json:"required,omitempty"`
	Enum     []string `json:"enum,omitempty"`
}

// AccessibilityContract 是无障碍契约：名称、角色、键盘与焦点预期。
type AccessibilityContract struct {
	Name     string   `json:"name"`
	Role     string   `json:"role"`
	Keyboard []string `json:"keyboard,omitempty"`
	Focus    string   `json:"focus,omitempty"`
	Notes    []string `json:"notes,omitempty"`
}

// ResponsiveRule 描述断点下的行为。
type ResponsiveRule struct {
	Breakpoint string `json:"breakpoint"`
	Behavior   string `json:"behavior"`
}

// ComponentRequirement 是 Blueprint 对组件 Manifest 的精确版本需求。
type ComponentRequirement struct {
	Key     string `json:"key"`
	Version string `json:"version"`
	Usage   string `json:"usage,omitempty"`
	Variant string `json:"variant,omitempty"`
}

// Component 按 Key 查找组件契约。
func (d *DesignSystem) Component(key string) (ComponentContract, bool) {
	if d == nil {
		return ComponentContract{}, false
	}
	for _, component := range d.Components {
		if component.Key == key {
			return component, true
		}
	}
	return ComponentContract{}, false
}

// Token 解析 Token 引用。
func (d *DesignSystem) Token(reference string) (string, bool) {
	if d == nil {
		return "", false
	}
	return d.Tokens.Lookup(reference)
}

// Validate 校验 DesignSystem 的 Token 与组件契约。
func (d *DesignSystem) Validate() error {
	if strings.TrimSpace(d.Version) == "" {
		return fmt.Errorf("experience: design system requires a version")
	}
	for group, values := range d.Tokens.Groups() {
		names := make([]string, 0, len(values))
		for name := range values {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if strings.TrimSpace(values[name]) == "" {
				return fmt.Errorf("experience: token %s.%s has an empty value", group, name)
			}
			if !validToken(name) && !validToken(strings.ReplaceAll(name, ".", "_")) {
				return fmt.Errorf("experience: token %s.%s has an invalid name", group, name)
			}
		}
	}
	if err := validateKeys("component", componentKeyList(d.Components)); err != nil {
		return err
	}
	for _, component := range d.Components {
		if strings.TrimSpace(component.Version) == "" {
			return fmt.Errorf("experience: component %q requires a version", component.Key)
		}
		if strings.TrimSpace(component.Accessibility.Name) == "" || strings.TrimSpace(component.Accessibility.Role) == "" {
			return fmt.Errorf("experience: component %q requires an accessibility name and role", component.Key)
		}
		if err := validateKeys("slot", componentSlotNames(component.Slots)); err != nil {
			return err
		}
		if len(component.States) == 0 {
			return fmt.Errorf("experience: component %q requires at least one state (e.g. default)", component.Key)
		}
		allowedStates := map[string]bool{}
		for _, state := range component.States {
			if !validToken(state) {
				return fmt.Errorf("experience: component %q has invalid state %q", component.Key, state)
			}
			allowedStates[state] = true
		}
		for _, slot := range component.Slots {
			for _, allowed := range slot.AllowedComponents {
				if _, ok := d.Component(allowed); !ok {
					return fmt.Errorf("experience: component %q slot %q references unknown component %q", component.Key, slot.Name, allowed)
				}
			}
		}
		for _, variant := range component.Variants {
			if !validToken(variant.Name) {
				return fmt.Errorf("experience: component %q has invalid variant %q", component.Key, variant.Name)
			}
		}
		for _, reference := range component.TokenRefs {
			if _, ok := d.Tokens.Lookup(reference); !ok {
				return fmt.Errorf("experience: component %q references missing token %q", component.Key, reference)
			}
		}
		for _, rule := range component.Responsive {
			if rule.Breakpoint == "" || rule.Behavior == "" {
				return fmt.Errorf("experience: component %q responsive rule requires breakpoint and behavior", component.Key)
			}
			if _, ok := d.Tokens.Lookup("breakpoint." + rule.Breakpoint); !ok {
				return fmt.Errorf("experience: component %q references missing breakpoint token %q", component.Key, rule.Breakpoint)
			}
		}
		for _, property := range component.Properties {
			if strings.TrimSpace(property.Name) == "" || strings.TrimSpace(property.Type) == "" {
				return fmt.Errorf("experience: component %q property requires name and type", component.Key)
			}
		}
	}
	return validateEvidence(d.Evidence)
}

func componentKeyList(items []ComponentContract) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Key)
	}
	return out
}

func componentSlotNames(items []ComponentSlot) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Name)
	}
	return out
}

// compatibleVersion 支持精确版本或主版本号（"1" 兼容 "1.2.0"）。
func compatibleVersion(required, actual string) bool {
	if required == actual {
		return true
	}
	if !strings.Contains(required, ".") {
		return strings.HasPrefix(actual, required+".")
	}
	return false
}

// ParseMajor 提取版本的主版本号；无法解析时返回 0。
func ParseMajor(version string) int {
	major, _, _ := strings.Cut(version, ".")
	parsed, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return parsed
}
