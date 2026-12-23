package rendering

import (
	"net/url"
	"strings"

	"github.com/iotames/sitecreator/lib/analysis"
)

const (
	LocaleEnglish = "en-US"
	LocaleChinese = "zh-CN"
)

// LocaleConfig 是站点可启用语言及其展示名称。
type LocaleConfig struct {
	Code       string `json:"code"`
	Label      string `json:"label"`
	ShortLabel string `json:"short_label,omitempty"`
	Enabled    bool   `json:"enabled"`
}

// FooterLink 是页脚中的文字链接。
type FooterLink struct {
	Text string `json:"text"`
	URL  string `json:"url,omitempty"`
}

// FooterColumn 是站点级页脚信息列，支持链接、联系方式与社交网络。
type FooterColumn struct {
	Title string       `json:"title"`
	Kind  string       `json:"kind,omitempty"`
	Text  []string     `json:"text,omitempty"`
	Links []FooterLink `json:"links,omitempty"`
}

// SiteLocalization 是按语言覆盖的站点级内容。
type SiteLocalization struct {
	Name       string             `json:"name,omitempty"`
	Navigation []analysis.NavItem `json:"navigation,omitempty"`
	Footer     []FooterColumn     `json:"footer,omitempty"`
}

// PageLocalization 是按语言覆盖的页面内容。
type PageLocalization struct {
	Title       string             `json:"title,omitempty"`
	Description string             `json:"description,omitempty"`
	Sections    []analysis.Section `json:"sections,omitempty"`
}

// SupportedLocale 判断语言代码是否属于当前支持的中英双语集合。
func SupportedLocale(code string) bool {
	code = NormalizeLocaleCode(code)
	return code == LocaleEnglish || code == LocaleChinese
}

// NormalizeLocaleCode 将常见简写统一为 BCP 47 中英语言代码。
func NormalizeLocaleCode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "en", "en-us", "en_us":
		return LocaleEnglish
	case "zh", "zh-cn", "zh_cn", "zh-hans":
		return LocaleChinese
	default:
		return strings.TrimSpace(raw)
	}
}

// DefaultLocaleConfigs 返回系统固定支持的中英语言配置。
func DefaultLocaleConfigs() []LocaleConfig {
	return []LocaleConfig{
		{Code: LocaleEnglish, Label: "English", ShortLabel: "EN", Enabled: true},
		{Code: LocaleChinese, Label: "简体中文", ShortLabel: "中文", Enabled: true},
	}
}

// NormalizeSiteContent 补齐旧站点文档缺失的语言配置，不改变已有内容。
func NormalizeSiteContent(site SiteContent) SiteContent {
	site.DefaultLocale = NormalizeLocaleCode(site.DefaultLocale)
	if site.DefaultLocale == "" {
		site.DefaultLocale = NormalizeLocaleCode(site.Language)
	}
	if !SupportedLocale(site.DefaultLocale) {
		site.DefaultLocale = LocaleEnglish
	}
	site.Language = site.DefaultLocale
	existing := make(map[string]LocaleConfig, len(site.Locales))
	for _, locale := range site.Locales {
		code := NormalizeLocaleCode(locale.Code)
		if !SupportedLocale(code) {
			continue
		}
		if locale.Label == "" {
			if code == LocaleChinese {
				locale.Label = "简体中文"
			} else {
				locale.Label = "English"
			}
		}
		locale.Code = code
		existing[code] = locale
	}
	normalized := DefaultLocaleConfigs()
	for index := range normalized {
		if configured, ok := existing[normalized[index].Code]; ok {
			configured.Code = normalized[index].Code
			normalized[index] = configured
		}
		if normalized[index].Code == site.DefaultLocale {
			normalized[index].Enabled = true
		}
	}
	site.Locales = normalized
	if len(site.Translations) > 0 {
		translations := make(map[string]SiteLocalization, len(site.Translations))
		for code, translation := range site.Translations {
			code = NormalizeLocaleCode(code)
			if SupportedLocale(code) {
				translations[code] = translation
			}
		}
		site.Translations = translations
	}
	return site
}

// EnabledLocales 返回已启用语言，始终包含默认语言。
func EnabledLocales(site SiteContent) []LocaleConfig {
	site = NormalizeSiteContent(site)
	items := make([]LocaleConfig, 0, len(site.Locales))
	for _, locale := range site.Locales {
		if locale.Enabled || locale.Code == site.DefaultLocale {
			items = append(items, locale)
		}
	}
	return items
}

// ResolveSiteLocale 按语言合入站点名称、导航与页脚，缺失时回退默认内容。
func ResolveSiteLocale(site SiteContent, locale string) SiteContent {
	site = NormalizeSiteContent(site)
	locale = NormalizeLocaleCode(locale)
	if !SupportedLocale(locale) {
		locale = site.DefaultLocale
	}
	resolved := site
	resolved.Language = locale
	translation, ok := site.Translations[locale]
	if ok {
		if strings.TrimSpace(translation.Name) != "" {
			resolved.Name = translation.Name
		}
		if translation.Navigation != nil {
			resolved.Navigation = append([]analysis.NavItem(nil), translation.Navigation...)
		}
		if translation.Footer != nil {
			resolved.Footer = append([]FooterColumn(nil), translation.Footer...)
		}
	}
	return resolved
}

// ResolvePageLocale 按语言合入页面标题、摘要和区块。
func ResolvePageLocale(page PageContent, locale, defaultLocale string) PageContent {
	locale = NormalizeLocaleCode(locale)
	defaultLocale = NormalizeLocaleCode(defaultLocale)
	resolved := page
	translation, ok := page.Translations[locale]
	if !ok {
		return resolved
	}
	if title := strings.TrimSpace(translation.Title); title != "" {
		resolved.Title = title
	}
	if description := strings.TrimSpace(translation.Description); description != "" {
		resolved.Description = description
	}
	if translation.Sections != nil {
		resolved.Sections = translation.Sections
	}
	return resolved
}

// LocalePathPrefix 返回语言在 URL 中使用的短前缀。
func LocalePathPrefix(locale string) string {
	if NormalizeLocaleCode(locale) == LocaleChinese {
		return "zh"
	}
	return "en"
}

// RouteForLocale 为页面路由生成指定语言的规范路径；默认语言不带前缀。
func RouteForLocale(route, locale, defaultLocale string) string {
	route = normalizeRoute(route)
	locale = NormalizeLocaleCode(locale)
	defaultLocale = NormalizeLocaleCode(defaultLocale)
	if locale == "" || locale == defaultLocale {
		return route
	}
	prefix := "/" + LocalePathPrefix(locale)
	if route == "/" {
		return prefix
	}
	return prefix + route
}

// ResolveRequestRoute 从请求路径解析页面路由与语言。
func ResolveRequestRoute(rawPath string, site SiteContent) (string, string, bool) {
	site = NormalizeSiteContent(site)
	route := normalizeRoute(rawPath)
	for _, locale := range DefaultLocaleConfigs() {
		prefix := "/" + LocalePathPrefix(locale.Code)
		if route == prefix {
			return "/", locale.Code, true
		}
		if strings.HasPrefix(route, prefix+"/") {
			return normalizeRoute(strings.TrimPrefix(route, prefix)), locale.Code, true
		}
	}
	return route, site.DefaultLocale, false
}

// LocalizeURL 为内部链接补全当前语言前缀，外链、锚点与联系方式保持原样。
func LocalizeURL(raw, locale, defaultLocale string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if parsed.IsAbs() || parsed.Host != "" || strings.HasPrefix(raw, "mailto:") || strings.HasPrefix(raw, "tel:") {
		return raw
	}
	if !strings.HasPrefix(parsed.Path, "/") {
		return raw
	}
	path := parsed.Path
	for _, candidate := range DefaultLocaleConfigs() {
		prefix := "/" + LocalePathPrefix(candidate.Code)
		if path == prefix {
			path = "/"
			break
		}
		if strings.HasPrefix(path, prefix+"/") {
			path = strings.TrimPrefix(path, prefix)
			break
		}
	}
	localized := RouteForLocale(path, locale, defaultLocale)
	result := localized
	if parsed.RawQuery != "" {
		result += "?" + parsed.RawQuery
	}
	if parsed.Fragment != "" {
		result += "#" + parsed.Fragment
	}
	return result
}

var localizedText = map[string]map[string]string{
	LocaleEnglish: {
		"skip_content":    "Skip to content",
		"primary_nav":     "Primary navigation",
		"language":        "Language",
		"footer_nav":      "Footer navigation",
		"breadcrumb":      "Breadcrumb",
		"home":            "Home",
		"view_details":    "View details",
		"read_more":       "Read more",
		"learn_more":      "Learn more",
		"contact_us":      "Contact us",
		"request_sample":  "Request a free swatch",
		"request_match":   "Request fabric matching",
		"related":         "Related fabrics",
		"faq":             "Frequently asked questions",
		"form_submit":     "Submit inquiry",
		"form_select":     "Please select",
		"form_required":   "required",
		"catalogue":       "Fabric catalogue",
		"all_categories":  "All collections",
		"product_details": "Fabric details",
		"specifications":  "Fabric specifications",
		"back_to_list":    "Back to collection",
		"quote_note":      "We will reply with fabric availability, MOQ and lead time.",
		"copyright":       "Fabric sourcing and development for apparel brands.",
		"not_found_title": "Page not found",
		"not_found_copy":  "The requested page does not exist.",
		"return_home":     "Return to home",
	},
	LocaleChinese: {
		"skip_content":    "跳到正文",
		"primary_nav":     "主导航",
		"language":        "语言",
		"footer_nav":      "页脚导航",
		"breadcrumb":      "面包屑导航",
		"home":            "首页",
		"view_details":    "查看详情",
		"read_more":       "阅读全文",
		"learn_more":      "了解更多",
		"contact_us":      "联系我们",
		"request_sample":  "申请免费样布",
		"request_match":   "申请面料匹配",
		"related":         "相关面料",
		"faq":             "常见问题",
		"form_submit":     "提交询盘",
		"form_select":     "请选择",
		"form_required":   "必填",
		"catalogue":       "面料目录",
		"all_categories":  "全部系列",
		"product_details": "面料详情",
		"specifications":  "面料规格",
		"back_to_list":    "返回系列",
		"quote_note":      "我们会回复面料库存、起订量与交期信息。",
		"copyright":       "为服装品牌提供面料采购与开发服务。",
		"not_found_title": "页面不存在",
		"not_found_copy":  "您访问的页面不存在或已被移动。",
		"return_home":     "返回首页",
	},
}

func uiText(locale, key string) string {
	locale = NormalizeLocaleCode(locale)
	if values, ok := localizedText[locale]; ok {
		if value, exists := values[key]; exists {
			return value
		}
	}
	if value, exists := localizedText[LocaleEnglish][key]; exists {
		return value
	}
	return key
}
