package rendering

import (
	"encoding/json"
	"html"
	"strings"
)

// SEOMetadata 只承载来源数据支持的事实，不生成无依据的结构化声明。
type SEOMetadata struct {
	Title          string         `json:"title,omitempty"`
	Description    string         `json:"description,omitempty"`
	CanonicalURL   string         `json:"canonical_url,omitempty"`
	SiteName       string         `json:"site_name,omitempty"`
	Locale         string         `json:"locale,omitempty"`
	ImageURL       string         `json:"image_url,omitempty"`
	Type           string         `json:"type,omitempty"`
	StructuredData map[string]any `json:"structured_data,omitempty"`
}

// BuildSEOMetadata 从已解析的页面/站点数据构造 SEO 元数据。
func BuildSEOMetadata(site SiteContent, page PageContent, locale, baseURL string) SEOMetadata {
	localized := ResolvePageLocale(page, locale, site.DefaultLocale)
	meta := SEOMetadata{
		Title: strings.TrimSpace(localized.Title), Description: strings.TrimSpace(localized.Description),
		SiteName: strings.TrimSpace(site.Name), Locale: locale, Type: "website",
	}
	if baseURL != "" {
		meta.CanonicalURL = strings.TrimRight(baseURL, "/") + RouteForLocale(page.Route, locale, site.DefaultLocale)
	}
	if site.AssetSlots != nil {
		meta.ImageURL = strings.TrimSpace(site.AssetSlots["brand:logo"])
	}
	if meta.Title != "" {
		data := map[string]any{"@context": "https://schema.org", "@type": "WebPage", "name": meta.Title}
		if locale != "" {
			data["inLanguage"] = locale
		}
		if meta.Description != "" {
			data["description"] = meta.Description
		}
		if meta.CanonicalURL != "" {
			data["url"] = meta.CanonicalURL
		}
		if meta.SiteName != "" {
			data["isPartOf"] = map[string]any{"@type": "WebSite", "name": meta.SiteName}
		}
		meta.StructuredData = data
	}
	return meta
}

// HeadTags 输出确定顺序的 meta/link/JSON-LD 标签；空字段不输出。
func (m SEOMetadata) HeadTags() string {
	var builder strings.Builder
	writeMeta := func(attribute, name, content string) {
		if strings.TrimSpace(content) == "" {
			return
		}
		builder.WriteString(`<meta ` + attribute + `="` + html.EscapeString(name) + `" content="` + html.EscapeString(content) + `">` + "\n")
	}
	if m.CanonicalURL != "" {
		builder.WriteString(`<link rel="canonical" href="` + html.EscapeString(m.CanonicalURL) + `">` + "\n")
	}
	writeMeta("name", "description", m.Description)
	writeMeta("property", "og:title", m.Title)
	writeMeta("property", "og:description", m.Description)
	writeMeta("property", "og:type", m.Type)
	writeMeta("property", "og:url", m.CanonicalURL)
	writeMeta("property", "og:site_name", m.SiteName)
	writeMeta("property", "og:locale", m.Locale)
	writeMeta("property", "og:image", m.ImageURL)
	writeMeta("name", "twitter:card", ternary(m.ImageURL != "", "summary_large_image", "summary"))
	writeMeta("name", "twitter:title", m.Title)
	writeMeta("name", "twitter:description", m.Description)
	if len(m.StructuredData) > 0 {
		raw, err := json.Marshal(m.StructuredData)
		if err == nil {
			safe := strings.ReplaceAll(string(raw), "<", `\u003c`)
			builder.WriteString(`<script type="application/ld+json">` + safe + `</script>` + "\n")
		}
	}
	return builder.String()
}

func ternary(condition bool, whenTrue, whenFalse string) string {
	if condition {
		return whenTrue
	}
	return whenFalse
}

// InjectSEOHead 把 SEO 标签插入文档 </head> 之前；已存在 canonical 或没有可输出标签时不修改。
func InjectSEOHead(document string, meta SEOMetadata) string {
	tags := meta.HeadTags()
	if tags == "" {
		return document
	}
	lower := strings.ToLower(document)
	if strings.Contains(lower, `rel="canonical"`) {
		return document
	}
	index := strings.Index(lower, "</head>")
	if index < 0 {
		return document
	}
	return document[:index] + tags + document[index:]
}

// SitemapXML 生成 Sitemap（包含启用的 Locale 备用链接）。
func SitemapXML(baseURL string, routes []RouteRecord, locales []LocaleConfig, defaultLocale string) string {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	builder.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">` + "\n")
	base := strings.TrimRight(baseURL, "/")
	for _, route := range routes {
		if strings.TrimSpace(route.Path) == "" {
			continue
		}
		if len(locales) == 0 {
			builder.WriteString(`  <url><loc>` + html.EscapeString(base+route.Path) + `</loc></url>` + "\n")
			continue
		}
		for _, locale := range locales {
			locURL := base + RouteForLocale(route.Path, locale.Code, defaultLocale)
			builder.WriteString(`  <url><loc>` + html.EscapeString(locURL) + `</loc>`)
			for _, alternate := range locales {
				alternateURL := base + RouteForLocale(route.Path, alternate.Code, defaultLocale)
				builder.WriteString(`<xhtml:link rel="alternate" hreflang="` + html.EscapeString(alternate.Code) + `" href="` + html.EscapeString(alternateURL) + `"/>`)
			}
			builder.WriteString(`</url>` + "\n")
		}
	}
	builder.WriteString(`</urlset>` + "\n")
	return builder.String()
}

// RobotsTxt 生成指向 sitemap 的 robots.txt。
func RobotsTxt(baseURL string) string {
	return "User-agent: *\nAllow: /\nSitemap: " + strings.TrimRight(baseURL, "/") + "/sitemap.xml\n"
}
