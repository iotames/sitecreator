package rendering

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/iotames/sitecreator/lib/analysis"
)

var ErrRouteNotFound = errors.New("rendering: route not found")

// Renderer 使用同一套 Go 模板和 JSON 内容渲染所有页面。
type Renderer struct {
	manifest        Manifest
	site            SiteContent
	pages           []PageContent
	templates       *template.Template
	mirrorTemplates map[string]string
}

type renderData struct {
	Site          SiteContent
	Page          PageContent
	Route         string
	Locale        string
	DefaultLocale string
	IsDefault     bool
	LanguageLinks []languageLink
}

type languageLink struct {
	Code       string
	Label      string
	ShortLabel string
	URL        string
	Current    bool
}

// Load 从站点实例目录加载运行时清单、内容与模板。
func Load(siteDir string) (*Renderer, error) {
	manifest, err := LoadManifest(siteDir)
	if err != nil {
		return nil, err
	}
	site, pages, err := LoadContent(siteDir)
	if err != nil {
		return nil, err
	}
	return compileRenderer(siteDir, manifest, site, pages)
}

// LoadManifest 读取站点实例的运行时清单。
func LoadManifest(siteDir string) (Manifest, error) {
	return loadJSON[Manifest](filepath.Join(siteDir, "runtime-manifest.json"))
}

// LoadContent 读取站点级内容与页面内容文件。
func LoadContent(siteDir string) (SiteContent, []PageContent, error) {
	manifest, err := LoadManifest(siteDir)
	if err != nil {
		return SiteContent{}, nil, err
	}
	site, err := loadJSON[SiteContent](filepath.Join(siteDir, filepath.FromSlash(manifest.ContentFiles["site"])))
	if err != nil {
		return SiteContent{}, nil, err
	}
	pages, err := loadJSON[[]PageContent](filepath.Join(siteDir, filepath.FromSlash(manifest.ContentFiles["pages"])))
	if err != nil {
		return SiteContent{}, nil, err
	}
	return site, pages, nil
}

// LoadWithContent 使用外部提供的内容编译渲染器；模板与静态资源仍从站点目录加载。
func LoadWithContent(siteDir string, site SiteContent, pages []PageContent) (*Renderer, error) {
	manifest, err := LoadManifest(siteDir)
	if err != nil {
		return nil, err
	}
	return compileRenderer(siteDir, manifest, site, pages)
}

func compileRenderer(siteDir string, manifest Manifest, site SiteContent, pages []PageContent) (*Renderer, error) {
	site = NormalizeSiteContent(site)
	funcs := template.FuncMap{
		"siteLang": func(site SiteContent) string {
			if value := NormalizeLocaleCode(site.Language); SupportedLocale(value) {
				return value
			}
			return LocaleEnglish
		},
		"tr": uiText,
		"localizeURL": func(raw, locale, defaultLocale string) string {
			return LocalizeURL(raw, locale, defaultLocale)
		},
		"add": func(left, right int) int { return left + right },
		"localeLabel": func(locale string) string {
			for _, item := range DefaultLocaleConfigs() {
				if item.Code == NormalizeLocaleCode(locale) {
					return item.Label
				}
			}
			return locale
		},
		"isExternal": func(raw string) bool {
			parsed, err := url.Parse(strings.TrimSpace(raw))
			return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
		},
		"inputType": func(fieldType string) string {
			switch strings.ToLower(strings.TrimSpace(fieldType)) {
			case "email", "tel", "url", "number", "date", "checkbox", "radio", "password", "search", "time":
				return strings.ToLower(fieldType)
			default:
				return "text"
			}
		},
		"formContext": func(section analysis.Section, locale string) map[string]any {
			fields := []analysis.FormField(nil)
			if section.Form != nil {
				fields = section.Form.Fields
			}
			return map[string]any{"Key": section.Key, "Method": "POST", "Fields": fields, "Locale": locale}
		},
	}
	root := template.New("site").Funcs(funcs)
	for _, relative := range manifest.Partials {
		body, err := os.ReadFile(filepath.Join(siteDir, filepath.FromSlash(relative)))
		if err != nil {
			return nil, fmt.Errorf("rendering: read partial %s: %w", relative, err)
		}
		if _, err := root.Parse(string(body)); err != nil {
			return nil, fmt.Errorf("rendering: parse partial %s: %w", relative, err)
		}
	}
	for name, relative := range manifest.Templates {
		body, err := os.ReadFile(filepath.Join(siteDir, filepath.FromSlash(relative)))
		if err != nil {
			return nil, fmt.Errorf("rendering: read template %s: %w", relative, err)
		}
		if _, err := root.New(name).Parse(string(body)); err != nil {
			return nil, fmt.Errorf("rendering: parse template %s: %w", relative, err)
		}
	}
	mirrorTemplates := make(map[string]string, len(manifest.MirrorTemplates))
	for name, relative := range manifest.MirrorTemplates {
		body, err := os.ReadFile(filepath.Join(siteDir, filepath.FromSlash(relative)))
		if err != nil {
			return nil, fmt.Errorf("rendering: read mirror template %s: %w", relative, err)
		}
		mirrorTemplates[name] = string(body)
	}
	return &Renderer{manifest: manifest, site: site, pages: pages, templates: root, mirrorTemplates: mirrorTemplates}, nil
}

// RenderRoute 渲染指定路由到 w。
func (r *Renderer) RenderRoute(w io.Writer, route string) error {
	requestedRoute := normalizeRoute(route)
	route, locale, _ := ResolveRequestRoute(requestedRoute, r.site)
	for _, page := range r.pages {
		if normalizeRoute(page.Route) != route {
			continue
		}
		site := ResolveSiteLocale(r.site, locale)
		localizedPage := ResolvePageLocale(page, locale, r.site.DefaultLocale)
		links := make([]languageLink, 0, len(EnabledLocales(r.site)))
		for _, item := range EnabledLocales(r.site) {
			links = append(links, languageLink{
				Code:       item.Code,
				Label:      item.Label,
				ShortLabel: item.ShortLabel,
				URL:        RouteForLocale(page.Route, item.Code, r.site.DefaultLocale),
				Current:    item.Code == locale,
			})
		}
		data := renderData{
			Site:          site,
			Page:          localizedPage,
			Route:         page.Route,
			Locale:        locale,
			DefaultLocale: r.site.DefaultLocale,
			IsDefault:     locale == r.site.DefaultLocale,
			LanguageLinks: links,
		}
		if page.Mirror != nil {
			if err := r.renderMirrorRoute(w, page, localizedPage, site, locale, r.site.DefaultLocale); err != nil {
				return fmt.Errorf("rendering: render mirror route %s: %w", requestedRoute, err)
			}
			return nil
		}
		var buffer bytes.Buffer
		if err := r.templates.ExecuteTemplate(&buffer, page.Template, data); err != nil {
			return fmt.Errorf("rendering: execute route %s: %w", requestedRoute, err)
		}
		_, err := w.Write(buffer.Bytes())
		return err
	}
	return fmt.Errorf("%w: %s", ErrRouteNotFound, route)
}

const (
	cmsMarkerPrefix = "@@CMS:"
	cmsMarkerSuffix = "@@"
)

var (
	regexpHtmlOpenTag  = regexp.MustCompile(`(?i)<html\b[^>]*>`)
	regexpHtmlLangAttr = regexp.MustCompile(`(?i)\blang="[^"]*"`)
	regexpHrefValue    = regexp.MustCompile(`href="(/[^"]*)"`)
	regexpLeftoverMark = regexp.MustCompile(`@@CMS:[^@]+@@`)
)

func cmsMarker(name string) string {
	return cmsMarkerPrefix + name + cmsMarkerSuffix
}

// ResolveMirrorBlocks 计算当前语言下每个文本块的最终值，缺失翻译回退默认语言。
func ResolveMirrorBlocks(blocks []TextBlock, locale, defaultLocale string) map[string]string {
	locale = NormalizeLocaleCode(locale)
	defaultLocale = NormalizeLocaleCode(defaultLocale)
	resolved := make(map[string]string, len(blocks))
	for _, block := range blocks {
		value := block.Value
		if locale != "" && locale != defaultLocale {
			if translated, ok := block.Translations[locale]; ok && strings.TrimSpace(translated) != "" {
				value = translated
			}
		}
		resolved[block.Key] = value
	}
	return resolved
}

func (r *Renderer) renderMirrorRoute(w io.Writer, page PageContent, localized PageContent, site SiteContent, locale, defaultLocale string) error {
	templateHTML, ok := r.mirrorTemplates[page.Mirror.Template]
	if !ok {
		return fmt.Errorf("mirror template %q not found", page.Mirror.Template)
	}
	body := templateHTML
	values := ResolveMirrorBlocks(site.MirrorBlocks, locale, defaultLocale)
	for key, value := range ResolveMirrorBlocks(page.Mirror.TextBlocks, locale, defaultLocale) {
		values[key] = value
	}
	for key, value := range values {
		body = strings.ReplaceAll(body, cmsMarker(key), html.EscapeString(value))
	}
	body = strings.ReplaceAll(body, cmsMarker("title"), html.EscapeString(localized.Title))
	body = strings.ReplaceAll(body, cmsMarker("description"), html.EscapeString(localized.Description))
	body = setMirrorHTMLLang(body, locale)
	if NormalizeLocaleCode(locale) != NormalizeLocaleCode(defaultLocale) {
		body = localizeMirrorHrefs(body, locale, defaultLocale)
	}
	body = strings.ReplaceAll(body, cmsMarker("locale-switcher"), localeSwitcherHTML(page.Route, locale, site))
	body = regexpLeftoverMark.ReplaceAllString(body, "")
	_, err := io.WriteString(w, body)
	return err
}

func localeSwitcherHTML(route, current string, site SiteContent) string {
	var builder strings.Builder
	builder.WriteString(`<div class="site-locale-switcher" role="navigation" aria-label="Language">`)
	for _, item := range EnabledLocales(site) {
		label := item.ShortLabel
		if strings.TrimSpace(label) == "" {
			label = item.Label
		}
		if strings.TrimSpace(label) == "" {
			label = item.Code
		}
		if item.Code == NormalizeLocaleCode(current) {
			builder.WriteString(`<span class="site-locale-current" aria-current="true">` + html.EscapeString(label) + `</span>`)
			continue
		}
		href := RouteForLocale(route, item.Code, site.DefaultLocale)
		builder.WriteString(`<a class="site-locale-link" href="` + html.EscapeString(href) + `" hreflang="` + html.EscapeString(item.Code) + `">` + html.EscapeString(label) + `</a>`)
	}
	builder.WriteString(`</div>`)
	return builder.String()
}

func setMirrorHTMLLang(body, locale string) string {
	return regexpHtmlOpenTag.ReplaceAllStringFunc(body, func(tag string) string {
		if regexpHtmlLangAttr.MatchString(tag) {
			return regexpHtmlLangAttr.ReplaceAllString(tag, `lang="`+html.EscapeString(locale)+`"`)
		}
		return strings.TrimSuffix(tag, ">") + ` lang="` + html.EscapeString(locale) + `">`
	})
}

func localizeMirrorHrefs(body, locale, defaultLocale string) string {
	return regexpHrefValue.ReplaceAllStringFunc(body, func(match string) string {
		raw := strings.TrimSuffix(strings.TrimPrefix(match, `href="`), `"`)
		if strings.HasPrefix(raw, "/static/") || strings.HasPrefix(raw, "//") {
			return match
		}
		return `href="` + html.EscapeString(LocalizeURL(raw, locale, defaultLocale)) + `"`
	})
}

// Routes 返回实例中的全部路由。
func (r *Renderer) Routes() []RouteRecord {
	return append([]RouteRecord(nil), r.manifest.Routes...)
}

// RenderStatic 将站点全部路由渲染为静态 HTML，并复制静态资源到输出目录。
func RenderStatic(ctx context.Context, siteDir, outDir string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	renderer, err := Load(siteDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("rendering: create static output: %w", err)
	}
	if err := copyDirectory(filepath.Join(siteDir, "static"), filepath.Join(outDir, "static")); err != nil {
		return fmt.Errorf("rendering: copy static assets: %w", err)
	}
	for _, locale := range EnabledLocales(renderer.site) {
		for _, page := range renderer.pages {
			if err := ctx.Err(); err != nil {
				return err
			}
			localizedRoute := RouteForLocale(page.Route, locale.Code, renderer.site.DefaultLocale)
			targetRel := "index.html"
			if route := normalizeRoute(localizedRoute); route != "/" {
				targetRel = filepath.ToSlash(filepath.Join(strings.TrimPrefix(route, "/"), "index.html"))
			}
			target, err := safePath(outDir, targetRel)
			if err != nil {
				return fmt.Errorf("rendering: output route %s: %w", localizedRoute, err)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			file, err := os.Create(target)
			if err != nil {
				return err
			}
			renderErr := renderer.RenderRoute(file, localizedRoute)
			closeErr := file.Close()
			if renderErr != nil {
				return renderErr
			}
			if closeErr != nil {
				return closeErr
			}
		}
	}
	return nil
}

func copyDirectory(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", source)
	}
	return filepath.WalkDir(source, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, current)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		sourceInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if targetInfo, statErr := os.Stat(target); statErr == nil && !targetInfo.IsDir() &&
			targetInfo.Size() == sourceInfo.Size() && !targetInfo.ModTime().Before(sourceInfo.ModTime()) {
			return nil
		}
		input, err := os.Open(current)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			_ = input.Close()
			return err
		}
		output, err := os.Create(target)
		if err != nil {
			_ = input.Close()
			return err
		}
		_, copyErr := io.Copy(output, input)
		inputCloseErr := input.Close()
		closeErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if inputCloseErr != nil {
			return inputCloseErr
		}
		return closeErr
	})
}

func loadJSON[T any](path string) (T, error) {
	var value T
	data, err := os.ReadFile(path)
	if err != nil {
		return value, fmt.Errorf("rendering: read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return value, fmt.Errorf("rendering: decode %s: %w", path, err)
	}
	return value, nil
}
