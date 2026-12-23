// Package analysis 把参考站点采集结果转换为结构分析报告与重建 Blueprint。
package analysis

import "time"

const SchemaVersion = "1"

// Options 控制一次结构分析。
type Options struct {
	CaptureDir string
	OutputDir  string
	ProjectKey string
	Name       string
}

// Report 是参考站点的结构分析结果，写入 analysis.json。
type Report struct {
	SchemaVersion string       `json:"schema_version"`
	GeneratedAt   time.Time    `json:"generated_at"`
	Source        Source       `json:"source"`
	Pages         []Page       `json:"pages"`
	Navigation    []NavItem    `json:"navigation"`
	Components    []Component  `json:"components"`
	DesignTokens  DesignTokens `json:"design_tokens"`
	Gaps          []string     `json:"gaps,omitempty"`
}

// Source 记录分析输入的基本信息。
type Source struct {
	StartURL     string    `json:"start_url"`
	Mode         string    `json:"mode"`
	CapturedAt   time.Time `json:"captured_at"`
	PageCount    int       `json:"page_count"`
	AssetCount   int       `json:"asset_count"`
	SkippedCount int       `json:"skipped_count"`
}

// Page 是一个页面的结构化分析结果。
type Page struct {
	URL       string    `json:"url"`
	FinalURL  string    `json:"final_url"`
	LocalPath string    `json:"local_path"`
	Title     string    `json:"title"`
	Template  string    `json:"template"`
	Language  string    `json:"language,omitempty"`
	Depth     int       `json:"depth,omitempty"`
	Headings  []Heading `json:"headings,omitempty"`
	Sections  []Section `json:"sections,omitempty"`
	Links     []Link    `json:"links,omitempty"`
	Images    []Image   `json:"images,omitempty"`
	Forms     []Form    `json:"forms,omitempty"`
	CTAs      []CTA     `json:"ctas,omitempty"`
}

// Heading 是页面中的标题元素。
type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	ID    string `json:"id,omitempty"`
}

// Section 是页面中的一个内容区块或可复用组件实例。
type Section struct {
	Key         string   `json:"key"`
	Kind        string   `json:"kind"`
	Layout      string   `json:"layout,omitempty"`
	Label       string   `json:"label,omitempty"`
	Eyebrow     string   `json:"eyebrow,omitempty"`
	Heading     string   `json:"heading,omitempty"`
	Subheadings []string `json:"subheadings,omitempty"`
	Text        []string `json:"text,omitempty"`
	CTAs        []CTA    `json:"ctas,omitempty"`
	Images      []Image  `json:"images,omitempty"`
	Cards       []Card   `json:"cards,omitempty"`
	Tables      []Table  `json:"tables,omitempty"`
	FAQs        []QA     `json:"faqs,omitempty"`
	Form        *Form    `json:"form,omitempty"`
	SourceHint  string   `json:"source_hint,omitempty"`
}

// CTA 是按钮或行动链接。
type CTA struct {
	Text string `json:"text"`
	URL  string `json:"url,omitempty"`
}

// Card 是重复列表中的单个条目。
type Card struct {
	Title      string     `json:"title,omitempty"`
	Text       string     `json:"text,omitempty"`
	Image      string     `json:"image,omitempty"`
	ImageLocal string     `json:"image_local,omitempty"`
	Link       string     `json:"link,omitempty"`
	LinkText   string     `json:"link_text,omitempty"`
	Icon       string     `json:"icon,omitempty"`
	Meta       []MetaItem `json:"meta,omitempty"`
}

// MetaItem 是卡片中的键值属性（如重量、宽度）。
type MetaItem struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Table 是结构化表格（如规格表）。
type Table struct {
	Headers []string   `json:"headers,omitempty"`
	Rows    [][]string `json:"rows"`
}

// QA 是问答条目。
type QA struct {
	Question string `json:"question"`
	Answer   string `json:"answer,omitempty"`
}

// Link 是页面链接。
type Link struct {
	URL      string `json:"url"`
	Text     string `json:"text"`
	Internal bool   `json:"internal"`
}

// Image 是页面引用的图片。
type Image struct {
	URL       string `json:"url"`
	LocalPath string `json:"local_path,omitempty"`
	Alt       string `json:"alt,omitempty"`
}

// Form 是表单结构。
type Form struct {
	Action string      `json:"action,omitempty"`
	Method string      `json:"method,omitempty"`
	Fields []FormField `json:"fields,omitempty"`
}

// FormField 是表单字段。
type FormField struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Label       string `json:"label,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// NavItem 是导航项。
type NavItem struct {
	Text     string `json:"text"`
	URL      string `json:"url"`
	Region   string `json:"region"`
	Internal bool   `json:"internal"`
}

// Component 是按区块类型聚合出的组件定义。
type Component struct {
	Key           string           `json:"key"`
	Label         string           `json:"label"`
	Kind          string           `json:"kind"`
	Instances     int              `json:"instances"`
	TemplateKinds []string         `json:"template_kinds,omitempty"`
	SampleHeading string           `json:"sample_heading,omitempty"`
	Fields        []ComponentField `json:"fields,omitempty"`
}

// ComponentField 是组件推断出的属性。
type ComponentField struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
}

// DesignTokens 是从 CSS 中提取的设计令牌候选。
type DesignTokens struct {
	CSSVariables []TokenValue `json:"css_variables,omitempty"`
	FontFamilies []TokenValue `json:"font_families,omitempty"`
	Colors       []TokenValue `json:"colors,omitempty"`
	Breakpoints  []TokenValue `json:"breakpoints,omitempty"`
	Fonts        []FontAsset  `json:"fonts,omitempty"`
}

// TokenValue 是一个带出现次数的令牌值。
type TokenValue struct {
	Name  string `json:"name,omitempty"`
	Value string `json:"value"`
	Count int    `json:"count"`
}

// FontAsset 是采集到的字体资源。
type FontAsset struct {
	URL       string `json:"url"`
	LocalPath string `json:"local_path"`
	Size      int64  `json:"size,omitempty"`
}

// Blueprint 是从结构分析生成的重建蓝图，写入 blueprint.json。
type Blueprint struct {
	SchemaVersion string            `json:"schema_version"`
	ProjectKey    string            `json:"project_key"`
	Name          string            `json:"name"`
	SourceURL     string            `json:"source_url"`
	GeneratedAt   time.Time         `json:"generated_at"`
	Routes        []RouteSpec       `json:"routes"`
	Components    []Component       `json:"components"`
	ContentTypes  []ContentTypeSpec `json:"content_types"`
	Navigation    []NavItem         `json:"navigation"`
	DesignTokens  DesignTokens      `json:"design_tokens"`
	Forms         []FormSpec        `json:"forms,omitempty"`
	Constraints   []string          `json:"constraints,omitempty"`
	OpenQuestions []string          `json:"open_questions,omitempty"`
}

// RouteSpec 描述一个页面的重建目标。
type RouteSpec struct {
	Path                 string   `json:"path"`
	Template             string   `json:"template"`
	SourceURL            string   `json:"source_url"`
	Title                string   `json:"title"`
	SectionKinds         []string `json:"section_kinds,omitempty"`
	RequiredContentTypes []string `json:"required_content_types,omitempty"`
}

// ContentTypeSpec 描述 CMS 中的一个内容类型。
type ContentTypeSpec struct {
	Key          string             `json:"key"`
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	Fields       []ContentFieldSpec `json:"fields"`
	SourceRoutes []string           `json:"source_routes,omitempty"`
}

// ContentFieldSpec 描述内容类型字段。
type ContentFieldSpec struct {
	Key      string `json:"key"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	Note     string `json:"note,omitempty"`
}

// FormSpec 是 Blueprint 中登记的表单。
type FormSpec struct {
	Key    string      `json:"key"`
	Route  string      `json:"route"`
	Title  string      `json:"title,omitempty"`
	Action string      `json:"action,omitempty"`
	Method string      `json:"method,omitempty"`
	Fields []FormField `json:"fields,omitempty"`
}
