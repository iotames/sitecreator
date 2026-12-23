package analysis

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/iotames/sitecreator/lib/capture"
	"golang.org/x/net/html"
)

// Analyze 读取一次采集结果，输出页面结构、组件、设计令牌与缺口。
func Analyze(ctx context.Context, opts Options) (Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opts.CaptureDir = strings.TrimSpace(opts.CaptureDir)
	if opts.CaptureDir == "" {
		return Report{}, fmt.Errorf("analysis: capture directory is required")
	}
	manifest, err := capture.LoadManifest(opts.CaptureDir)
	if err != nil {
		return Report{}, err
	}
	if len(manifest.Pages) == 0 {
		return Report{}, fmt.Errorf("analysis: capture manifest contains no pages")
	}

	report := Report{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   time.Now().UTC(),
		Source: Source{
			StartURL:     manifest.StartURL,
			Mode:         manifest.Mode,
			CapturedAt:   manifest.GeneratedAt,
			PageCount:    manifest.Stats.PageCount,
			AssetCount:   manifest.Stats.AssetCount,
			SkippedCount: manifest.Stats.SkippedCount,
		},
	}
	assetIndex := buildAssetIndex(manifest.Assets)
	navSeen := make(map[string]bool)
	var inlineCSS []string

	for _, captured := range manifest.Pages {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		page, styles, nav, err := analyzeCapturedPage(opts.CaptureDir, captured, assetIndex)
		if err != nil {
			return Report{}, err
		}
		report.Pages = append(report.Pages, page)
		inlineCSS = append(inlineCSS, styles...)
		for _, item := range nav {
			key := item.Region + "\x00" + item.Text + "\x00" + item.URL
			if navSeen[key] {
				continue
			}
			navSeen[key] = true
			if len(report.Navigation) < 120 {
				report.Navigation = append(report.Navigation, item)
			}
		}
	}

	report.DesignTokens = extractDesignTokens(opts.CaptureDir, manifest, inlineCSS)
	report.Components = aggregateComponents(report.Pages)
	report.Gaps = collectGaps(manifest, report.Pages)
	return report, nil
}

func buildAssetIndex(assets []capture.Asset) map[string]string {
	index := make(map[string]string)
	for _, asset := range assets {
		if asset.LocalPath == "" || asset.Error != "" {
			continue
		}
		if _, ok := index[asset.URL]; !ok {
			index[asset.URL] = asset.LocalPath
		}
		if parsed, err := url.Parse(asset.URL); err == nil {
			parsed.Fragment = ""
			noQuery := *parsed
			noQuery.RawQuery = ""
			for _, key := range []string{parsed.String(), noQuery.String()} {
				if _, ok := index[key]; !ok {
					index[key] = asset.LocalPath
				}
			}
		}
	}
	return index
}

func analyzeCapturedPage(captureDir string, captured capture.Page, assetIndex map[string]string) (Page, []string, []NavItem, error) {
	localFile, err := safeCapturePath(captureDir, captured.LocalPath)
	if err != nil {
		return Page{}, nil, nil, fmt.Errorf("analysis: page %s: %w", captured.URL, err)
	}
	body, err := os.ReadFile(localFile)
	if err != nil {
		return Page{}, nil, nil, fmt.Errorf("analysis: read page %s: %w", captured.URL, err)
	}
	doc, err := parseHTML(body)
	if err != nil {
		return Page{}, nil, nil, fmt.Errorf("analysis: parse page %s: %w", captured.URL, err)
	}

	baseRaw := captured.FinalURL
	if baseRaw == "" {
		baseRaw = captured.URL
	}
	base, err := url.Parse(baseRaw)
	if err != nil || base.Host == "" {
		return Page{}, nil, nil, fmt.Errorf("analysis: invalid page URL %q", baseRaw)
	}
	ctx := &pageContext{base: base, assetIndex: assetIndex}

	title := strings.TrimSpace(captured.Title)
	if title == "" {
		if titleNode := findFirst(doc, "title"); titleNode != nil {
			title = truncate(nodeText(titleNode), 180)
		}
	}
	headings := extractHeadings(doc)
	forms := extractForms(doc, ctx)
	sections := extractSections(doc, ctx)
	template := classifyTemplate(base, title, sections, len(forms) > 0)

	page := Page{
		URL:       captured.URL,
		FinalURL:  baseRaw,
		LocalPath: filepath.ToSlash(captured.LocalPath),
		Title:     title,
		Template:  template,
		Language:  documentLanguage(doc),
		Depth:     captured.Depth,
		Headings:  headings,
		Sections:  sections,
		Links:     extractLinks(doc, ctx),
		Images:    extractImages(doc, ctx),
		Forms:     forms,
		CTAs:      extractCTAs(doc, ctx, true),
	}
	if len(page.Images) > 80 {
		page.Images = page.Images[:80]
	}
	return page, extractInlineStyles(doc), extractNav(doc, ctx), nil
}

func documentLanguage(doc *html.Node) string {
	var language string
	walk(doc, func(n *html.Node) {
		if language == "" && n.Type == html.ElementNode && n.Data == "html" {
			language = truncate(attrValue(n, "lang"), 40)
		}
	})
	return language
}

func safeCapturePath(root, relative string) (string, error) {
	relative = strings.TrimSpace(relative)
	if relative == "" {
		return "", fmt.Errorf("empty local path")
	}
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
		return "", fmt.Errorf("path escapes capture directory")
	}
	return target, nil
}

func classifyTemplate(base *url.URL, title string, sections []Section, hasForm bool) string {
	path := strings.ToLower(strings.TrimSpace(base.Path))
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return "home"
	}
	segments := strings.Split(trimmed, "/")
	if hasPathMarker(trimmed, "product-category", "product_cat", "collections", "collection", "catalog", "category", "shop") {
		return "catalog_category"
	}
	if hasPathMarker(trimmed, "product", "products", "item") {
		return "catalog_item"
	}
	if trimmed == "blog" || trimmed == "news" || trimmed == "articles" || trimmed == "insights" || trimmed == "resources" {
		return "blog_index"
	}
	if hasPathMarker(trimmed, "blog", "news", "articles", "insights") {
		return "article"
	}
	if hasPathMarker(trimmed, "contact", "inquiry", "enquiry") {
		return "contact"
	}
	if hasPathMarker(trimmed, "how-to", "guide", "tutorial") {
		return "article"
	}
	lowerTitle := strings.ToLower(title)
	if strings.HasPrefix(lowerTitle, "how to ") || strings.Contains(lowerTitle, " guide") {
		return "article"
	}
	if sectionsContainKind(sections, "comment_form") && !sectionsContainKind(sections, "contact_form") {
		return "article"
	}
	if sectionsContainKind(sections, "contact_form") && hasForm {
		return "form"
	}
	if len(segments) == 1 {
		return "page"
	}
	return "page"
}

func hasPathMarker(path string, markers ...string) bool {
	segments := strings.Split(path, "/")
	for _, segment := range segments {
		for _, marker := range markers {
			if segment == marker || strings.HasPrefix(segment, marker+"-") || strings.HasPrefix(segment, marker+"_") {
				return true
			}
		}
	}
	return false
}

func sectionsContainKind(sections []Section, kind string) bool {
	for _, section := range sections {
		if section.Kind == kind {
			return true
		}
	}
	return false
}

func extractSections(doc *html.Node, ctx *pageContext) []Section {
	var roots []*html.Node
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "section" {
			return
		}
		if hasAncestorTag(n, "section") || hasChromeAncestor(n) {
			return
		}
		roots = append(roots, n)
	})
	if len(roots) == 0 {
		root := findFirst(doc, "main")
		if root == nil {
			root = findFirst(doc, "body")
		}
		if root == nil {
			root = doc
		}
		roots = splitByDirectHeadings(root)
	}
	var sections []Section
	for _, root := range roots {
		parts := splitByDirectHeadings(root)
		for _, part := range parts {
			sections = append(sections, buildCompositeSections(part, ctx)...)
		}
	}
	used := make(map[string]int)
	for i := range sections {
		base := slugify(sections[i].Key)
		if base == "" {
			base = sections[i].Kind
		}
		used[base]++
		if used[base] > 1 {
			sections[i].Key = fmt.Sprintf("%s-%d", base, used[base])
		} else {
			sections[i].Key = base
		}
	}
	return sections
}

func buildCompositeSections(root *html.Node, ctx *pageContext) []Section {
	base := buildSection(root, ctx)
	if len(base.FAQs) == 0 && len(base.Cards) < 2 {
		return []Section{base}
	}
	var children []Section
	baseKey := base.Key
	if baseKey == "" {
		baseKey = slugify(base.Heading)
	}
	primaryKind := base.Kind
	splitCards := len(base.Cards) >= 2 && (len(base.Tables) > 0 || primaryKind != "card_grid")
	splitFAQs := len(base.FAQs) > 0 && (len(base.Tables) > 0 || primaryKind != "faq")
	if splitCards {
		child := Section{
			Key:        baseKey + "-cards",
			Kind:       "card_grid",
			Heading:    matchingSubheading(base.Subheadings, "recommend", "related", "product", "collection"),
			Cards:      base.Cards,
			SourceHint: base.SourceHint,
		}
		children = append(children, child)
		base.Cards = nil
	}
	if splitFAQs {
		child := Section{
			Key:        baseKey + "-faq",
			Kind:       "faq",
			Heading:    matchingSubheading(base.Subheadings, "faq", "question"),
			FAQs:       base.FAQs,
			SourceHint: base.SourceHint,
		}
		children = append(children, child)
		base.FAQs = nil
	}
	base.Kind = classifySectionKind(root, base.Heading, false, base)
	if len(base.Text) == 0 && len(base.Cards) == 0 && len(base.Tables) == 0 && len(base.FAQs) == 0 && base.Form == nil && len(base.CTAs) == 0 && len(base.Images) == 0 {
		return children
	}
	return append([]Section{base}, children...)
}

func matchingSubheading(subheadings []string, markers ...string) string {
	for _, subheading := range subheadings {
		lower := strings.ToLower(subheading)
		for _, marker := range markers {
			if strings.Contains(lower, marker) {
				return subheading
			}
		}
	}
	return ""
}

func splitByDirectHeadings(root *html.Node) []*html.Node {
	var major []*html.Node
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && (child.Data == "h1" || child.Data == "h2") {
			major = append(major, child)
		}
	}
	if len(major) < 2 {
		return []*html.Node{root}
	}
	var groups []*html.Node
	var current *html.Node
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && (child.Data == "h1" || child.Data == "h2") {
			current = &html.Node{Type: html.ElementNode, Data: "div"}
			groups = append(groups, current)
		}
		if current != nil {
			appendParsedNode(current, cloneHTMLNode(child))
		}
	}
	if len(groups) == 0 {
		return []*html.Node{root}
	}
	return groups
}

func appendParsedNode(parent, child *html.Node) {
	child.Parent = parent
	child.PrevSibling = parent.LastChild
	if parent.LastChild != nil {
		parent.LastChild.NextSibling = child
	} else {
		parent.FirstChild = child
	}
	parent.LastChild = child
}

func cloneHTMLNode(n *html.Node) *html.Node {
	clone := &html.Node{Type: n.Type, Data: n.Data, DataAtom: n.DataAtom, Attr: append([]html.Attribute(nil), n.Attr...)}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		appendParsedNode(clone, cloneHTMLNode(child))
	}
	return clone
}

func buildSection(root *html.Node, ctx *pageContext) Section {
	group := findBestCardGroup(root, ctx, false)
	excluded := make(map[*html.Node]bool)
	var cards []Card
	if group != nil {
		cards = group.cards
		for _, node := range group.nodes {
			excluded[node] = true
		}
	}
	headings := extractHeadingsExcept(root, excluded)
	section := Section{
		Key:        attrValue(root, "id"),
		Label:      attrValue(root, "aria-label"),
		Text:       collectSectionTexts(root, excluded, 12),
		CTAs:       extractCTAs(root, ctx, false),
		Images:     extractImages(root, ctx),
		Cards:      cards,
		Tables:     extractTables(root),
		FAQs:       extractFAQs(root),
		SourceHint: sectionHint(root),
	}
	if len(section.Images) > 12 {
		section.Images = section.Images[:12]
	}
	forms := extractForms(root, ctx)
	if len(forms) > 0 {
		form := forms[0]
		section.Form = &form
	}
	for _, heading := range headings {
		if heading.Level <= 2 && section.Heading == "" {
			section.Heading = heading.Text
			break
		}
	}
	if section.Heading == "" && len(headings) > 0 {
		section.Heading = headings[0].Text
	}
	for _, heading := range headings {
		if heading.Text == section.Heading || heading.Level > 3 {
			continue
		}
		section.Subheadings = append(section.Subheadings, heading.Text)
		if len(section.Subheadings) >= 8 {
			break
		}
	}
	hasH1 := false
	for _, heading := range headings {
		if heading.Level == 1 {
			hasH1 = true
			break
		}
	}
	section.Kind = classifySectionKind(root, section.Heading, hasH1, section)
	if section.Key == "" && section.Heading != "" {
		section.Key = slugify(section.Heading)
	}
	return section
}

func extractHeadingsExcept(root *html.Node, excluded map[*html.Node]bool) []Heading {
	var headings []Heading
	walk(root, func(n *html.Node) {
		if n.Type != html.ElementNode || len(n.Data) != 2 || n.Data[0] != 'h' || n.Data[1] < '1' || n.Data[1] > '4' {
			return
		}
		if nodeInSetOrDescendant(n, excluded) {
			return
		}
		text := truncate(nodeText(n), 180)
		if text == "" {
			return
		}
		headings = append(headings, Heading{Level: int(n.Data[1] - '0'), Text: text, ID: attrValue(n, "id")})
	})
	return headings
}

func nodeInSetOrDescendant(n *html.Node, set map[*html.Node]bool) bool {
	for current := n; current != nil; current = current.Parent {
		if set[current] {
			return true
		}
	}
	return false
}

func collectSectionTexts(root *html.Node, excluded map[*html.Node]bool, limit int) []string {
	seen := make(map[string]bool)
	var texts []string
	walk(root, func(n *html.Node) {
		if len(texts) >= limit || n.Type != html.ElementNode {
			return
		}
		if n.Data != "p" && n.Data != "blockquote" {
			return
		}
		if nodeInSetOrDescendant(n, excluded) {
			return
		}
		text := truncate(nodeText(n), 280)
		if text == "" || seen[text] {
			return
		}
		seen[text] = true
		texts = append(texts, text)
	})
	return texts
}

func classifySectionKind(root *html.Node, heading string, hasH1 bool, section Section) string {
	hint := strings.ToLower(strings.Join([]string{
		attrValue(root, "id"), attrValue(root, "class"), section.Label, heading, section.SourceHint,
	}, " "))
	switch {
	case len(section.FAQs) > 0 || containsAny(hint, "faq", "frequently asked", "question"):
		return "faq"
	case section.Form != nil:
		if isCommentForm(*section.Form) {
			return "comment_form"
		}
		return "contact_form"
	case len(section.Tables) > 0 || containsAny(hint, "specification", "specifications", "specs", "technical details"):
		return "spec_table"
	case hasH1 || containsAny(hint, "hero", "banner", "masthead"):
		return "hero"
	case len(section.Cards) >= 2 || containsAny(hint, "card", "grid", "collection", "application", "related", "recommend", "resource"):
		return "card_grid"
	case containsAny(hint, "ready to", "request ", "get started", "contact us", "book ", "cta"):
		return "cta"
	default:
		return "rich_text"
	}
}

func isNoiseForm(form Form) bool {
	action := strings.ToLower(form.Action)
	if action != "" && len(form.Fields) <= 3 {
		for _, host := range []string{"web.whatsapp.com", "api.whatsapp.com", "wa.me", "facebook.com", "twitter.com", "x.com", "linkedin.com", "pinterest.com", "telegram.me", "t.me"} {
			if strings.Contains(action, "://"+host+"/") || strings.HasSuffix(action, "://"+host) {
				return true
			}
		}
		if strings.Contains(action, "/sharer") || strings.Contains(action, "/share?") {
			return true
		}
	}
	if form.Method == "GET" && len(form.Fields) == 1 {
		switch strings.ToLower(form.Fields[0].Name) {
		case "s", "search", "query", "q":
			return true
		}
	}
	return false
}

func isCommentForm(form Form) bool {
	if strings.Contains(strings.ToLower(form.Action), "comment") {
		return true
	}
	hasComment := false
	hasIdentity := false
	for _, field := range form.Fields {
		switch strings.ToLower(field.Name) {
		case "comment":
			hasComment = true
		case "author", "email", "name":
			hasIdentity = true
		}
	}
	return hasComment && hasIdentity
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}

func extractCTAs(root *html.Node, ctx *pageContext, excludeChrome bool) []CTA {
	seen := make(map[string]bool)
	var ctas []CTA
	walk(root, func(n *html.Node) {
		if len(ctas) >= 40 || n.Type != html.ElementNode || !isCTAElement(n) {
			return
		}
		if excludeChrome && hasChromeAncestor(n) {
			return
		}
		text := truncate(nodeText(n), 90)
		if text == "" {
			return
		}
		target := ""
		if n.Data == "a" {
			if abs, ok := resolveURL(ctx.base, attrValue(n, "href")); ok {
				target = abs
			}
		}
		key := text + "\x00" + target
		if seen[key] {
			return
		}
		seen[key] = true
		ctas = append(ctas, CTA{Text: text, URL: target})
	})
	return ctas
}

func extractInlineStyles(doc *html.Node) []string {
	var styles []string
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "style" && len(styles) < 40 {
			if text := strings.TrimSpace(rawText(n)); text != "" {
				styles = append(styles, text)
			}
		}
	})
	return styles
}

func hasChromeAncestor(n *html.Node) bool {
	for parent := n.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == html.ElementNode {
			switch parent.Data {
			case "header", "footer", "nav", "aside":
				return true
			}
		}
	}
	return false
}

func hasAncestorTag(n *html.Node, tag string) bool {
	for parent := n.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == html.ElementNode && parent.Data == tag {
			return true
		}
	}
	return false
}

func sectionHint(root *html.Node) string {
	parts := []string{root.Data}
	if id := attrValue(root, "id"); id != "" {
		parts[0] += "#" + id
	}
	for _, class := range classList(root) {
		parts = append(parts, "."+class)
	}
	return truncate(strings.Join(parts, ""), 160)
}

func slugify(value string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if b.Len() > 0 && !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func aggregateComponents(pages []Page) []Component {
	type accumulator struct {
		component   Component
		templates   map[string]bool
		fieldCounts map[string]int
		fieldTypes  map[string]string
	}
	byKind := make(map[string]*accumulator)
	for _, page := range pages {
		for _, section := range page.Sections {
			acc := byKind[section.Kind]
			if acc == nil {
				acc = &accumulator{
					component: Component{Key: section.Kind, Label: humanizeKind(section.Kind), Kind: section.Kind},
					templates: make(map[string]bool), fieldCounts: make(map[string]int), fieldTypes: make(map[string]string),
				}
				byKind[section.Kind] = acc
			}
			acc.component.Instances++
			acc.templates[page.Template] = true
			if acc.component.SampleHeading == "" && section.Heading != "" {
				acc.component.SampleHeading = section.Heading
			}
			fields := sectionFields(section)
			for name, fieldType := range fields {
				acc.fieldCounts[name]++
				acc.fieldTypes[name] = fieldType
			}
		}
	}
	keys := make([]string, 0, len(byKind))
	for key := range byKind {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	components := make([]Component, 0, len(keys))
	for _, key := range keys {
		acc := byKind[key]
		for template := range acc.templates {
			acc.component.TemplateKinds = append(acc.component.TemplateKinds, template)
		}
		sort.Strings(acc.component.TemplateKinds)
		fieldNames := make([]string, 0, len(acc.fieldCounts))
		for name := range acc.fieldCounts {
			fieldNames = append(fieldNames, name)
		}
		sort.Strings(fieldNames)
		for _, name := range fieldNames {
			acc.component.Fields = append(acc.component.Fields, ComponentField{
				Name: name, Type: acc.fieldTypes[name], Required: acc.fieldCounts[name] == acc.component.Instances,
			})
		}
		components = append(components, acc.component)
	}
	return components
}

func sectionFields(section Section) map[string]string {
	fields := make(map[string]string)
	if section.Heading != "" {
		fields["heading"] = "string"
	}
	if len(section.Subheadings) > 0 {
		fields["subheadings"] = "string[]"
	}
	if len(section.Text) > 0 {
		fields["text"] = "string[]"
	}
	if len(section.CTAs) > 0 {
		fields["ctas"] = "cta[]"
	}
	if len(section.Images) > 0 {
		fields["images"] = "image[]"
	}
	if len(section.Cards) > 0 {
		fields["cards"] = "card[]"
	}
	if len(section.Tables) > 0 {
		fields["tables"] = "table[]"
	}
	if len(section.FAQs) > 0 {
		fields["faqs"] = "faq[]"
	}
	if section.Form != nil {
		fields["form"] = "form"
	}
	return fields
}

func humanizeKind(kind string) string {
	words := strings.Split(strings.ReplaceAll(kind, "_", " "), " ")
	for i, word := range words {
		if word != "" {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(words, " ")
}

func collectGaps(manifest capture.Manifest, pages []Page) []string {
	var gaps []string
	if manifest.Stats.AssetErrorCount > 0 {
		gaps = append(gaps, fmt.Sprintf("采集资源中有 %d 项失败，需确认是否影响主视觉与字体呈现", manifest.Stats.AssetErrorCount))
	}
	if len(manifest.Skipped) > 0 {
		gaps = append(gaps, fmt.Sprintf("采集队列中有 %d 个链接未采集，重建页面范围需人工确认", len(manifest.Skipped)))
	}
	hasForms := false
	for _, page := range pages {
		if len(page.Forms) > 0 {
			hasForms = true
			break
		}
	}
	if hasForms {
		gaps = append(gaps, "参考表单提交动作仅作为结构证据记录，重建站点不得直接复用或自动提交")
	}
	gaps = append(gaps,
		"参考站点的图片、字体、商标与文案权利未确认，重建时必须替换或取得授权",
		"页面中的规格参数、交期、承诺与联系方式等事实性内容需由业务方确认",
		"当前结果为结构化推断，Blueprint 需经人工评审后才能进入发布流程",
	)
	return gaps
}
