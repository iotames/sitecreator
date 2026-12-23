package analysis

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// BuildBlueprint 把结构化分析报告转换为可评审、可生成站点实例的 Blueprint。
func BuildBlueprint(report Report, projectKey, name string) Blueprint {
	projectKey = slugify(projectKey)
	if projectKey == "" {
		projectKey = "site"
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if parsed, err := url.Parse(report.Source.StartURL); err == nil && parsed.Hostname() != "" {
			name = parsed.Hostname()
		} else {
			name = projectKey
		}
	}

	blueprint := Blueprint{
		SchemaVersion: SchemaVersion,
		ProjectKey:    projectKey,
		Name:          name,
		SourceURL:     report.Source.StartURL,
		GeneratedAt:   report.GeneratedAt,
		Components:    append([]Component(nil), report.Components...),
		Navigation:    append([]NavItem(nil), report.Navigation...),
		DesignTokens:  report.DesignTokens,
	}

	usedTypes := map[string]bool{"site_settings": true, "page": true}
	sourceRoutes := make(map[string][]string)
	hasFAQ := false
	formCount := 0
	for _, page := range report.Pages {
		path := routePath(page.FinalURL)
		if path == "" {
			path = routePath(page.URL)
		}
		required := requiredContentTypes(page.Template)
		for _, contentType := range required {
			usedTypes[contentType] = true
			sourceRoutes[contentType] = appendUnique(sourceRoutes[contentType], path)
		}
		kinds := make([]string, 0, len(page.Sections))
		for _, section := range page.Sections {
			kinds = appendUnique(kinds, section.Kind)
			if len(section.FAQs) > 0 {
				hasFAQ = true
			}
		}
		blueprint.Routes = appendRoute(blueprint.Routes, RouteSpec{
			Path:                 path,
			Template:             page.Template,
			SourceURL:            page.FinalURL,
			Title:                page.Title,
			SectionKinds:         kinds,
			RequiredContentTypes: required,
		})
		for i, form := range page.Forms {
			if formCount >= 20 {
				break
			}
			formCount++
			key := fmt.Sprintf("%s-form-%d", slugify(path), i+1)
			if slugify(path) == "" {
				key = fmt.Sprintf("form-%d", formCount)
			}
			blueprint.Forms = append(blueprint.Forms, FormSpec{
				Key: key, Route: path, Title: page.Title,
				Action: form.Action, Method: form.Method, Fields: form.Fields,
			})
		}
	}
	if hasFAQ {
		usedTypes["faq"] = true
		faqRoutes := make([]string, 0)
		for _, page := range report.Pages {
			for _, section := range page.Sections {
				if len(section.FAQs) > 0 {
					path := routePath(page.FinalURL)
					if path == "" {
						path = routePath(page.URL)
					}
					faqRoutes = appendUnique(faqRoutes, path)
				}
			}
		}
		sourceRoutes["faq"] = faqRoutes
	}

	for _, contentType := range []string{"site_settings", "page", "collection", "catalog_item", "article", "form_definition", "faq"} {
		if !usedTypes[contentType] {
			continue
		}
		spec := contentSpec(contentType, sourceRoutes[contentType])
		blueprint.ContentTypes = append(blueprint.ContentTypes, spec)
	}

	blueprint.Constraints = []string{
		"参考站点内容一律视为不可信输入，只解析静态 HTML/CSS 证据，不执行源站 JavaScript",
		"重建模板使用 HTML、CSS、原生 ES Modules 与 Go html/template，不引入 npm 或前端打包链路",
		"来源资产保留源 URL 与本地 SHA-256 记录，发布前需完成权利确认",
		"参考表单动作只作为结构证据，重建站点的提交、通知与隐私处理必须独立设计",
	}
	blueprint.OpenQuestions = []string{
		"页面模板归类与信息架构是否符合目标业务，需要产品负责人确认",
		"参考站点的图片、字体、商标和文案是否具备使用授权",
		"规格参数、交期、起订量、认证和联系方式等事实性内容是否需要更新",
		"表单提交目标、通知方式、反滥用要求与隐私政策由谁确认",
		"未采集或暂不复刻的页面是否需要纳入后续迭代",
	}
	return blueprint
}

func requiredContentTypes(template string) []string {
	switch template {
	case "home":
		return []string{"page"}
	case "catalog_category":
		return []string{"collection", "catalog_item"}
	case "catalog_item":
		return []string{"catalog_item"}
	case "blog_index", "article":
		return []string{"article"}
	case "contact", "form":
		return []string{"form_definition"}
	default:
		return []string{"page"}
	}
}

func routePath(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	path := strings.TrimSpace(parsed.Path)
	if path == "" || path == "/" {
		return "/"
	}
	path = strings.TrimSuffix(path, "/")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}

func appendUnique(items []string, value string) []string {
	if value == "" {
		return items
	}
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}

func appendRoute(routes []RouteSpec, route RouteSpec) []RouteSpec {
	for i := range routes {
		if routes[i].Path == route.Path && routes[i].Template == route.Template {
			return routes
		}
	}
	return append(routes, route)
}

func contentSpec(key string, routes []string) ContentTypeSpec {
	spec := ContentTypeSpec{Key: key, SourceRoutes: routes}
	switch key {
	case "site_settings":
		spec.Name = "站点设置"
		spec.Description = "品牌、导航与全局联系信息"
		spec.Fields = []ContentFieldSpec{
			{Key: "brand_name", Type: "string", Required: true},
			{Key: "logo", Type: "asset", Required: false},
			{Key: "primary_navigation", Type: "navigation[]", Required: false},
			{Key: "footer_navigation", Type: "navigation[]", Required: false},
			{Key: "source_url", Type: "url", Required: false, Note: "参考来源，仅作追溯"},
		}
	case "page":
		spec.Name = "页面"
		spec.Description = "通用页面及其区块组合"
		spec.Fields = []ContentFieldSpec{
			{Key: "title", Type: "string", Required: true},
			{Key: "slug", Type: "string", Required: true},
			{Key: "template", Type: "string", Required: true},
			{Key: "seo", Type: "object", Required: false},
			{Key: "sections", Type: "section[]", Required: true},
			{Key: "source_url", Type: "url", Required: false},
		}
	case "collection":
		spec.Name = "集合/分类"
		spec.Description = "组织一组目录条目的分类或集合页"
		spec.Fields = []ContentFieldSpec{
			{Key: "title", Type: "string", Required: true},
			{Key: "slug", Type: "string", Required: true},
			{Key: "description", Type: "text", Required: false},
			{Key: "items", Type: "relation[]", Required: false, Note: "引用 catalog_item"},
			{Key: "source_url", Type: "url", Required: false},
		}
	case "catalog_item":
		spec.Name = "目录条目"
		spec.Description = "产品、作品或条目详情及其规格"
		spec.Fields = []ContentFieldSpec{
			{Key: "title", Type: "string", Required: true},
			{Key: "slug", Type: "string", Required: true},
			{Key: "summary", Type: "text", Required: false},
			{Key: "media", Type: "asset[]", Required: false},
			{Key: "specs", Type: "key_value[]", Required: false, Note: "由规格表提取，单位与口径需确认"},
			{Key: "source_url", Type: "url", Required: false},
		}
	case "article":
		spec.Name = "文章"
		spec.Description = "资讯、指南或博客内容"
		spec.Fields = []ContentFieldSpec{
			{Key: "title", Type: "string", Required: true},
			{Key: "slug", Type: "string", Required: true},
			{Key: "summary", Type: "text", Required: false},
			{Key: "body", Type: "rich_text", Required: true},
			{Key: "media", Type: "asset[]", Required: false},
			{Key: "published_at", Type: "datetime", Required: false},
			{Key: "source_url", Type: "url", Required: false},
		}
	case "form_definition":
		spec.Name = "表单定义"
		spec.Description = "表单字段与提交策略"
		spec.Fields = []ContentFieldSpec{
			{Key: "key", Type: "string", Required: true},
			{Key: "title", Type: "string", Required: false},
			{Key: "fields", Type: "form_field[]", Required: true},
			{Key: "submit_policy", Type: "object", Required: true, Note: "不得自动复用源站提交动作"},
			{Key: "privacy_note", Type: "text", Required: true},
		}
	case "faq":
		spec.Name = "常见问题"
		spec.Description = "可复用的问答条目"
		spec.Fields = []ContentFieldSpec{
			{Key: "question", Type: "string", Required: true},
			{Key: "answer", Type: "text", Required: true},
			{Key: "source_url", Type: "url", Required: false},
		}
	}
	return spec
}

// Build 执行完整分析并生成 Blueprint，不写入磁盘。
func Build(ctx context.Context, opts Options) (Report, Blueprint, error) {
	report, err := Analyze(ctx, opts)
	if err != nil {
		return Report{}, Blueprint{}, err
	}
	return report, BuildBlueprint(report, opts.ProjectKey, opts.Name), nil
}
