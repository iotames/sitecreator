package rendering

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// 组件与 Section Registry 错误。
var (
	ErrComponentNotFound        = errors.New("rendering: component not found")
	ErrComponentIncompatible    = errors.New("rendering: component version incompatible")
	ErrComponentNotAllowed      = errors.New("rendering: component not allowed in section")
	ErrInvalidComponentManifest = errors.New("rendering: invalid component manifest")
	ErrCompositionInvalid       = errors.New("rendering: invalid section composition")
	ErrSectionNotFound          = errors.New("rendering: section not found")
)

// ComponentAccessibility 是组件无障碍契约：名称、角色、键盘与焦点预期。
type ComponentAccessibility struct {
	Name     string   `json:"name"`
	Role     string   `json:"role"`
	Keyboard []string `json:"keyboard,omitempty"`
	Focus    string   `json:"focus,omitempty"`
}

// ResponsiveBehavior 是断点下的响应式行为。
type ResponsiveBehavior struct {
	Breakpoint string `json:"breakpoint"`
	Behavior   string `json:"behavior"`
}

// ComponentSlot 是组件可插入子组件的 Slot。
type ComponentSlot struct {
	Name              string   `json:"name"`
	Required          bool     `json:"required,omitempty"`
	AllowedComponents []string `json:"allowed_components,omitempty"`
}

// ComponentManifest 是带版本的 Component 契约。
type ComponentManifest struct {
	Key            string                 `json:"key"`
	Version        string                 `json:"version"`
	Description    string                 `json:"description"`
	Slots          []ComponentSlot        `json:"slots,omitempty"`
	Variants       []string               `json:"variants,omitempty"`
	PropertySchema json.RawMessage        `json:"property_schema"`
	AssetRefs      []string               `json:"asset_refs,omitempty"`
	Accessibility  ComponentAccessibility `json:"accessibility"`
	Responsive     []ResponsiveBehavior   `json:"responsive,omitempty"`
}

// SectionSlot 是 Section 中允许的组件位置。
type SectionSlot struct {
	Name       string   `json:"name"`
	Components []string `json:"components"`
	Required   bool     `json:"required,omitempty"`
}

// SectionSchema 是 Page Section 组合契约。
type SectionSchema struct {
	Key               string        `json:"key"`
	AllowedComponents []string      `json:"allowed_components"`
	MaxDepth          int           `json:"max_depth,omitempty"`
	Slots             []SectionSlot `json:"slots,omitempty"`
}

// SectionNode 是页面组合中的一个 Section 实例。
type SectionNode struct {
	Key              string                   `json:"key"`
	ComponentKey     string                   `json:"component_key"`
	ComponentVersion string                   `json:"component_version"`
	Props            json.RawMessage          `json:"props,omitempty"`
	Slots            map[string][]SectionNode `json:"slots,omitempty"`
}

// PageComposition 是结构化页面组合（与具体 Route/Page Type 无关）。
type PageComposition struct {
	PageKey  string        `json:"page_key"`
	Sections []SectionNode `json:"sections"`
}

type registeredComponent struct {
	manifest ComponentManifest
	compiled *jsonschema.Schema
}

// ComponentRegistry 是显式登记的 Component/Section 版本注册表（无反射、无目录扫描）。
type ComponentRegistry struct {
	mu         sync.Mutex
	components map[string]map[string]registeredComponent
	sections   map[string]SectionSchema
}

// NewComponentRegistry 创建空注册表。
func NewComponentRegistry() *ComponentRegistry {
	return &ComponentRegistry{components: make(map[string]map[string]registeredComponent), sections: make(map[string]SectionSchema)}
}

var componentTokenPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*$`)

func semverParts(version string) (int, int, int, bool) {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	patch, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return major, minor, patch, true
}

// RegisterComponent 校验并登记组件 Manifest（Property Schema 必须是合法 JSON Schema）。
func (r *ComponentRegistry) RegisterComponent(manifest ComponentManifest) error {
	if !componentTokenPattern.MatchString(manifest.Key) {
		return fmt.Errorf("%w: invalid component key %q", ErrInvalidComponentManifest, manifest.Key)
	}
	if _, _, _, ok := semverParts(manifest.Version); !ok {
		return fmt.Errorf("%w: component %q requires semantic version", ErrInvalidComponentManifest, manifest.Key)
	}
	if strings.TrimSpace(manifest.Description) == "" {
		return fmt.Errorf("%w: component %q requires a description", ErrInvalidComponentManifest, manifest.Key)
	}
	if strings.TrimSpace(manifest.Accessibility.Name) == "" || strings.TrimSpace(manifest.Accessibility.Role) == "" {
		return fmt.Errorf("%w: component %q requires accessibility name and role", ErrInvalidComponentManifest, manifest.Key)
	}
	schema := manifest.PropertySchema
	if len(bytes.TrimSpace(schema)) == 0 {
		schema = json.RawMessage(`{"type":"object"}`)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return fmt.Errorf("%w: component %q property schema is invalid JSON: %v", ErrInvalidComponentManifest, manifest.Key, err)
	}
	url := "https://sitecreator.local/schema/rendering/component/" + manifest.Key + "/" + manifest.Version + ".json"
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(url, document); err != nil {
		return fmt.Errorf("%w: component %q property schema: %v", ErrInvalidComponentManifest, manifest.Key, err)
	}
	compiled, err := compiler.Compile(url)
	if err != nil {
		return fmt.Errorf("%w: component %q property schema is invalid: %v", ErrInvalidComponentManifest, manifest.Key, err)
	}
	seenSlots := map[string]bool{}
	for _, slot := range manifest.Slots {
		if strings.TrimSpace(slot.Name) == "" || seenSlots[slot.Name] {
			return fmt.Errorf("%w: component %q has invalid or duplicate slot %q", ErrInvalidComponentManifest, manifest.Key, slot.Name)
		}
		seenSlots[slot.Name] = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	versions := r.components[manifest.Key]
	if versions == nil {
		versions = make(map[string]registeredComponent)
		r.components[manifest.Key] = versions
	}
	if _, exists := versions[manifest.Version]; exists {
		return fmt.Errorf("%w: component %s@%s already registered", ErrInvalidComponentManifest, manifest.Key, manifest.Version)
	}
	versions[manifest.Version] = registeredComponent{manifest: manifest, compiled: compiled}
	return nil
}

// RegisterSection 登记 Section 组合契约；AllowedComponents 中的组件必须已登记。
func (r *ComponentRegistry) RegisterSection(section SectionSchema) error {
	if !componentTokenPattern.MatchString(section.Key) {
		return fmt.Errorf("%w: invalid section key %q", ErrInvalidComponentManifest, section.Key)
	}
	if len(section.AllowedComponents) == 0 {
		return fmt.Errorf("%w: section %q requires allowed_components", ErrInvalidComponentManifest, section.Key)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.sections[section.Key]; exists {
		return fmt.Errorf("%w: section %q already registered", ErrInvalidComponentManifest, section.Key)
	}
	for _, key := range section.AllowedComponents {
		if key == "*" {
			continue
		}
		if _, ok := r.components[key]; !ok {
			return fmt.Errorf("%w: section %q references unknown component %q", ErrInvalidComponentManifest, section.Key, key)
		}
	}
	for _, slot := range section.Slots {
		for _, key := range slot.Components {
			if key != "*" {
				if _, ok := r.components[key]; !ok {
					return fmt.Errorf("%w: section %q slot %q references unknown component %q", ErrInvalidComponentManifest, section.Key, slot.Name, key)
				}
			}
		}
	}
	r.sections[section.Key] = section
	return nil
}

// ResolveComponent 解析组件版本：精确版本优先，否则按主版本选择最高兼容版本。
func (r *ComponentRegistry) ResolveComponent(key, version string) (ComponentManifest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	versions := r.components[key]
	if len(versions) == 0 {
		return ComponentManifest{}, fmt.Errorf("%w: %s@%s", ErrComponentNotFound, key, version)
	}
	if exact, ok := versions[version]; ok {
		return exact.manifest, nil
	}
	if strings.Contains(version, ".") {
		return ComponentManifest{}, fmt.Errorf("%w: %s@%s", ErrComponentNotFound, key, version)
	}
	bestMajor, bestMinor, bestPatch := -1, -1, -1
	var best ComponentManifest
	for candidateVersion, candidate := range versions {
		major, minor, patch, ok := semverParts(candidateVersion)
		if !ok || strconv.Itoa(major) != version {
			continue
		}
		if major > bestMajor || (major == bestMajor && (minor > bestMinor || (minor == bestMinor && patch > bestPatch))) {
			bestMajor, bestMinor, bestPatch = major, minor, patch
			best = candidate.manifest
		}
	}
	if bestMajor < 0 {
		return ComponentManifest{}, fmt.Errorf("%w: %s@%s", ErrComponentNotFound, key, version)
	}
	return best, nil
}

// AccessibilityContract 返回组件无障碍契约（无障碍测试 Hook）。
func (r *ComponentRegistry) AccessibilityContract(key, version string) (ComponentAccessibility, error) {
	manifest, err := r.ResolveComponent(key, version)
	if err != nil {
		return ComponentAccessibility{}, err
	}
	return manifest.Accessibility, nil
}

// ValidateSection 校验 Section 引用的组件、版本与属性。
func (r *ComponentRegistry) ValidateSection(sectionKey, componentKey, componentVersion string, props json.RawMessage) error {
	r.mu.Lock()
	section, ok := r.sections[sectionKey]
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: %s", ErrSectionNotFound, sectionKey)
	}
	allowed := false
	for _, key := range section.AllowedComponents {
		if key == "*" || key == componentKey {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("%w: %q in section %q", ErrComponentNotAllowed, componentKey, sectionKey)
	}
	manifest, err := r.ResolveComponent(componentKey, componentVersion)
	if err != nil {
		return err
	}
	if !compatibleComponentVersion(componentVersion, manifest.Version) {
		return fmt.Errorf("%w: required %q resolved %q", ErrComponentIncompatible, componentVersion, manifest.Version)
	}
	r.mu.Lock()
	compiled := r.components[componentKey][manifest.Version].compiled
	r.mu.Unlock()
	if len(bytes.TrimSpace(props)) == 0 {
		props = json.RawMessage(`{}`)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(props))
	if err != nil {
		return fmt.Errorf("%w: props for %s are not valid JSON: %v", ErrCompositionInvalid, componentKey, err)
	}
	if err := compiled.Validate(document); err != nil {
		return fmt.Errorf("%w: props for %s@%s violate schema: %v", ErrCompositionInvalid, componentKey, manifest.Version, err)
	}
	return nil
}

func compatibleComponentVersion(required, actual string) bool {
	if required == actual {
		return true
	}
	if !strings.Contains(required, ".") {
		return strings.HasPrefix(actual, required+".")
	}
	return false
}

// ValidateComposition 递归校验页面组合：Section 允许列表、组件版本、属性、Slot 与嵌套深度。
func (r *ComponentRegistry) ValidateComposition(page PageComposition) error {
	for _, node := range page.Sections {
		if err := r.validateNode(node, 1); err != nil {
			return err
		}
	}
	return nil
}

func (r *ComponentRegistry) validateNode(node SectionNode, depth int) error {
	if err := r.ValidateSection(node.Key, node.ComponentKey, node.ComponentVersion, node.Props); err != nil {
		return err
	}
	r.mu.Lock()
	section := r.sections[node.Key]
	manifest, err := r.ResolveComponentLocked(node.ComponentKey, node.ComponentVersion)
	r.mu.Unlock()
	if err != nil {
		return err
	}
	maxDepth := section.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 4
	}
	if depth > maxDepth {
		return fmt.Errorf("%w: nesting depth %d exceeds section %q limit %d", ErrCompositionInvalid, depth, node.Key, maxDepth)
	}
	slotMap := make(map[string]ComponentSlot, len(manifest.Slots))
	for _, slot := range manifest.Slots {
		slotMap[slot.Name] = slot
	}
	for slotName, children := range node.Slots {
		slot, ok := slotMap[slotName]
		if !ok {
			return fmt.Errorf("%w: component %q has no slot %q", ErrCompositionInvalid, node.ComponentKey, slotName)
		}
		for _, child := range children {
			if len(slot.AllowedComponents) > 0 {
				allowed := false
				for _, key := range slot.AllowedComponents {
					if key == "*" || key == child.ComponentKey {
						allowed = true
						break
					}
				}
				if !allowed {
					return fmt.Errorf("%w: component %q not allowed in slot %q of %q", ErrComponentNotAllowed, child.ComponentKey, slotName, node.ComponentKey)
				}
			}
			if err := r.validateNode(child, depth+1); err != nil {
				return err
			}
		}
	}
	for _, slot := range manifest.Slots {
		if slot.Required && len(node.Slots[slot.Name]) == 0 {
			return fmt.Errorf("%w: required slot %q of component %q is empty", ErrCompositionInvalid, slot.Name, node.ComponentKey)
		}
	}
	return nil
}

// ResolveComponentLocked 是 ResolveComponent 的无锁版本（调用方已持有锁）。
func (r *ComponentRegistry) ResolveComponentLocked(key, version string) (ComponentManifest, error) {
	versions := r.components[key]
	if len(versions) == 0 {
		return ComponentManifest{}, fmt.Errorf("%w: %s@%s", ErrComponentNotFound, key, version)
	}
	if exact, ok := versions[version]; ok {
		return exact.manifest, nil
	}
	if strings.Contains(version, ".") {
		return ComponentManifest{}, fmt.Errorf("%w: %s@%s", ErrComponentNotFound, key, version)
	}
	bestMajor, bestMinor, bestPatch := -1, -1, -1
	var best ComponentManifest
	for candidateVersion, candidate := range versions {
		major, minor, patch, ok := semverParts(candidateVersion)
		if !ok || strconv.Itoa(major) != version {
			continue
		}
		if major > bestMajor || (major == bestMajor && (minor > bestMinor || (minor == bestMinor && patch > bestPatch))) {
			bestMajor, bestMinor, bestPatch = major, minor, patch
			best = candidate.manifest
		}
	}
	if bestMajor < 0 {
		return ComponentManifest{}, fmt.Errorf("%w: %s@%s", ErrComponentNotFound, key, version)
	}
	return best, nil
}

// FixtureRenderer 是基于 Registry 的确定性测试渲染器。
type FixtureRenderer struct {
	registry *ComponentRegistry
}

// NewFixtureRenderer 创建确定性 Fixture Renderer。
func NewFixtureRenderer(registry *ComponentRegistry) *FixtureRenderer {
	return &FixtureRenderer{registry: registry}
}

// Render 校验组合并输出确定性 HTML。
func (r *FixtureRenderer) Render(page PageComposition) (string, error) {
	if err := r.registry.ValidateComposition(page); err != nil {
		return "", err
	}
	var builder strings.Builder
	builder.WriteString(`<main data-page="` + html.EscapeString(page.PageKey) + `">`)
	for _, node := range page.Sections {
		r.renderNode(&builder, node)
	}
	builder.WriteString(`</main>`)
	return builder.String(), nil
}

func (r *FixtureRenderer) renderNode(builder *strings.Builder, node SectionNode) {
	builder.WriteString(`<section data-section="` + html.EscapeString(node.Key) + `" data-component="` + html.EscapeString(node.ComponentKey) + `@` + html.EscapeString(node.ComponentVersion) + `">`)
	if len(bytes.TrimSpace(node.Props)) > 0 {
		builder.WriteString(`<pre data-props="true">` + html.EscapeString(string(node.Props)) + `</pre>`)
	}
	slotNames := make([]string, 0, len(node.Slots))
	for name := range node.Slots {
		slotNames = append(slotNames, name)
	}
	sort.Strings(slotNames)
	for _, name := range slotNames {
		builder.WriteString(`<div data-slot="` + html.EscapeString(name) + `">`)
		for _, child := range node.Slots[name] {
			r.renderNode(builder, child)
		}
		builder.WriteString(`</div>`)
	}
	builder.WriteString(`</section>`)
}

// ComponentKeys 返回确定排序的组件 Key 列表。
func (r *ComponentRegistry) ComponentKeys() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	keys := make([]string, 0, len(r.components))
	for key := range r.components {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
