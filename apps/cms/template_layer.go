package cms

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/iotames/easyadmin/infra/apperror"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/lib/rendering"
	xhtml "golang.org/x/net/html"
)

var (
	templateGroupCollections = []string{"products", "product-categories", "articles"}
	templateAnchorExpr       = regexp.MustCompile(`^[0-9a-f]{6,16}$`)
	templateDigestExpr       = regexp.MustCompile(`^[0-9a-f]{10}$`)
	templateMarkerExpr       = regexp.MustCompile(`@@CMS:([^@]+)@@`)
)

type templateBlockView struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Kind        string   `json:"kind"`
	Depth       int      `json:"depth"`
	ParentKey   string   `json:"parent_key,omitempty"`
	Anchors     []string `json:"anchors"`
	PageCount   int      `json:"page_count"`
	MemberCount int      `json:"member_count"`
	Disabled    bool     `json:"disabled"`
	Order       int      `json:"order"`
}

type templateTextView struct {
	Key           string            `json:"key"`
	Label         string            `json:"label"`
	Original      string            `json:"original"`
	Value         string            `json:"value"`
	Translations  map[string]string `json:"translations,omitempty"`
	PageCount     int               `json:"page_count"`
	OverrideCount int               `json:"override_count"`
	Customized    bool              `json:"customized"`
}

type templateGroupView struct {
	Collection      string              `json:"collection"`
	Name            string              `json:"name"`
	CollectionLabel string              `json:"collection_label"`
	MemberCount     int                 `json:"member_count"`
	Blocks          []templateBlockView `json:"blocks"`
	TextBlocks      []templateTextView  `json:"text_blocks"`
}

type templateMember struct {
	route     string
	page      rendering.PageContent
	body      string
	textByKey map[string]rendering.TextBlock
}

type scannedTemplateBlock struct {
	Key          string
	Label        string
	Kind         string
	ParentKey    string
	Depth        int
	Order        int
	Anchors      []string
	AncestorKeys []string
	Widgets      map[string]bool
	Node         *xhtml.Node
	Heading      string
	ButtonText   string
}

func templateCollectionName(collection string) string {
	switch collection {
	case "products":
		return "商品详情模板"
	case "product-categories":
		return "产品分类模板"
	case "articles":
		return "文章详情模板"
	default:
		return collectionLabel(collection) + "模板"
	}
}

func (m *Module) templateGroupViews(ctx context.Context, projectKey string) ([]templateGroupView, error) {
	site, err := m.store.GetSite(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	manifest, err := rendering.LoadManifest(m.siteDirValue())
	if err != nil {
		return nil, err
	}
	configured := make(map[string]rendering.TemplateGroup, len(site.Document.TemplateGroups))
	for _, group := range site.Document.TemplateGroups {
		configured[group.Collection] = group
	}
	groups := make([]templateGroupView, 0, len(templateGroupCollections))
	for _, collection := range templateGroupCollections {
		members, err := m.loadTemplateMembers(ctx, projectKey, collection, manifest)
		if err != nil {
			return nil, err
		}
		if len(members) < 2 {
			continue
		}
		config := configured[collection]
		disabled := make(map[string]bool, len(config.Blocks))
		for _, block := range config.Blocks {
			if block.Disabled {
				disabled[block.Key] = true
			}
		}
		blocks := aggregateTemplateBlocks(members)
		for index := range blocks {
			blocks[index].Disabled = disabled[blocks[index].Key]
		}
		groups = append(groups, templateGroupView{
			Collection:      collection,
			Name:            templateCollectionName(collection),
			CollectionLabel: collectionLabel(collection),
			MemberCount:     len(members),
			Blocks:          blocks,
			TextBlocks:      aggregateTemplateTexts(members, collection, config.TextBlocks),
		})
	}
	return groups, nil
}

func (m *Module) loadTemplateMembers(ctx context.Context, projectKey, collection string, manifest rendering.Manifest) ([]templateMember, error) {
	pages, err := m.store.AllPages(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	articles := m.articleRoutes(ctx, projectKey)
	members := make([]templateMember, 0)
	for _, page := range pages {
		if collectionKeyForRoute(page.Route, articles) != collection || page.Mirror == nil {
			continue
		}
		relative := manifest.MirrorTemplates[page.Mirror.Template]
		if strings.TrimSpace(relative) == "" {
			continue
		}
		body, err := os.ReadFile(filepath.Join(m.siteDirValue(), filepath.FromSlash(relative)))
		if err != nil {
			return nil, fmt.Errorf("cms: 读取模板 %s: %w", relative, err)
		}
		textByKey := make(map[string]rendering.TextBlock, len(page.Mirror.TextBlocks))
		for _, block := range page.Mirror.TextBlocks {
			textByKey[block.Key] = block
		}
		members = append(members, templateMember{route: page.Route, page: page, body: string(body), textByKey: textByKey})
	}
	return members, nil
}

func aggregateTemplateBlocks(members []templateMember) []templateBlockView {
	type aggregate struct {
		view  templateBlockView
		score int
	}
	byKey := make(map[string]*aggregate)
	for _, member := range members {
		for _, block := range scanTemplateMemberBlocks(member) {
			score := templateLabelScore(block.Label, block.Key)
			item, ok := byKey[block.Key]
			if !ok {
				byKey[block.Key] = &aggregate{
					view: templateBlockView{
						Key: block.Key, Label: block.Label, Kind: block.Kind, Depth: block.Depth,
						ParentKey: block.ParentKey, Anchors: append([]string(nil), block.Anchors...),
						PageCount: 1, Order: block.Order,
					},
					score: score,
				}
				continue
			}
			item.view.PageCount++
			if block.Order < item.view.Order || item.view.Order == 0 {
				item.view.Order = block.Order
			}
			if score > item.score {
				item.view.Label = block.Label
				item.view.Kind = block.Kind
				item.view.Depth = block.Depth
				item.view.ParentKey = block.ParentKey
				item.view.Anchors = append([]string(nil), block.Anchors...)
				item.score = score
			}
		}
	}
	blocks := make([]templateBlockView, 0, len(byKey))
	for _, item := range byKey {
		if item.view.PageCount < 2 {
			continue
		}
		item.view.MemberCount = len(members)
		blocks = append(blocks, item.view)
	}
	sort.SliceStable(blocks, func(left, right int) bool {
		if blocks[left].Order != blocks[right].Order {
			return blocks[left].Order < blocks[right].Order
		}
		if blocks[left].PageCount != blocks[right].PageCount {
			return blocks[left].PageCount > blocks[right].PageCount
		}
		return blocks[left].Key < blocks[right].Key
	})
	return blocks
}

func templateLabelScore(label, key string) int {
	label = strings.TrimSpace(label)
	if label == "" || strings.Contains(label, key) {
		return 1
	}
	if strings.HasPrefix(label, "区块 ") || strings.HasPrefix(label, "顶层区块 ") {
		return 2
	}
	return 3
}

func scanTemplateMemberBlocks(member templateMember) []scannedTemplateBlock {
	doc, err := xhtml.Parse(strings.NewReader(member.body))
	if err != nil {
		return nil
	}
	keyByNode := make(map[*xhtml.Node]string)
	keyCounts := make(map[string]int)
	var nodes []*xhtml.Node
	var visit func(*xhtml.Node)
	visit = func(node *xhtml.Node) {
		if node.Type == xhtml.ElementNode {
			if key := elementorNodeKey(node); key != "" {
				keyCounts[key]++
				if keyCounts[key] == 1 {
					keyByNode[node] = key
					nodes = append(nodes, node)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)

	blocks := make([]scannedTemplateBlock, 0, len(nodes))
	blockByKey := make(map[string]*scannedTemplateBlock, len(nodes))
	for order, node := range nodes {
		key := keyByNode[node]
		if key == "" || keyCounts[key] != 1 {
			continue
		}
		kind := elementorNodeKind(node)
		widgets := collectElementorWidgets(node)
		heading := firstHeadingText(node, member.textByKey)
		buttonText := firstButtonText(node, member.textByKey)
		ancestors := elementorAncestorKeys(node, keyByNode)
		parentKey := ""
		if len(ancestors) > 0 {
			parentKey = ancestors[0]
		}
		label := templateBlockLabel(key, kind, heading, buttonText, widgets, len(ancestors))
		block := scannedTemplateBlock{
			Key: key, Label: label, Kind: kind, ParentKey: parentKey, Depth: len(ancestors),
			Order: order, Anchors: []string{key}, AncestorKeys: ancestors, Widgets: widgets,
			Node: node, Heading: heading, ButtonText: buttonText,
		}
		blocks = append(blocks, block)
	}
	for index := range blocks {
		blockByKey[blocks[index].Key] = &blocks[index]
	}
	return mergeTemplateBlockGroups(blocks, blockByKey, keyByNode)
}

func elementorNodeKey(node *xhtml.Node) string {
	if node == nil || node.Type != xhtml.ElementNode {
		return ""
	}
	for _, token := range strings.Fields(htmlNodeAttr(node, "class")) {
		if !strings.HasPrefix(token, "elementor-element-") {
			continue
		}
		key := strings.TrimPrefix(token, "elementor-element-")
		if templateAnchorExpr.MatchString(key) {
			return key
		}
	}
	return ""
}

func htmlNodeAttr(node *xhtml.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func elementorNodeKind(node *xhtml.Node) string {
	raw := strings.TrimSpace(htmlNodeAttr(node, "data-widget_type"))
	if raw != "" {
		if index := strings.Index(raw, "."); index > 0 {
			raw = raw[:index]
		}
		return strings.ToLower(strings.TrimSpace(raw))
	}
	if strings.EqualFold(strings.TrimSpace(htmlNodeAttr(node, "data-element_type")), "widget") {
		return "widget"
	}
	return "container"
}

func collectElementorWidgets(node *xhtml.Node) map[string]bool {
	out := make(map[string]bool)
	var walk func(*xhtml.Node)
	walk = func(current *xhtml.Node) {
		if current.Type == xhtml.ElementNode {
			if raw := strings.TrimSpace(htmlNodeAttr(current, "data-widget_type")); raw != "" {
				if index := strings.Index(raw, "."); index > 0 {
					raw = raw[:index]
				}
				out[strings.ToLower(strings.TrimSpace(raw))] = true
			}
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return out
}

func elementorAncestorKeys(node *xhtml.Node, keyByNode map[*xhtml.Node]string) []string {
	var out []string
	for current := node.Parent; current != nil; current = current.Parent {
		if key := keyByNode[current]; key != "" {
			out = append(out, key)
		}
	}
	return out
}

func textForTemplateNode(node *xhtml.Node, textByKey map[string]rendering.TextBlock) string {
	var markers []string
	var plain []string
	var walk func(*xhtml.Node)
	walk = func(current *xhtml.Node) {
		if current.Type == xhtml.ElementNode && (current.Data == "script" || current.Data == "style") {
			return
		}
		if current.Type == xhtml.TextNode {
			matches := templateMarkerExpr.FindAllStringSubmatch(current.Data, -1)
			if len(matches) > 0 {
				for _, match := range matches {
					markers = append(markers, match[1])
				}
			} else if plainText := strings.TrimSpace(current.Data); plainText != "" {
				plain = append(plain, plainText)
			}
			return
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	for _, key := range markers {
		if block, ok := textByKey[key]; ok {
			value := strings.TrimSpace(block.Original)
			if value == "" {
				value = strings.TrimSpace(block.Value)
			}
			if value != "" {
				return value
			}
		}
	}
	return strings.Join(strings.Fields(strings.Join(plain, " ")), " ")
}

func firstHeadingText(node *xhtml.Node, textByKey map[string]rendering.TextBlock) string {
	var found string
	var walk func(*xhtml.Node)
	walk = func(current *xhtml.Node) {
		if found != "" {
			return
		}
		if current.Type == xhtml.ElementNode {
			widget := elementorNodeKind(current)
			if widget == "wd_products" || widget == "wd_accordion" {
				return
			}
		}
		if current.Type == xhtml.ElementNode && (current.Data == "h1" || current.Data == "h2" || current.Data == "h3" || current.Data == "h4") {
			if text := textForTemplateNode(current, textByKey); text != "" {
				found = text
				return
			}
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return found
}

func firstButtonText(node *xhtml.Node, textByKey map[string]rendering.TextBlock) string {
	var found string
	var walk func(*xhtml.Node)
	walk = func(current *xhtml.Node) {
		if found != "" {
			return
		}
		if current.Type == xhtml.ElementNode && elementorNodeKind(current) == "button" {
			if text := textForTemplateNode(current, textByKey); text != "" {
				found = text
				return
			}
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return found
}

func templateBlockLabel(key, kind, heading, buttonText string, widgets map[string]bool, depth int) string {
	var label string
	switch kind {
	case "wd_element_breadcrumbs":
		label = "面包屑导航"
	case "woocommerce-product-images":
		label = "商品图集"
	case "woocommerce-product-title":
		label = "商品标题"
	case "woocommerce-product-short-description":
		label = "规格与简介"
	case "woocommerce-product-meta":
		label = "商品分类信息"
	case "button":
		label = buttonText
		if label == "" {
			label = "按钮"
		}
	case "wd_products":
		label = "推荐/动态产品列表"
	case "wd_accordion":
		label = "常见问题（FAQ）"
	case "heading":
		label = heading
		if label == "" {
			label = "标题"
		}
	case "html":
		switch {
		case widgets["wd_products"] && widgets["wd_accordion"]:
			label = "详情扩展区"
		case heading != "":
			label = heading
		default:
			label = "自定义内容"
		}
	case "wd_extra_menu_list":
		label = "页脚菜单"
	case "social-icons":
		label = "社交图标"
	case "wd_image_or_svg":
		label = "图标或图片"
	case "wd_text_block":
		label = "文本内容"
	case "container", "widget", "":
		switch {
		case widgets["wd_element_breadcrumbs"] && widgets["woocommerce-product-images"] && widgets["woocommerce-product-title"]:
			label = "商品主区"
		case widgets["wd_products"] && widgets["wd_accordion"]:
			label = "详情扩展区"
		case widgets["woocommerce-product-title"]:
			label = "商品信息列"
		case widgets["woocommerce-product-images"]:
			label = "商品图集列"
		case heading != "":
			label = heading
		case widgets["wd_products"]:
			label = "产品卡片列表"
		case widgets["wd_accordion"]:
			label = "常见问题（FAQ）"
		case widgets["button"] && widgets["wd_text_block"]:
			label = "联系区"
		case widgets["wd_extra_menu_list"]:
			label = "页尾信息区"
		case depth == 0:
			label = "顶层区块 " + key
		default:
			label = "区块 " + key
		}
	default:
		label = kind
	}
	return truncateTemplateLabel(label, 56)
}

func truncateTemplateLabel(value string, limit int) string {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return strings.TrimSpace(string(runes[:limit])) + "…"
}

func mergeTemplateBlockGroups(blocks []scannedTemplateBlock, blockByKey map[string]*scannedTemplateBlock, keyByNode map[*xhtml.Node]string) []scannedTemplateBlock {
	excluded := make(map[string]bool)
	merged := make([]scannedTemplateBlock, 0)
	for index := range blocks {
		block := blocks[index]
		if block.Kind != "container" || excluded[block.Key] {
			continue
		}
		var descendants []scannedTemplateBlock
		for _, other := range blocks {
			if containsString(other.AncestorKeys, block.Key) {
				descendants = append(descendants, other)
			}
		}
		if len(descendants) != 1 || descendants[0].Kind != "heading" {
			continue
		}
		nextKey := nextElementorSiblingKey(block.Node, keyByNode)
		next := blockByKey[nextKey]
		if next == nil || next.Kind != "container" || !next.Widgets["wd_accordion"] || len(next.Anchors) != 1 {
			continue
		}
		item := block
		item.Key = block.Key + "+" + next.Key
		item.Anchors = []string{block.Key, next.Key}
		item.Kind = "section"
		item.Label = truncateTemplateLabel(block.Heading, 56)
		if item.Label == "" {
			item.Label = "常见问题（FAQ）"
		}
		item.Widgets = make(map[string]bool, len(block.Widgets)+len(next.Widgets))
		for key := range block.Widgets {
			item.Widgets[key] = true
		}
		for key := range next.Widgets {
			item.Widgets[key] = true
		}
		merged = append(merged, item)
		excluded[block.Key] = true
		excluded[next.Key] = true
		for _, other := range blocks {
			if containsString(other.AncestorKeys, block.Key) || containsString(other.AncestorKeys, next.Key) {
				excluded[other.Key] = true
			}
		}
	}
	out := merged
	for _, block := range blocks {
		if !excluded[block.Key] {
			out = append(out, block)
		}
	}
	sort.SliceStable(out, func(left, right int) bool { return out[left].Order < out[right].Order })
	return out
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func nextElementorSiblingKey(node *xhtml.Node, keyByNode map[*xhtml.Node]string) string {
	for sibling := node.NextSibling; sibling != nil; sibling = sibling.NextSibling {
		if sibling.Type != xhtml.ElementNode {
			continue
		}
		if key := keyByNode[sibling]; key != "" {
			return key
		}
		var found string
		var walk func(*xhtml.Node)
		walk = func(current *xhtml.Node) {
			if found != "" {
				return
			}
			if key := keyByNode[current]; key != "" {
				found = key
				return
			}
			for child := current.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
		walk(sibling)
		if found != "" {
			return found
		}
	}
	return ""
}

func aggregateTemplateTexts(members []templateMember, collection string, configured []rendering.TextBlock) []templateTextView {
	type aggregate struct {
		view      templateTextView
		pages     map[string]bool
		overrides map[string]bool
	}
	// 数据字段（商品名称、规格参数等）属于条目数据层，不进入模板共享文案，避免一次修改误伤多条数据。
	dataDigests := map[string]bool{}
	for _, member := range members {
		for _, field := range entryFieldsFor(collection, member.page) {
			if digest := templateTextDigest(field.Key); digest != "" {
				dataDigests[digest] = true
			}
		}
	}
	byDigest := make(map[string]*aggregate)
	for _, member := range members {
		if member.page.Mirror == nil {
			continue
		}
		seen := make(map[string]bool)
		for _, block := range member.page.Mirror.TextBlocks {
			digest := templateTextDigest(block.Key)
			if digest == "" || dataDigests[digest] || strings.TrimSpace(block.Original) == "" || seen[digest] {
				continue
			}
			seen[digest] = true
			item, ok := byDigest[digest]
			if !ok {
				item = &aggregate{
					view: templateTextView{
						Key: digest, Label: block.Label, Original: block.Original, Value: block.Original,
						Translations: cloneStringMap(block.Translations),
					},
					pages:     make(map[string]bool),
					overrides: make(map[string]bool),
				}
				byDigest[digest] = item
			}
			item.pages[member.route] = true
			if pageTextBlockOverridden(block) {
				item.overrides[member.route] = true
			}
		}
	}
	for _, block := range configured {
		item := byDigest[block.Key]
		if item == nil {
			continue
		}
		item.view.Value = block.Value
		if block.Translations != nil {
			item.view.Translations = cloneStringMap(block.Translations)
		}
		if strings.TrimSpace(block.Label) != "" {
			item.view.Label = block.Label
		}
		if strings.TrimSpace(block.Original) != "" {
			item.view.Original = block.Original
		}
		item.view.Customized = true
	}
	items := make([]templateTextView, 0, len(byDigest))
	for _, item := range byDigest {
		if len(item.pages) < 2 {
			continue
		}
		item.view.PageCount = len(item.pages)
		item.view.OverrideCount = len(item.overrides)
		items = append(items, item.view)
	}
	sort.SliceStable(items, func(left, right int) bool {
		if items[left].PageCount != items[right].PageCount {
			return items[left].PageCount > items[right].PageCount
		}
		return items[left].Key < items[right].Key
	})
	return items
}

func cloneStringMap(source map[string]string) map[string]string {
	if len(source) == 0 {
		return nil
	}
	out := make(map[string]string, len(source))
	for key, value := range source {
		out[key] = value
	}
	return out
}

func templateTextDigest(key string) string {
	index := strings.LastIndex(key, ":")
	if index < 0 {
		return ""
	}
	digest := key[index+1:]
	if !templateDigestExpr.MatchString(digest) {
		return ""
	}
	return digest
}

func pageTextBlockOverridden(block rendering.TextBlock) bool {
	if block.Value != block.Original {
		return true
	}
	for _, translated := range block.Translations {
		if strings.TrimSpace(translated) != "" && translated != block.Original {
			return true
		}
	}
	return false
}

func (m *Module) handleListTemplateGroups(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	groups, err := m.templateGroupViews(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": groups})
}

type updateTemplateGroupRequest struct {
	BaseVersion    int64                 `json:"base_version"`
	Collection     string                `json:"collection"`
	DisabledBlocks []string              `json:"disabled_blocks"`
	TextBlocks     []rendering.TextBlock `json:"text_blocks"`
}

func (m *Module) handleUpdateTemplateGroup(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	var request updateTemplateGroupRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	collection := strings.TrimSpace(request.Collection)
	fields := map[string][]string{}
	if collection == "" {
		fields["collection"] = []string{"collection 参数不能为空"}
	}
	if request.BaseVersion <= 0 {
		fields["base_version"] = []string{"缺少有效的版本号"}
	}
	if len(fields) > 0 {
		httpapi.WriteAppError(w, r, apperror.Validation(fields))
		return
	}
	views, err := m.templateGroupViews(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	var live *templateGroupView
	for index := range views {
		if views[index].Collection == collection {
			live = &views[index]
			break
		}
	}
	if live == nil {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"collection": {"该集合没有可管理的共享模板（至少需要 2 个成员页）"}}))
		return
	}
	liveBlocks := make(map[string]templateBlockView, len(live.Blocks))
	for _, block := range live.Blocks {
		liveBlocks[block.Key] = block
	}
	liveTexts := make(map[string]templateTextView, len(live.TextBlocks))
	for _, block := range live.TextBlocks {
		liveTexts[block.Key] = block
	}
	group := rendering.TemplateGroup{Collection: collection}
	seenBlocks := make(map[string]bool)
	for _, rawKey := range request.DisabledBlocks {
		key := strings.TrimSpace(rawKey)
		if key == "" || seenBlocks[key] {
			continue
		}
		seenBlocks[key] = true
		block, ok := liveBlocks[key]
		if !ok {
			fields["disabled_blocks"] = []string{"包含不存在的模板区块：" + key}
			continue
		}
		group.Blocks = append(group.Blocks, rendering.TemplateBlock{
			Key: key, Anchors: append([]string(nil), block.Anchors...), Disabled: true,
		})
	}
	seenTexts := make(map[string]bool)
	for _, raw := range request.TextBlocks {
		key := strings.TrimSpace(raw.Key)
		if key == "" || seenTexts[key] {
			continue
		}
		seenTexts[key] = true
		liveText, ok := liveTexts[key]
		if !ok {
			fields["text_blocks"] = []string{"包含不存在的模板共享文案：" + key}
			continue
		}
		translations := make(map[string]string, len(raw.Translations))
		for code, value := range raw.Translations {
			normalized := rendering.NormalizeLocaleCode(code)
			if !rendering.SupportedLocale(normalized) {
				fields["text_blocks"] = []string{"翻译内容仅支持 en-US 与 zh-CN"}
				continue
			}
			translations[normalized] = value
		}
		label := liveText.Label
		if strings.TrimSpace(raw.Label) != "" {
			label = raw.Label
		}
		original := liveText.Original
		if strings.TrimSpace(raw.Original) != "" {
			original = raw.Original
		}
		group.TextBlocks = append(group.TextBlocks, rendering.TextBlock{
			Key: key, Label: label, Original: original, Value: raw.Value, Translations: translations,
		})
	}
	if len(fields) > 0 {
		httpapi.WriteAppError(w, r, apperror.Validation(fields))
		return
	}
	sort.SliceStable(group.Blocks, func(left, right int) bool { return group.Blocks[left].Key < group.Blocks[right].Key })
	sort.SliceStable(group.TextBlocks, func(left, right int) bool { return group.TextBlocks[left].Key < group.TextBlocks[right].Key })

	principal := principalFromContext(r.Context())
	record, err := m.store.GetSite(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	document := m.applyLocalePolicy(record.Document)
	nextGroups := make([]rendering.TemplateGroup, 0, len(document.TemplateGroups)+1)
	replaced := false
	for _, existing := range document.TemplateGroups {
		if existing.Collection != collection {
			nextGroups = append(nextGroups, existing)
			continue
		}
		replaced = true
		if len(group.Blocks) > 0 || len(group.TextBlocks) > 0 {
			nextGroups = append(nextGroups, group)
		}
	}
	if !replaced && (len(group.Blocks) > 0 || len(group.TextBlocks) > 0) {
		nextGroups = append(nextGroups, group)
	}
	sort.SliceStable(nextGroups, func(left, right int) bool { return nextGroups[left].Collection < nextGroups[right].Collection })
	document.TemplateGroups = nextGroups
	updated, err := m.store.UpdateSite(r.Context(), projectKey, request.BaseVersion, document, principal.User.Username)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.template.update", "site", projectKey+":"+collection,
		"更新模板层配置", map[string]any{
			"collection": collection, "disabled_blocks": len(group.Blocks), "text_blocks": len(group.TextBlocks), "version": updated.Version,
		})
	groups, groupsErr := m.templateGroupViews(r.Context(), projectKey)
	if groupsErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("重新扫描模板组失败", "error", groupsErr)
	}
	httpapi.WriteOK(w, r, map[string]any{
		"item": m.sitePayload(updated), "groups": groups, "preview_updated": previewUpdated,
	})
}
