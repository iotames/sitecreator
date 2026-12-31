package rendering

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/iotames/sitecreator/lib/analysis"
)

// Generate 从 analysis.json 与 blueprint.json 生成独立、免编译的站点实例。
func Generate(ctx context.Context, opts Options) (Manifest, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opts.CaptureDir = strings.TrimSpace(opts.CaptureDir)
	opts.AnalysisDir = strings.TrimSpace(opts.AnalysisDir)
	opts.OutputDir = strings.TrimSpace(opts.OutputDir)
	if opts.CaptureDir == "" {
		return Manifest{}, fmt.Errorf("rendering: capture directory is required")
	}
	if opts.AnalysisDir == "" {
		opts.AnalysisDir = opts.CaptureDir
	}
	if opts.OutputDir == "" {
		return Manifest{}, fmt.Errorf("rendering: output directory is required")
	}
	report, err := analysis.LoadReport(filepath.Join(opts.AnalysisDir, "analysis.json"))
	if err != nil {
		return Manifest{}, err
	}
	blueprint, err := analysis.LoadBlueprint(filepath.Join(opts.AnalysisDir, "blueprint.json"))
	if err != nil {
		return Manifest{}, err
	}
	projectKey := strings.TrimSpace(opts.ProjectKey)
	if projectKey == "" {
		projectKey = blueprint.ProjectKey
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = blueprint.Name
	}
	if name == "" {
		name = projectKey
	}
	if err := os.MkdirAll(opts.OutputDir, 0o755); err != nil {
		return Manifest{}, fmt.Errorf("rendering: create output directory: %w", err)
	}

	sourceHost := sourceHostname(blueprint.SourceURL)
	routeSet := make(map[string]bool)
	for _, page := range report.Pages {
		routeSet[normalizeRoute(page.FinalURL)] = true
	}
	assetRecords, assetDest, err := copyReferencedAssets(ctx, opts.CaptureDir, opts.OutputDir, report)
	if err != nil {
		return Manifest{}, err
	}

	formKeysByRoute := make(map[string][]string)
	var formContents []FormContent
	for _, form := range blueprint.Forms {
		formKeysByRoute[form.Route] = append(formKeysByRoute[form.Route], form.Key)
		formContents = append(formContents, FormContent{
			Key: form.Key, Route: form.Route, Title: form.Title, Fields: form.Fields,
			Method: "POST", SourceAction: form.Action, SubmitPolicy: "inactive",
			PrivacyNote: "Submission endpoint, notifications, anti-abuse and privacy policy must be configured before production.",
		})
	}

	defaultLocale := NormalizeLocaleCode(siteLanguage(report))
	if !SupportedLocale(defaultLocale) {
		defaultLocale = LocaleEnglish
	}
	site := SiteContent{
		SchemaVersion: SchemaVersion,
		ProjectKey:    projectKey,
		Name:          name,
		Language:      defaultLocale,
		DefaultLocale: defaultLocale,
		Locales:       DefaultLocaleConfigs(),
		SourceURL:     blueprint.SourceURL,
		GeneratedAt:   time.Now().UTC(),
		Navigation:    localizeNavigation(blueprint.Navigation, sourceHost),
		DesignTokens:  blueprint.DesignTokens,
		Constraints:   blueprint.Constraints,
		OpenQuestions: blueprint.OpenQuestions,
	}
	pages := make([]PageContent, 0, len(report.Pages))
	for _, page := range report.Pages {
		pages = append(pages, pageContentFor(page, sourceHost, assetDest, formKeysByRoute))
	}
	collections := deriveCollections(pages)
	catalogItems := deriveCatalogItems(pages)
	articles := deriveArticles(pages)

	if err := writeJSON(filepath.Join(opts.OutputDir, "content", "site.json"), site); err != nil {
		return Manifest{}, err
	}
	if err := writeJSON(filepath.Join(opts.OutputDir, "content", "pages.json"), pages); err != nil {
		return Manifest{}, err
	}
	if err := writeJSON(filepath.Join(opts.OutputDir, "content", "collections.json"), collections); err != nil {
		return Manifest{}, err
	}
	if err := writeJSON(filepath.Join(opts.OutputDir, "content", "catalog_items.json"), catalogItems); err != nil {
		return Manifest{}, err
	}
	if err := writeJSON(filepath.Join(opts.OutputDir, "content", "articles.json"), articles); err != nil {
		return Manifest{}, err
	}
	if err := writeJSON(filepath.Join(opts.OutputDir, "content", "forms.json"), formContents); err != nil {
		return Manifest{}, err
	}
	if err := writeJSON(filepath.Join(opts.OutputDir, "content", "assets.json"), assetRecords); err != nil {
		return Manifest{}, err
	}

	templates, partials, err := writeTemplates(opts.OutputDir)
	if err != nil {
		return Manifest{}, err
	}
	stylesheetPath, appModulePath, err := writeStaticSource(opts.OutputDir)
	if err != nil {
		return Manifest{}, err
	}
	routes := make([]RouteRecord, 0, len(pages))
	for _, page := range pages {
		routes = append(routes, RouteRecord{Path: page.Route, Template: page.Template, Title: page.Title})
	}
	manifest := Manifest{
		SchemaVersion: SchemaVersion,
		ProjectKey:    projectKey,
		Name:          name,
		GeneratedAt:   site.GeneratedAt,
		Templates:     templates,
		Partials:      partials,
		ContentFiles: map[string]string{
			"site":          "content/site.json",
			"pages":         "content/pages.json",
			"collections":   "content/collections.json",
			"catalog_items": "content/catalog_items.json",
			"articles":      "content/articles.json",
			"forms":         "content/forms.json",
			"assets":        "content/assets.json",
		},
		StaticFiles: []string{stylesheetPath, appModulePath},
		Routes:      routes,
	}
	if err := writeJSON(filepath.Join(opts.OutputDir, "runtime-manifest.json"), manifest); err != nil {
		return Manifest{}, err
	}
	if opts.RenderPreview {
		previewDir := strings.TrimSpace(opts.PreviewDir)
		if previewDir == "" {
			previewDir = filepath.Join(opts.OutputDir, "dist")
		}
		if err := RenderStatic(ctx, opts.OutputDir, filepath.Clean(previewDir)); err != nil {
			return Manifest{}, err
		}
	}
	return manifest, nil
}

func siteLanguage(report analysis.Report) string {
	for _, page := range report.Pages {
		if strings.TrimSpace(page.Language) != "" {
			return strings.TrimSpace(page.Language)
		}
	}
	return "en"
}

func writeTemplates(outputDir string) (map[string]string, []string, error) {
	files, err := fs.Glob(templateFS, "assets/templates/*.html")
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(files)
	templates := make(map[string]string)
	var partials []string
	for _, file := range files {
		body, err := templateFS.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		base := path.Base(file)
		targetRel := path.Join("templates", base)
		if err := os.MkdirAll(filepath.Join(outputDir, "templates"), 0o755); err != nil {
			return nil, nil, err
		}
		if err := os.WriteFile(filepath.Join(outputDir, filepath.FromSlash(targetRel)), body, 0o644); err != nil {
			return nil, nil, err
		}
		if strings.HasPrefix(base, "_") {
			partials = append(partials, targetRel)
			continue
		}
		templates[strings.TrimSuffix(base, ".html")] = targetRel
	}
	return templates, partials, nil
}

func writeStaticSource(outputDir string) (string, string, error) {
	cssRel := "static/css/site.css"
	jsRel := "static/js/app.js"
	cssPath := filepath.Join(outputDir, filepath.FromSlash(cssRel))
	jsPath := filepath.Join(outputDir, filepath.FromSlash(jsRel))
	if err := os.MkdirAll(filepath.Dir(cssPath), 0o755); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(filepath.Dir(jsPath), 0o755); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(cssPath, []byte(stylesheetSource), 0o644); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(jsPath, []byte(appModuleSource), 0o644); err != nil {
		return "", "", err
	}
	return cssRel, jsRel, nil
}

type assetRef struct {
	LocalPath string
	URL       string
	Kind      string
}

func copyReferencedAssets(ctx context.Context, captureDir, outputDir string, report analysis.Report) ([]AssetRecord, map[string]string, error) {
	refs := collectAssetRefs(report)
	destinations := make(map[string]string)
	records := make([]AssetRecord, 0, len(refs))
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		clean := strings.TrimPrefix(path.Clean(filepath.ToSlash(ref.LocalPath)), "raw/assets/")
		if clean == "." || clean == "" || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			clean = path.Join(ref.Kind, path.Base(ref.LocalPath))
		}
		destWeb := path.Join("/static/media", clean)
		destFile := filepath.Join(outputDir, "static", "media", filepath.FromSlash(clean))
		sourceFile, err := safePath(captureDir, ref.LocalPath)
		if err != nil {
			return nil, nil, fmt.Errorf("rendering: asset %s: %w", ref.LocalPath, err)
		}
		digest, size, err := copyFileWithHash(sourceFile, destFile)
		if err != nil {
			return nil, nil, fmt.Errorf("rendering: copy asset %s: %w", ref.LocalPath, err)
		}
		destinations[ref.LocalPath] = destWeb
		records = append(records, AssetRecord{
			URL: ref.URL, SourcePath: ref.LocalPath, Path: destWeb, Kind: ref.Kind,
			SHA256: digest, Size: size, RightsState: "unknown",
		})
	}
	return records, destinations, nil
}

func collectAssetRefs(report analysis.Report) []assetRef {
	seen := make(map[string]bool)
	var refs []assetRef
	add := func(local, rawURL, kind string) {
		if local == "" || seen[local] {
			return
		}
		seen[local] = true
		refs = append(refs, assetRef{LocalPath: local, URL: rawURL, Kind: kind})
	}
	for _, page := range report.Pages {
		for _, image := range page.Images {
			add(image.LocalPath, image.URL, "image")
		}
		for _, section := range page.Sections {
			for _, image := range section.Images {
				add(image.LocalPath, image.URL, "image")
			}
			for _, card := range section.Cards {
				add(card.ImageLocal, card.Image, "image")
			}
		}
	}
	for _, font := range report.DesignTokens.Fonts {
		add(font.LocalPath, font.URL, "font")
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].LocalPath < refs[j].LocalPath })
	return refs
}

func copyFileWithHash(source, destination string) (string, int64, error) {
	sourceFile, err := os.Open(source)
	if err != nil {
		return "", 0, err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		_ = sourceFile.Close()
		return "", 0, err
	}
	destinationFile, err := os.Create(destination)
	if err != nil {
		_ = sourceFile.Close()
		return "", 0, err
	}
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(destinationFile, hash), sourceFile)
	sourceCloseErr := sourceFile.Close()
	closeErr := destinationFile.Close()
	if copyErr != nil {
		return "", 0, copyErr
	}
	if sourceCloseErr != nil {
		return "", 0, sourceCloseErr
	}
	if closeErr != nil {
		return "", 0, closeErr
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), size, nil
}

func pageContentFor(page analysis.Page, sourceHost string, assetDest map[string]string, formKeys map[string][]string) PageContent {
	route := normalizeRoute(page.FinalURL)
	if route == "" {
		route = normalizeRoute(page.URL)
	}
	sections := make([]analysis.Section, 0, len(page.Sections))
	for _, section := range page.Sections {
		sections = append(sections, localizeSection(section, sourceHost, assetDest))
	}
	description := ""
	for _, section := range sections {
		for _, text := range section.Text {
			description = text
			break
		}
		if description != "" {
			break
		}
	}
	return PageContent{
		SchemaVersion: SchemaVersion,
		Route:         route,
		Template:      page.Template,
		Title:         page.Title,
		Description:   truncateText(description, 180),
		SourceURL:     page.FinalURL,
		Sections:      sections,
		FormKeys:      append([]string(nil), formKeys[route]...),
	}
}

func localizeSection(section analysis.Section, sourceHost string, assetDest map[string]string) analysis.Section {
	out := section
	out.Images = make([]analysis.Image, len(section.Images))
	for i, image := range section.Images {
		out.Images[i] = image
		if dest := assetDest[image.LocalPath]; dest != "" {
			out.Images[i].LocalPath = dest
		}
	}
	out.Cards = make([]analysis.Card, len(section.Cards))
	for i, card := range section.Cards {
		out.Cards[i] = card
		if dest := assetDest[card.ImageLocal]; dest != "" {
			out.Cards[i].ImageLocal = dest
		}
		out.Cards[i].Link = localizeURL(card.Link, sourceHost)
	}
	out.CTAs = make([]analysis.CTA, len(section.CTAs))
	for i, cta := range section.CTAs {
		out.CTAs[i] = cta
		out.CTAs[i].URL = localizeURL(cta.URL, sourceHost)
	}
	if section.Form != nil {
		form := *section.Form
		form.Action = ""
		form.Method = "POST"
		out.Form = &form
	}
	return out
}

func localizeNavigation(items []analysis.NavItem, sourceHost string) []analysis.NavItem {
	out := make([]analysis.NavItem, len(items))
	for i, item := range items {
		out[i] = item
		out[i].URL = localizeURL(item.URL, sourceHost)
	}
	return out
}

func localizeURL(raw, sourceHost string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return raw
	}
	if !sameHost(parsed.Hostname(), sourceHost) {
		return raw
	}
	return normalizeRoute(parsed.String())
}

func sameHost(left, right string) bool {
	left = strings.TrimPrefix(strings.ToLower(left), "www.")
	right = strings.TrimPrefix(strings.ToLower(right), "www.")
	return left != "" && left == right
}

func sourceHostname(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func normalizeRoute(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	route := strings.TrimSpace(parsed.Path)
	if route == "" || route == "/" {
		return "/"
	}
	route = strings.TrimSuffix(route, "/")
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	return route
}

// NormalizeRoute 将站点路由规范为以 / 开头、无尾斜杠的形式。
func NormalizeRoute(raw string) string { return normalizeRoute(raw) }

func deriveCollections(pages []PageContent) []CollectionRecord {
	var collections []CollectionRecord
	for _, page := range pages {
		if page.Template != "catalog_category" {
			continue
		}
		record := CollectionRecord{Key: routeKey(page.Route), Route: page.Route, Title: page.Title, SourceURL: page.SourceURL}
		seen := make(map[string]bool)
		for _, section := range page.Sections {
			if record.Description == "" && len(section.Text) > 0 {
				record.Description = section.Text[0]
			}
			for _, card := range section.Cards {
				key := card.Link + "\x00" + card.Title
				if card.Title == "" || seen[key] {
					continue
				}
				seen[key] = true
				record.Items = append(record.Items, CollectionItem{
					Title: card.Title, Path: card.Link, Summary: card.Text, Image: card.ImageLocal, Meta: card.Meta,
				})
			}
		}
		collections = append(collections, record)
	}
	return collections
}

func deriveCatalogItems(pages []PageContent) []CatalogItemRecord {
	var items []CatalogItemRecord
	for _, page := range pages {
		if page.Template != "catalog_item" {
			continue
		}
		record := CatalogItemRecord{Key: routeKey(page.Route), Route: page.Route, Title: page.Title, SourceURL: page.SourceURL}
		seenImages := make(map[string]bool)
		for _, section := range page.Sections {
			if record.Summary == "" && len(section.Text) > 0 {
				record.Summary = strings.Join(section.Text, " ")
			}
			for _, image := range section.Images {
				if image.LocalPath != "" && !seenImages[image.LocalPath] {
					seenImages[image.LocalPath] = true
					record.Images = append(record.Images, image)
				}
			}
			for _, table := range section.Tables {
				for _, row := range table.Rows {
					if len(row) >= 2 {
						record.Specs = append(record.Specs, analysis.MetaItem{Label: row[0], Value: strings.Join(row[1:], " / ")})
					}
				}
			}
		}
		record.Summary = truncateText(record.Summary, 500)
		items = append(items, record)
	}
	return items
}

func deriveArticles(pages []PageContent) []ArticleRecord {
	var articles []ArticleRecord
	for _, page := range pages {
		if page.Template != "article" {
			continue
		}
		record := ArticleRecord{Key: routeKey(page.Route), Route: page.Route, Title: page.Title, Sections: page.Sections, SourceURL: page.SourceURL}
		for _, section := range page.Sections {
			if len(section.Text) > 0 {
				record.Summary = truncateText(strings.Join(section.Text, " "), 400)
				break
			}
		}
		articles = append(articles, record)
	}
	return articles
}

func routeKey(route string) string {
	value := strings.Trim(route, "/")
	if value == "" {
		return "home"
	}
	value = strings.ReplaceAll(value, "/", "-")
	value = strings.ToLower(value)
	var b strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func truncateText(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit])
}

func safePath(root, relative string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target, err := filepath.Abs(filepath.Join(rootAbs, filepath.FromSlash(relative)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, target)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path escapes root directory")
	}
	return target, nil
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("rendering: encode %s: %w", path, err)
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".content-*.tmp")
	if err != nil {
		return fmt.Errorf("rendering: create temporary %s: %w", path, err)
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if _, err := temp.Write(buffer.Bytes()); err != nil {
		_ = temp.Close()
		return fmt.Errorf("rendering: write %s: %w", path, err)
	}
	if err := temp.Chmod(0o644); err != nil {
		_ = temp.Close()
		return fmt.Errorf("rendering: chmod %s: %w", path, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("rendering: close %s: %w", path, err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("rendering: write %s: %w", path, err)
	}
	return nil
}
