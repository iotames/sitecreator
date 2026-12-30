package rendering

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/iotames/sitecreator/lib/analysis"
)

// ComponentCatalog 是编辑器可发现的显式组件与 Section 契约。
type ComponentCatalog struct {
	Components []ComponentManifest `json:"components"`
	Sections   []SectionSchema     `json:"sections"`
}

// NewBuiltinComponentRegistry 显式装配平台内置组件与 Section 契约。
func NewBuiltinComponentRegistry() (*ComponentRegistry, error) {
	registry := NewComponentRegistry()
	components := []ComponentManifest{
		{
			Key: "heading", Version: "1.0.0", Description: "标题",
			PropertySchema: json.RawMessage(`{"type":"object","required":["text"],"properties":{"text":{"type":"string","title":"标题文本","minLength":1},"level":{"type":"integer","title":"标题级别","enum":[1,2,3,4,5,6],"default":2},"align":{"type":"string","title":"对齐","enum":["left","center","right"],"default":"left"},"tone":{"type":"string","title":"文字颜色","enum":["default","muted","inverse"],"default":"default"}},"additionalProperties":false}`),
			Accessibility:  ComponentAccessibility{Name: "标题", Role: "heading", Focus: "none"},
			Responsive:     []ResponsiveBehavior{{Breakpoint: "sm", Behavior: "保持语义标题并自动换行"}},
		},
		{
			Key: "paragraph", Version: "1.0.0", Description: "正文段落",
			PropertySchema: json.RawMessage(`{"type":"object","required":["text"],"properties":{"text":{"type":"string","title":"正文","minLength":1},"align":{"type":"string","title":"对齐","enum":["left","center","right"],"default":"left"},"tone":{"type":"string","title":"文字颜色","enum":["default","muted","inverse"],"default":"default"},"lead":{"type":"boolean","title":"导语样式","default":false}},"additionalProperties":false}`),
			Accessibility:  ComponentAccessibility{Name: "正文", Role: "paragraph"},
		},
		{
			Key: "button", Version: "1.0.0", Description: "按钮链接",
			PropertySchema: json.RawMessage(`{"type":"object","required":["label","href"],"properties":{"label":{"type":"string","title":"按钮文字","minLength":1},"href":{"type":"string","title":"链接地址","minLength":1},"variant":{"type":"string","title":"按钮样式","enum":["primary","secondary","link"],"default":"primary"}},"additionalProperties":false}`),
			Accessibility:  ComponentAccessibility{Name: "按钮", Role: "link", Keyboard: []string{"Tab", "Enter"}, Focus: "visible focus ring"},
		},
		{
			Key: "image", Version: "1.0.0", Description: "图片",
			PropertySchema: json.RawMessage(`{"type":"object","required":["src","alt"],"properties":{"src":{"type":"string","title":"图片地址","minLength":1},"alt":{"type":"string","title":"替代文本"},"caption":{"type":"string","title":"图片说明"},"ratio":{"type":"string","title":"比例","enum":["auto","16x9","4x3","1x1"],"default":"auto"}},"additionalProperties":false}`),
			AssetRefs:      []string{"src"},
			Accessibility:  ComponentAccessibility{Name: "图片", Role: "img"},
		},
		{
			Key: "cards", Version: "1.0.0", Description: "卡片网格",
			PropertySchema: json.RawMessage(`{"type":"object","properties":{"heading":{"type":"string","title":"区块标题"},"columns":{"type":"integer","title":"列数","enum":[1,2,3],"default":3},"items":{"type":"array","title":"卡片列表","items":{"type":"object","required":["title"],"properties":{"title":{"type":"string","title":"标题"},"text":{"type":"string","title":"说明"},"href":{"type":"string","title":"链接"},"image":{"type":"string","title":"图片地址"}},"additionalProperties":false}}},"additionalProperties":false}`),
			Accessibility:  ComponentAccessibility{Name: "卡片网格", Role: "list"},
			Responsive:     []ResponsiveBehavior{{Breakpoint: "md", Behavior: "多列自动折叠为单列"}},
		},
		{
			Key: "hero", Version: "1.1.0", Description: "首屏 Hero",
			Slots:          []ComponentSlot{{Name: "content", AllowedComponents: []string{"heading", "paragraph", "button"}}},
			PropertySchema: json.RawMessage(`{"type":"object","properties":{"eyebrow":{"type":"string","title":"眉题"},"heading":{"type":"string","title":"主标题"},"subheading":{"type":"string","title":"副标题"},"theme":{"type":"string","title":"主题","enum":["light","dark","accent"],"default":"light"},"align":{"type":"string","title":"对齐","enum":["left","center"],"default":"left"}},"additionalProperties":false}`),
			Accessibility:  ComponentAccessibility{Name: "首屏", Role: "region", Keyboard: []string{"Tab to action"}, Focus: "首个可交互元素"},
			Responsive:     []ResponsiveBehavior{{Breakpoint: "md", Behavior: "堆叠内容并压缩垂直留白"}},
		},
		{
			Key: "container", Version: "1.0.0", Description: "布局容器",
			Slots:          []ComponentSlot{{Name: "items", AllowedComponents: []string{"*"}}},
			PropertySchema: json.RawMessage(`{"type":"object","properties":{"max_width":{"type":"string","title":"宽度","enum":["narrow","wide","full"],"default":"wide"},"tone":{"type":"string","title":"背景","enum":["default","muted","accent"],"default":"default"}},"additionalProperties":false}`),
			Accessibility:  ComponentAccessibility{Name: "容器", Role: "region"},
		},
		{
			Key: "footer", Version: "1.0.0", Description: "页脚信息",
			PropertySchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","title":"版权或说明"},"links":{"type":"array","title":"页脚链接","items":{"type":"object","required":["label","href"],"properties":{"label":{"type":"string","title":"文字"},"href":{"type":"string","title":"链接"}},"additionalProperties":false}}},"additionalProperties":false}`),
			Accessibility:  ComponentAccessibility{Name: "页脚", Role: "contentinfo"},
		},
	}
	for _, manifest := range components {
		if err := registry.RegisterComponent(manifest); err != nil {
			return nil, err
		}
	}
	sections := []SectionSchema{
		{Key: "page-section", AllowedComponents: []string{"*"}, MaxDepth: 4},
		{Key: "hero-section", AllowedComponents: []string{"hero"}, MaxDepth: 4},
		{Key: "content-section", AllowedComponents: []string{"heading", "paragraph", "image", "button", "cards", "container", "footer"}, MaxDepth: 4},
	}
	for _, section := range sections {
		if err := registry.RegisterSection(section); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

// Catalog 返回确定排序的组件与 Section 契约副本。
func (r *ComponentRegistry) Catalog() ComponentCatalog {
	r.mu.Lock()
	defer r.mu.Unlock()
	keys := make([]string, 0, len(r.components))
	for key := range r.components {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	catalog := ComponentCatalog{Components: make([]ComponentManifest, 0), Sections: make([]SectionSchema, 0, len(r.sections))}
	for _, key := range keys {
		versions := make([]string, 0, len(r.components[key]))
		for version := range r.components[key] {
			versions = append(versions, version)
		}
		sort.Strings(versions)
		for _, version := range versions {
			manifest := r.components[key][version].manifest
			manifest.PropertySchema = append(json.RawMessage(nil), manifest.PropertySchema...)
			manifest.Slots = append([]ComponentSlot(nil), manifest.Slots...)
			manifest.Variants = append([]string(nil), manifest.Variants...)
			manifest.AssetRefs = append([]string(nil), manifest.AssetRefs...)
			manifest.Responsive = append([]ResponsiveBehavior(nil), manifest.Responsive...)
			manifest.Accessibility.Keyboard = append([]string(nil), manifest.Accessibility.Keyboard...)
			catalog.Components = append(catalog.Components, manifest)
		}
	}
	sectionKeys := make([]string, 0, len(r.sections))
	for key := range r.sections {
		sectionKeys = append(sectionKeys, key)
	}
	sort.Strings(sectionKeys)
	for _, key := range sectionKeys {
		section := r.sections[key]
		section.AllowedComponents = append([]string(nil), section.AllowedComponents...)
		section.Slots = append([]SectionSlot(nil), section.Slots...)
		catalog.Sections = append(catalog.Sections, section)
	}
	return catalog
}

// RenderComposition 使用显式 Registry 校验并渲染结构化页面组合。
func (r *ComponentRegistry) RenderComposition(page PageComposition) (string, error) {
	if err := r.ValidateComposition(page); err != nil {
		return "", err
	}
	var builder strings.Builder
	for _, node := range page.Sections {
		if err := r.renderSectionNode(&builder, node); err != nil {
			return "", err
		}
	}
	return builder.String(), nil
}

func (r *ComponentRegistry) renderSectionNode(builder *strings.Builder, node SectionNode) error {
	props, err := decodeComponentProps(node.Props)
	if err != nil {
		return fmt.Errorf("%w: component %s props: %v", ErrCompositionInvalid, node.ComponentKey, err)
	}
	classes := "sc-component sc-component-" + node.ComponentKey
	builder.WriteString(`<section class="` + html.EscapeString(classes) + `" data-section="` + html.EscapeString(node.Key) + `" data-component="` + html.EscapeString(node.ComponentKey) + `" data-component-version="` + html.EscapeString(node.ComponentVersion) + `">`)
	switch node.ComponentKey {
	case "heading":
		level := clampInt(intValue(props["level"], 2), 1, 6)
		builder.WriteString(fmt.Sprintf(`<h%d class="sc-heading %s">%s</h%d>`, level, componentToneClasses(stringValue(props["align"]), stringValue(props["tone"])), html.EscapeString(stringValue(props["text"])), level))
	case "paragraph":
		builder.WriteString(`<p class="sc-paragraph ` + html.EscapeString(componentToneClasses(stringValue(props["align"]), stringValue(props["tone"]))+boolClass("is-lead", boolValue(props["lead"]))) + `">` + html.EscapeString(stringValue(props["text"])) + `</p>`)
	case "button":
		variant := stringValue(props["variant"])
		if variant == "" {
			variant = "primary"
		}
		builder.WriteString(`<a class="sc-button sc-button-` + html.EscapeString(variant) + `" href="` + html.EscapeString(safeHref(stringValue(props["href"]))) + `">` + html.EscapeString(stringValue(props["label"])) + `</a>`)
	case "image":
		ratio := stringValue(props["ratio"])
		if ratio == "" {
			ratio = "auto"
		}
		builder.WriteString(`<figure class="sc-image sc-image-` + html.EscapeString(ratio) + `"><img src="` + html.EscapeString(safeAssetURL(stringValue(props["src"]))) + `" alt="` + html.EscapeString(stringValue(props["alt"])) + `" loading="lazy">`)
		if caption := strings.TrimSpace(stringValue(props["caption"])); caption != "" {
			builder.WriteString(`<figcaption>` + html.EscapeString(caption) + `</figcaption>`)
		}
		builder.WriteString(`</figure>`)
	case "cards":
		columns := clampInt(intValue(props["columns"], 3), 1, 3)
		builder.WriteString(`<div class="sc-cards sc-cards-` + fmt.Sprintf("%d", columns) + `" role="list">`)
		if heading := strings.TrimSpace(stringValue(props["heading"])); heading != "" {
			builder.WriteString(`<h2 class="sc-cards-heading">` + html.EscapeString(heading) + `</h2>`)
		}
		if items, ok := props["items"].([]any); ok {
			for _, rawItem := range items {
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				builder.WriteString(`<article class="sc-card" role="listitem">`)
				if image := safeAssetURL(stringValue(item["image"])); image != "" {
					builder.WriteString(`<img src="` + html.EscapeString(image) + `" alt="" loading="lazy">`)
				}
				builder.WriteString(`<h3>` + html.EscapeString(stringValue(item["title"])) + `</h3>`)
				if text := strings.TrimSpace(stringValue(item["text"])); text != "" {
					builder.WriteString(`<p>` + html.EscapeString(text) + `</p>`)
				}
				if href := strings.TrimSpace(stringValue(item["href"])); href != "" {
					builder.WriteString(`<a class="sc-card-link" href="` + html.EscapeString(safeHref(href)) + `">了解更多</a>`)
				}
				builder.WriteString(`</article>`)
			}
		}
		builder.WriteString(`</div>`)
	case "hero":
		theme := stringValue(props["theme"])
		if theme == "" {
			theme = "light"
		}
		builder.WriteString(`<div class="sc-hero sc-hero-` + html.EscapeString(theme) + ` ` + html.EscapeString(alignClass(stringValue(props["align"]))) + `">`)
		if eyebrow := strings.TrimSpace(stringValue(props["eyebrow"])); eyebrow != "" {
			builder.WriteString(`<p class="sc-eyebrow">` + html.EscapeString(eyebrow) + `</p>`)
		}
		if heading := strings.TrimSpace(stringValue(props["heading"])); heading != "" {
			builder.WriteString(`<h1 class="sc-hero-heading">` + html.EscapeString(heading) + `</h1>`)
		}
		if subheading := strings.TrimSpace(stringValue(props["subheading"])); subheading != "" {
			builder.WriteString(`<p class="sc-hero-subheading">` + html.EscapeString(subheading) + `</p>`)
		}
		r.renderSlots(builder, node)
		builder.WriteString(`</div>`)
	case "container":
		maxWidth := stringValue(props["max_width"])
		if maxWidth == "" {
			maxWidth = "wide"
		}
		tone := stringValue(props["tone"])
		if tone == "" {
			tone = "default"
		}
		builder.WriteString(`<div class="sc-layout sc-layout-` + html.EscapeString(maxWidth) + ` sc-tone-` + html.EscapeString(tone) + `">`)
		r.renderSlots(builder, node)
		builder.WriteString(`</div>`)
	case "footer":
		builder.WriteString(`<div class="sc-footer">`)
		if text := strings.TrimSpace(stringValue(props["text"])); text != "" {
			builder.WriteString(`<p>` + html.EscapeString(text) + `</p>`)
		}
		if links, ok := props["links"].([]any); ok {
			builder.WriteString(`<div class="sc-footer-links">`)
			for _, rawLink := range links {
				link, ok := rawLink.(map[string]any)
				if !ok {
					continue
				}
				builder.WriteString(`<a href="` + html.EscapeString(safeHref(stringValue(link["href"]))) + `">` + html.EscapeString(stringValue(link["label"])) + `</a>`)
			}
			builder.WriteString(`</div>`)
		}
		builder.WriteString(`</div>`)
	default:
		if text := strings.TrimSpace(stringValue(props["text"])); text != "" {
			builder.WriteString(`<p>` + html.EscapeString(text) + `</p>`)
		}
		r.renderSlots(builder, node)
	}
	builder.WriteString(`</section>`)
	return nil
}

func (r *ComponentRegistry) renderSlots(builder *strings.Builder, node SectionNode) {
	names := make([]string, 0, len(node.Slots))
	for name := range node.Slots {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		builder.WriteString(`<div class="sc-slot" data-slot="` + html.EscapeString(name) + `">`)
		for _, child := range node.Slots[name] {
			_ = r.renderSectionNode(builder, child)
		}
		builder.WriteString(`</div>`)
	}
}

func decodeComponentProps(raw json.RawMessage) (map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return map[string]any{}, nil
	}
	var props map[string]any
	if err := json.Unmarshal(raw, &props); err != nil {
		return nil, err
	}
	if props == nil {
		props = map[string]any{}
	}
	return props, nil
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func boolValue(value any) bool {
	result, _ := value.(bool)
	return result
}

func intValue(value any, fallback int) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	default:
		return fallback
	}
}

func clampInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func alignClass(value string) string {
	switch value {
	case "center", "right":
		return "is-" + value
	default:
		return "is-left"
	}
}

func componentToneClasses(align, tone string) string {
	switch tone {
	case "muted", "inverse":
	default:
		tone = "default"
	}
	return alignClass(align) + " is-" + tone
}

func boolClass(name string, value bool) string {
	if value {
		return " " + name
	}
	return ""
}

func safeHref(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "#"
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return raw
	}
	if strings.HasPrefix(raw, "#") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:") {
		return raw
	}
	return "#"
}

func safeAssetURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(raw, "/static/") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return raw
	}
	return ""
}

// DesignTokenCSS 将站点设计令牌转为安全的 :root CSS 变量。
func DesignTokenCSS(tokens analysis.DesignTokens) string {
	var builder strings.Builder
	write := func(prefix, name, value string) {
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if value == "" || strings.ContainsAny(value, ";{}<>") || strings.Contains(strings.ToLower(value), "</") {
			return
		}
		if name == "" {
			name = "value"
		}
		name = strings.TrimPrefix(name, "--")
		name = sanitizeCSSName(name)
		if name == "" {
			return
		}
		if builder.Len() == 0 {
			builder.WriteString(":root{")
		}
		builder.WriteString("--sc-" + prefix + "-" + name + ":" + value + ";")
	}
	for index, token := range tokens.Colors {
		name := token.Name
		if name == "" {
			name = fmt.Sprintf("%d", index+1)
		}
		write("color", name, token.Value)
	}
	for index, token := range tokens.FontFamilies {
		name := token.Name
		if name == "" {
			name = fmt.Sprintf("%d", index+1)
		}
		write("font", name, token.Value)
	}
	for index, token := range tokens.Breakpoints {
		name := token.Name
		if name == "" {
			name = fmt.Sprintf("%d", index+1)
		}
		write("breakpoint", name, token.Value)
	}
	for index, token := range tokens.CSSVariables {
		name := token.Name
		if name == "" {
			name = fmt.Sprintf("%d", index+1)
		}
		write("var", name, token.Value)
	}
	if builder.Len() > 0 {
		builder.WriteString("}")
	}
	return builder.String()
}

func sanitizeCSSName(raw string) string {
	var builder strings.Builder
	for _, char := range raw {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}
