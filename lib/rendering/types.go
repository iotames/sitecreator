package rendering

import (
	"time"

	"github.com/iotames/sitecreator/lib/analysis"
)

const SchemaVersion = "1"

// Options 控制一次独立站点实例生成。
type Options struct {
	CaptureDir    string
	AnalysisDir   string
	OutputDir     string
	ProjectKey    string
	Name          string
	PreviewDir    string
	RenderPreview bool
}

// Manifest 是站点运行时的入口清单，写出到 runtime-manifest.json。
type Manifest struct {
	SchemaVersion   string            `json:"schema_version"`
	ProjectKey      string            `json:"project_key"`
	Name            string            `json:"name"`
	GeneratedAt     time.Time         `json:"generated_at"`
	Templates       map[string]string `json:"templates"`
	Partials        []string          `json:"partials"`
	ContentFiles    map[string]string `json:"content_files"`
	StaticFiles     []string          `json:"static_files"`
	MirrorTemplates map[string]string `json:"mirror_templates,omitempty"`
	Routes          []RouteRecord     `json:"routes"`
}

// RouteRecord 描述一条可渲染路由。
type RouteRecord struct {
	Path     string `json:"path"`
	Template string `json:"template"`
	Title    string `json:"title"`
	Channel  string `json:"channel,omitempty"`
	Access   string `json:"access,omitempty"`
}

// SiteContent 是站点级设置。
type SiteContent struct {
	SchemaVersion  string                      `json:"schema_version"`
	ProjectKey     string                      `json:"project_key"`
	Name           string                      `json:"name"`
	Language       string                      `json:"language,omitempty"`
	DefaultLocale  string                      `json:"default_locale,omitempty"`
	Locales        []LocaleConfig              `json:"locales,omitempty"`
	Translations   map[string]SiteLocalization `json:"translations,omitempty"`
	Footer         []FooterColumn              `json:"footer,omitempty"`
	MirrorBlocks   []TextBlock                 `json:"mirror_blocks,omitempty"`
	TemplateGroups []TemplateGroup             `json:"template_groups,omitempty"`
	AssetSlots     map[string]string           `json:"asset_slots,omitempty"`
	SourceURL      string                      `json:"source_url"`
	GeneratedAt    time.Time                   `json:"generated_at"`
	Navigation     []analysis.NavItem          `json:"navigation"`
	DesignTokens   analysis.DesignTokens       `json:"design_tokens"`
	Constraints    []string                    `json:"constraints,omitempty"`
	OpenQuestions  []string                    `json:"open_questions,omitempty"`
}

// PageContent 是单页的结构化内容与区块。
type PageContent struct {
	SchemaVersion string                      `json:"schema_version"`
	Route         string                      `json:"route"`
	Template      string                      `json:"template"`
	Collection    string                      `json:"collection,omitempty"`
	Title         string                      `json:"title"`
	Description   string                      `json:"description,omitempty"`
	Translations  map[string]PageLocalization `json:"translations,omitempty"`
	SourceURL     string                      `json:"source_url,omitempty"`
	Sections      []analysis.Section          `json:"sections"`
	FormKeys      []string                    `json:"form_keys,omitempty"`
	Mirror        *MirrorPage                 `json:"mirror,omitempty"`
	Composition   *PageComposition            `json:"composition,omitempty"`
}

type TextBlock struct {
	Key          string            `json:"key"`
	Label        string            `json:"label,omitempty"`
	Original     string            `json:"original,omitempty"`
	Value        string            `json:"value"`
	Translations map[string]string `json:"translations,omitempty"`
}

type MirrorPage struct {
	Template         string            `json:"template"`
	TextBlocks       []TextBlock       `json:"text_blocks"`
	CollectionBlocks []CollectionBlock `json:"collection_blocks,omitempty"`
}

// CollectionBlock 把页面模板中的一个列表区域绑定到结构化内容集合。
// 模板以 <!--CMS:collection:start:<key>--> 与 <!--CMS:collection:end:<key>--> 成对标记定位，
// 标记之间的静态卡片作为未绑定或集合为空时的回退内容。
type CollectionBlock struct {
	Key        string `json:"key"`
	Collection string `json:"collection"`
	Limit      int    `json:"limit,omitempty"`
	Title      string `json:"title,omitempty"`
}

// TemplateGroup 描述一个集合页模板组的跨页配置：停用区块与模板共享文案。
// 配置随站点文档版本化；模板文件本身不被改写，渲染时按锚点应用。
type TemplateGroup struct {
	Collection string          `json:"collection"`
	Blocks     []TemplateBlock `json:"blocks,omitempty"`
	TextBlocks []TextBlock     `json:"text_blocks,omitempty"`
}

// TemplateBlock 是集合模板中的一个可停用区块；anchors 为模板中的 Elementor 锚点 id。
type TemplateBlock struct {
	Key      string   `json:"key"`
	Anchors  []string `json:"anchors"`
	Disabled bool     `json:"disabled,omitempty"`
}

// CollectionRecord 汇总分类页和其卡片条目。
type CollectionRecord struct {
	Key         string           `json:"key"`
	Route       string           `json:"route"`
	Title       string           `json:"title"`
	Description string           `json:"description,omitempty"`
	Items       []CollectionItem `json:"items,omitempty"`
	SourceURL   string           `json:"source_url,omitempty"`
}

// CollectionItem 是集合中的卡片引用。
type CollectionItem struct {
	Title   string              `json:"title,omitempty"`
	Path    string              `json:"path,omitempty"`
	Summary string              `json:"summary,omitempty"`
	Image   string              `json:"image,omitempty"`
	Meta    []analysis.MetaItem `json:"meta,omitempty"`
}

// CatalogItemRecord 汇总目录详情页内容。
type CatalogItemRecord struct {
	Key       string              `json:"key"`
	Route     string              `json:"route"`
	Title     string              `json:"title"`
	Summary   string              `json:"summary,omitempty"`
	Images    []analysis.Image    `json:"images,omitempty"`
	Specs     []analysis.MetaItem `json:"specs,omitempty"`
	SourceURL string              `json:"source_url,omitempty"`
}

// ArticleRecord 汇总文章页内容。
type ArticleRecord struct {
	Key       string             `json:"key"`
	Route     string             `json:"route"`
	Title     string             `json:"title"`
	Summary   string             `json:"summary,omitempty"`
	Sections  []analysis.Section `json:"sections,omitempty"`
	SourceURL string             `json:"source_url,omitempty"`
}

// FormContent 是可交付给 CMS 的表单定义。
type FormContent struct {
	Key          string               `json:"key"`
	Route        string               `json:"route"`
	Title        string               `json:"title,omitempty"`
	Fields       []analysis.FormField `json:"fields,omitempty"`
	Method       string               `json:"method"`
	SourceAction string               `json:"source_action,omitempty"`
	SubmitPolicy string               `json:"submit_policy"`
	PrivacyNote  string               `json:"privacy_note"`
}

// AssetRecord 记录复制到实例中的媒体及其来源。
type AssetRecord struct {
	URL         string `json:"url,omitempty"`
	SourcePath  string `json:"source_path,omitempty"`
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	RightsState string `json:"rights_state"`
}
