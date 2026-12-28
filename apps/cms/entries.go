package cms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/iotames/easyadmin/infra/apperror"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

// contentCollection 描述工作台“内容管理”中的一类结构化内容；条目本身仍是页面，避免出现第二份事实源。
type contentCollection struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Prefix      string `json:"-"`
}

var contentCollections = []contentCollection{
	{Key: "products", Label: "产品", Description: "产品详情：名称、成分、克重、门幅与详情文案", Prefix: "/product/"},
	{Key: "product-categories", Label: "产品分类", Description: "产品分类聚合页：分类名称与介绍", Prefix: "/product-category/"},
	{Key: "articles", Label: "文章", Description: "新闻与博客文章：标题、摘要与正文"},
	{Key: "pages", Label: "单页", Description: "首页、关于我们、联系页等独立页面"},
}

var entrySlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var hrefPattern = regexp.MustCompile(`href="(/[^"#?]+)"`)
var entryThumbImgTagExpr = regexp.MustCompile(`(?is)<img\b[^>]*>`)
var entryThumbImgSrcExpr = regexp.MustCompile(`(?i)\ssrc\s*=\s*"([^"]*)"`)

func collectionByKey(key string) (contentCollection, bool) {
	for _, item := range contentCollections {
		if item.Key == key {
			return item, true
		}
	}
	return contentCollection{}, false
}

func collectionLabel(key string) string {
	if item, ok := collectionByKey(key); ok {
		return item.Label
	}
	return key
}

// articleRoutes 从站点博客索引模板中解析文章路由，并接纳新建在 /blog/ 下的条目。
func (m *Module) articleRoutes(ctx context.Context, projectKey string) map[string]bool {
	out := map[string]bool{}
	pages, err := m.store.AllPages(ctx, projectKey)
	if err != nil {
		return out
	}
	allRoutes := make(map[string]bool, len(pages))
	for _, page := range pages {
		route := rendering.NormalizeRoute(page.Route)
		allRoutes[route] = true
		if strings.HasPrefix(route, "/blog/") {
			out[route] = true
		}
	}
	navRoutes := m.navRoutes(ctx, projectKey)
	manifest, err := rendering.LoadManifest(m.siteDirValue())
	if err != nil {
		return out
	}
	relative := manifest.MirrorTemplates["mirror-blog"]
	if relative == "" {
		return out
	}
	body, err := os.ReadFile(filepath.Join(m.siteDirValue(), filepath.FromSlash(relative)))
	if err != nil {
		return out
	}
	for _, match := range hrefPattern.FindAllStringSubmatch(string(body), -1) {
		route := rendering.NormalizeRoute(match[1])
		if !allRoutes[route] || navRoutes[route] || route == "/" || route == "/blog" {
			continue
		}
		if strings.HasPrefix(route, "/product/") || strings.HasPrefix(route, "/product-category/") || strings.HasPrefix(route, "/blog/") {
			continue
		}
		out[route] = true
	}
	return out
}

// navRoutes 返回站点导航直接引用的路由；被导航引用的条目不允许在内容管理里删除。
func (m *Module) navRoutes(ctx context.Context, projectKey string) map[string]bool {
	out := map[string]bool{}
	site, err := m.store.GetSite(ctx, projectKey)
	if err != nil {
		return out
	}
	for _, nav := range site.Document.Navigation {
		raw := strings.TrimSpace(nav.URL)
		if !strings.HasPrefix(raw, "/") {
			continue
		}
		if index := strings.IndexAny(raw, "#?"); index >= 0 {
			raw = raw[:index]
		}
		out[rendering.NormalizeRoute(raw)] = true
	}
	return out
}

// entryDeleteStatus 决定条目能否删除：单页承载站点固定结构，导航引用的条目需先调整导航。
func (m *Module) entryDeleteStatus(ctx context.Context, projectKey, route, collection string) (bool, string) {
	if collection == "pages" {
		return false, "首页、关于、联系等单页承载站点固定结构，请在页面装修中编辑"
	}
	if m.navRoutes(ctx, projectKey)[rendering.NormalizeRoute(route)] {
		return false, "该条目被站点导航引用，请先调整导航后再删除"
	}
	return true, ""
}

func collectionKeyForRoute(route string, articles map[string]bool) string {
	route = rendering.NormalizeRoute(route)
	switch {
	case strings.HasPrefix(route, "/product/"):
		return "products"
	case strings.HasPrefix(route, "/product-category/"):
		return "product-categories"
	case strings.HasPrefix(route, "/blog/") || articles[route]:
		return "articles"
	default:
		return "pages"
	}
}

type entryField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Value    string `json:"value"`
	Original string `json:"original,omitempty"`
}

func shortPageTitle(title string) string {
	title = strings.TrimSpace(title)
	for _, separator := range []string{" – ", " — ", " | "} {
		if index := strings.Index(title, separator); index > 0 {
			return strings.TrimSpace(title[:index])
		}
	}
	return title
}

func splitBlockLabel(label string) (string, string) {
	parts := strings.SplitN(strings.TrimSpace(label), " · ", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return strings.ToUpper(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1])
}

func findNameField(blocks []rendering.TextBlock, candidates []string) *entryField {
	for index := range blocks {
		block := &blocks[index]
		tag, _ := splitBlockLabel(block.Label)
		if tag != "SPAN" && tag != "H1" && tag != "H2" {
			continue
		}
		value := strings.TrimSpace(block.Value)
		for _, candidate := range candidates {
			if candidate != "" && value == candidate {
				return &entryField{Key: block.Key, Label: "名称", Type: "text", Value: block.Value, Original: block.Original}
			}
		}
	}
	return nil
}

// entryFieldsFor 从页面文本块中提取少量结构化字段；正文、排版与图片仍在页面装修中维护。
func entryFieldsFor(collection string, page rendering.PageContent) []entryField {
	if page.Mirror == nil || len(page.Mirror.TextBlocks) == 0 {
		return nil
	}
	blocks := page.Mirror.TextBlocks
	fields := make([]entryField, 0, 6)
	if collection == "products" || collection == "product-categories" {
		label := "分类名称"
		if collection == "products" {
			label = "产品名称"
		}
		if name := findNameField(blocks, []string{shortPageTitle(page.Title)}); name != nil {
			name.Label = label
			fields = append(fields, *name)
		}
	}
	if collection == "products" {
		heading := ""
		for index := range blocks {
			tag, text := splitBlockLabel(blocks[index].Label)
			switch tag {
			case "TH":
				heading = text
				if heading == "" {
					heading = strings.TrimSpace(blocks[index].Value)
				}
			case "TD":
				if heading == "" {
					continue
				}
				fields = append(fields, entryField{Key: blocks[index].Key, Label: heading, Type: "text", Value: blocks[index].Value, Original: blocks[index].Original})
				heading = ""
			default:
				if tag == "H2" || tag == "H3" || tag == "H4" {
					heading = ""
				}
			}
			if len(fields) >= 9 {
				break
			}
		}
	}
	return fields
}

func (m *Module) entryPayload(ctx context.Context, projectKey string, record cmsstore.PageRecord, created map[string]bool, articles map[string]bool) map[string]any {
	key := collectionKeyForRoute(record.Route, articles)
	payload := pagePayload(record)
	delete(payload, "document")
	payload["collection"] = key
	payload["collection_label"] = collectionLabel(key)
	payload["fields"] = entryFieldsFor(key, record.Document)
	payload["created"] = created[record.Route]
	deletable, reason := m.entryDeleteStatus(ctx, projectKey, record.Route, key)
	payload["deletable"] = deletable
	if reason != "" {
		payload["delete_block_reason"] = reason
	}
	return payload
}

func (m *Module) handleListContentCollections(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	pages, err := m.store.AllPages(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	articles := m.articleRoutes(r.Context(), projectKey)
	counts := map[string]int{}
	for _, page := range pages {
		counts[collectionKeyForRoute(page.Route, articles)]++
	}
	items := make([]map[string]any, 0, len(contentCollections))
	for _, item := range contentCollections {
		items = append(items, map[string]any{
			"key": item.Key, "label": item.Label, "description": item.Description, "count": counts[item.Key],
		})
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func queryInt(r *http.Request, name string, fallback int) int {
	raw := strings.TrimSpace(httpapi.Query(r, name))
	if raw == "" {
		return fallback
	}
	value := 0
	for _, char := range raw {
		if char < '0' || char > '9' {
			return fallback
		}
		value = value*10 + int(char-'0')
		if value > 100000 {
			return fallback
		}
	}
	return value
}

// thumbnailForTemplate 取集合模板中的首个内容图片作为列表缩略图，并应用素材槽位绑定。
func thumbnailForTemplate(siteDir string, manifest rendering.Manifest, template string, bindings map[string]string, cache map[string]string) string {
	relative := manifest.MirrorTemplates[template]
	if relative == "" {
		return ""
	}
	body, ok := cache[template]
	if !ok {
		raw, err := os.ReadFile(filepath.Join(siteDir, filepath.FromSlash(relative)))
		if err == nil {
			body = string(raw)
		}
		cache[template] = body
	}
	for _, tag := range entryThumbImgTagExpr.FindAllString(body, -1) {
		match := entryThumbImgSrcExpr.FindStringSubmatch(tag)
		if len(match) != 2 {
			continue
		}
		src := strings.TrimSpace(html.UnescapeString(match[1]))
		lower := strings.ToLower(src)
		if !strings.HasPrefix(src, "/static/") || strings.HasSuffix(lower, ".svg") ||
			strings.Contains(lower, "logo") || strings.Contains(lower, "favicon") ||
			strings.Contains(strings.ToLower(tag), "logo") {
			continue
		}
		if bound := strings.TrimSpace(bindings[src]); bound != "" {
			return bound
		}
		return src
	}
	return ""
}

func (m *Module) handleListEntries(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	pages, err := m.store.ListPages(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	created, err := m.store.ListCreatedPages(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	articles := m.articleRoutes(r.Context(), projectKey)
	manifest, _ := rendering.LoadManifest(m.siteDirValue())
	bindings := map[string]string{}
	if site, siteErr := m.store.GetSite(r.Context(), projectKey); siteErr == nil {
		bindings = site.Document.AssetSlots
	}
	thumbCache := map[string]string{}
	counts := map[string]int{}
	collection := strings.TrimSpace(httpapi.Query(r, "collection"))
	if collection != "" {
		if _, ok := collectionByKey(collection); !ok {
			httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"collection": {"未知的内容集合"}}))
			return
		}
	}
	keyword := strings.ToLower(strings.TrimSpace(httpapi.Query(r, "q")))
	filtered := make([]cmsstore.PageSummary, 0, len(pages))
	for _, page := range pages {
		key := collectionKeyForRoute(page.Route, articles)
		counts[key]++
		if collection != "" && key != collection {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(page.Title), keyword) && !strings.Contains(strings.ToLower(page.Route), keyword) {
			continue
		}
		filtered = append(filtered, page)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		left := strings.ToLower(filtered[i].Title)
		right := strings.ToLower(filtered[j].Title)
		if left == right {
			return filtered[i].Route < filtered[j].Route
		}
		return left < right
	})
	page := queryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := queryInt(r, "page_size", 50)
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 50
	}
	total := len(filtered)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := make([]map[string]any, 0, end-start)
	for _, summary := range filtered[start:end] {
		key := collectionKeyForRoute(summary.Route, articles)
		items = append(items, map[string]any{
			"route": summary.Route, "title": summary.Title, "template": summary.Template, "version": summary.Version,
			"updated_at": summary.UpdatedAt, "updated_by": summary.UpdatedBy,
			"collection": key, "collection_label": collectionLabel(key), "created": created[summary.Route],
			"thumbnail": thumbnailForTemplate(m.siteDirValue(), manifest, summary.Template, bindings, thumbCache),
		})
	}
	collections := make([]map[string]any, 0, len(contentCollections))
	for _, item := range contentCollections {
		collections = append(collections, map[string]any{
			"key": item.Key, "label": item.Label, "description": item.Description, "count": counts[item.Key],
		})
	}
	httpapi.WriteOK(w, r, map[string]any{
		"collections": collections, "collection": collection, "label": collectionLabel(collection),
		"items": items, "total": total, "page": page, "page_size": pageSize,
	})
}

func (m *Module) handleGetEntry(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	record, err := m.store.GetPage(r.Context(), projectKey, route)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	created, err := m.store.ListCreatedPages(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	articles := m.articleRoutes(r.Context(), projectKey)
	httpapi.WriteOK(w, r, map[string]any{"item": m.entryPayload(r.Context(), projectKey, record, created, articles)})
}

type updateEntryRequest struct {
	BaseVersion int64             `json:"base_version"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Fields      map[string]string `json:"fields"`
}

func syncMatchingTranslations(translations map[string]string, oldValue, newValue string) map[string]string {
	if len(translations) == 0 {
		return translations
	}
	updated := make(map[string]string, len(translations))
	for locale, value := range translations {
		if strings.TrimSpace(value) == strings.TrimSpace(oldValue) {
			updated[locale] = newValue
		} else {
			updated[locale] = value
		}
	}
	return updated
}

func (m *Module) handleUpdateEntry(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	var request updateEntryRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	current, err := m.store.GetPage(r.Context(), projectKey, route)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	articles := m.articleRoutes(r.Context(), projectKey)
	collection := collectionKeyForRoute(route, articles)
	document := current.Document
	if document.Mirror == nil {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"route": {"该页面不是结构化内容条目"}}))
		return
	}
	blocks := make([]rendering.TextBlock, len(document.Mirror.TextBlocks))
	copy(blocks, document.Mirror.TextBlocks)
	allowed := map[string]bool{}
	allowedLabels := map[string]string{}
	for _, field := range entryFieldsFor(collection, document) {
		allowed[field.Key] = true
		allowedLabels[field.Key] = field.Label
	}
	fieldErrors := map[string][]string{}
	nameValue := ""
	for key, value := range request.Fields {
		if !allowed[key] {
			fieldErrors["fields"] = []string{"字段不存在或已变更，请刷新后重试"}
			continue
		}
		if utf8.RuneCountInString(value) > 20000 {
			fieldErrors["fields."+key] = []string{"字段内容不能超过 20000 个字符"}
			continue
		}
		for index := range blocks {
			if blocks[index].Key != key {
				continue
			}
			oldValue := blocks[index].Value
			blocks[index].Value = value
			blocks[index].Translations = syncMatchingTranslations(blocks[index].Translations, oldValue, value)
			if allowedLabels[key] == "产品名称" || allowedLabels[key] == "分类名称" {
				nameValue = value
			}
			break
		}
	}
	if len(fieldErrors) > 0 {
		httpapi.WriteAppError(w, r, apperror.Validation(fieldErrors))
		return
	}
	oldTitle := document.Title
	oldDescription := document.Description
	document.Title = request.Title
	document.Description = request.Description
	// 名称字段是页面标题的数据源：仅改名称时同步标题前缀，避免下次读取时名称字段失配消失。
	if nameValue != "" && strings.TrimSpace(request.Title) == strings.TrimSpace(oldTitle) {
		oldShort := shortPageTitle(oldTitle)
		if oldShort != "" && strings.HasPrefix(oldTitle, oldShort) {
			document.Title = nameValue + oldTitle[len(oldShort):]
		} else {
			document.Title = nameValue
		}
	}
	if len(document.Translations) > 0 {
		translations := make(map[string]rendering.PageLocalization, len(document.Translations))
		for locale, item := range document.Translations {
			if strings.TrimSpace(item.Title) == strings.TrimSpace(oldTitle) {
				item.Title = strings.TrimSpace(request.Title)
			}
			if strings.TrimSpace(item.Description) == strings.TrimSpace(oldDescription) {
				item.Description = strings.TrimSpace(request.Description)
			}
			translations[locale] = item
		}
		document.Translations = translations
	}
	document.Mirror = &rendering.MirrorPage{Template: document.Mirror.Template, TextBlocks: blocks}
	principal := principalFromContext(r.Context())
	updated, err := m.store.UpdatePage(r.Context(), projectKey, route, request.BaseVersion, document, principal.User.Username)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.content.update", "page", projectKey+":"+route,
		"通过内容管理更新条目", map[string]any{"version": updated.Version, "route": route, "collection": collection})
	created, _ := m.store.ListCreatedPages(r.Context(), projectKey)
	httpapi.WriteOK(w, r, map[string]any{"item": m.entryPayload(r.Context(), projectKey, updated, created, articles), "preview_updated": previewUpdated})
}

type createEntryRequest struct {
	Collection string `json:"collection"`
	Title      string `json:"title"`
	Slug       string `json:"slug"`
}

func entryRouteFor(collection, slug string) string {
	switch collection {
	case "products":
		return "/product/" + slug
	case "product-categories":
		return "/product-category/" + slug
	case "articles":
		return "/blog/" + slug
	default:
		return ""
	}
}

func blockKeyPrefix(key string) string {
	index := strings.LastIndex(key, ":")
	if index <= 0 {
		return ""
	}
	return key[:index+1]
}

func (m *Module) entryBasePage(ctx context.Context, projectKey, collection string, articles map[string]bool) (rendering.PageContent, error) {
	pages, err := m.store.AllPages(ctx, projectKey)
	if err != nil {
		return rendering.PageContent{}, err
	}
	candidates := make([]rendering.PageContent, 0, len(pages))
	for _, page := range pages {
		if page.Mirror == nil || collectionKeyForRoute(page.Route, articles) != collection {
			continue
		}
		candidates = append(candidates, page)
	}
	if len(candidates) == 0 {
		return rendering.PageContent{}, validationErrorFor("collection", "该内容集合暂无可作为模板的条目")
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Route < candidates[j].Route })
	if collection == "products" {
		for _, candidate := range candidates {
			if candidate.Route == "/product/waffle-knit" {
				return candidate, nil
			}
		}
	}
	if collection == "articles" {
		best := 0
		for index := range candidates {
			if len(candidates[index].Mirror.TextBlocks) < len(candidates[best].Mirror.TextBlocks) {
				best = index
			}
		}
		return candidates[best], nil
	}
	return candidates[0], nil
}

func validationErrorFor(field, message string) error {
	return &cmsstore.ValidationError{Fields: map[string][]string{field: {message}}}
}

func clonePageDocument(page rendering.PageContent) (rendering.PageContent, error) {
	var cloned rendering.PageContent
	raw, err := json.Marshal(page)
	if err != nil {
		return renderedZero(), err
	}
	if err := json.Unmarshal(raw, &cloned); err != nil {
		return renderedZero(), err
	}
	cloned.Collection = ""
	if cloned.Mirror != nil {
		cloned.Mirror.CollectionBlocks = nil
	}
	return cloned, nil
}

func renderedZero() rendering.PageContent { return rendering.PageContent{} }

func (m *Module) writeManifest(siteDir string, manifest rendering.Manifest) error {
	sort.SliceStable(manifest.Routes, func(i, j int) bool { return manifest.Routes[i].Path < manifest.Routes[j].Path })
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	return os.WriteFile(filepath.Join(siteDir, "runtime-manifest.json"), encoded, 0o644)
}

func (m *Module) handleCreateEntry(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	var request createEntryRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	request.Collection = strings.TrimSpace(request.Collection)
	request.Title = strings.TrimSpace(request.Title)
	request.Slug = strings.ToLower(strings.TrimSpace(request.Slug))
	fields := map[string][]string{}
	if _, ok := collectionByKey(request.Collection); !ok || request.Collection == "pages" {
		fields["collection"] = []string{"仅支持在产品、产品分类或文章中新建条目"}
	}
	if request.Title == "" {
		fields["title"] = []string{"标题不能为空"}
	} else if utf8.RuneCountInString(request.Title) > 300 {
		fields["title"] = []string{"标题不能超过 300 个字符"}
	}
	if !entrySlugPattern.MatchString(request.Slug) || len(request.Slug) > 60 {
		fields["slug"] = []string{"URL 标识只能包含小写字母、数字和连字符，且不超过 60 个字符"}
	}
	if len(fields) > 0 {
		httpapi.WriteAppError(w, r, apperror.Validation(fields))
		return
	}
	route := entryRouteFor(request.Collection, request.Slug)
	m.entryMu.Lock()
	defer m.entryMu.Unlock()
	if _, err := m.store.GetPage(r.Context(), projectKey, route); err == nil {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"slug": {"该路由已存在，请更换 URL 标识"}}))
		return
	} else if !errors.Is(err, cmsstore.ErrNotFound) {
		m.writeCMSAppError(w, r, err)
		return
	}
	articles := m.articleRoutes(r.Context(), projectKey)
	base, err := m.entryBasePage(r.Context(), projectKey, request.Collection, articles)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	document, err := clonePageDocument(base)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	oldPrefix := ""
	if len(document.Mirror.TextBlocks) > 0 {
		oldPrefix = blockKeyPrefix(document.Mirror.TextBlocks[0].Key)
	}
	newPrefix := "p:" + strings.ReplaceAll(strings.TrimPrefix(route, "/"), "/", "-") + ":"
	oldTitle := base.Title
	oldShortTitle := shortPageTitle(base.Title)
	for index := range document.Mirror.TextBlocks {
		block := &document.Mirror.TextBlocks[index]
		if oldPrefix != "" && strings.HasPrefix(block.Key, oldPrefix) {
			block.Key = newPrefix + strings.TrimPrefix(block.Key, oldPrefix)
		}
		if strings.TrimSpace(block.Value) == oldShortTitle || strings.TrimSpace(block.Value) == oldTitle {
			block.Value = request.Title
			block.Translations = syncMatchingTranslations(block.Translations, oldShortTitle, request.Title)
			if len(block.Translations) == 0 {
				block.Translations = nil
			}
		} else if len(block.Translations) > 0 {
			block.Translations = syncMatchingTranslations(block.Translations, oldShortTitle, request.Title)
		}
		if strings.Contains(block.Label, oldShortTitle) {
			block.Label = strings.ReplaceAll(block.Label, oldShortTitle, request.Title)
		}
	}
	newTemplate := "mirror-" + strings.ReplaceAll(strings.TrimPrefix(route, "/"), "/", "-")
	document.Route = route
	document.Title = request.Title
	document.Description = ""
	document.SourceURL = ""
	document.Translations = nil
	document.Template = newTemplate
	document.Mirror.Template = newTemplate
	manifest, err := rendering.LoadManifest(m.siteDirValue())
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	for _, existing := range manifest.Routes {
		if rendering.NormalizeRoute(existing.Path) == route {
			httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"slug": {"该路由已在站点清单中存在，请更换 URL 标识"}}))
			return
		}
	}
	baseRelative := manifest.MirrorTemplates[base.Mirror.Template]
	if baseRelative == "" {
		m.writeCMSAppError(w, r, apperror.Validation(map[string][]string{"collection": {"所选模板缺少镜像源文件，无法新建"}}))
		return
	}
	baseBody, err := os.ReadFile(filepath.Join(m.siteDirValue(), filepath.FromSlash(baseRelative)))
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	body := string(baseBody)
	if oldPrefix != "" {
		body = strings.ReplaceAll(body, oldPrefix, newPrefix)
	}
	if oldShortTitle != "" && oldShortTitle != request.Title {
		body = strings.ReplaceAll(body, oldShortTitle, html.EscapeString(request.Title))
		body = strings.ReplaceAll(body, html.EscapeString(oldShortTitle), html.EscapeString(request.Title))
	}
	newRelative := "templates/mirror/" + strings.TrimPrefix(newTemplate, "mirror-") + ".html"
	newPath := filepath.Join(m.siteDirValue(), filepath.FromSlash(newRelative))
	if _, statErr := os.Stat(newPath); statErr == nil {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"slug": {"目标模板文件已存在，请更换 URL 标识"}}))
		return
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	if err := os.WriteFile(newPath, []byte(body), 0o644); err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	manifest.MirrorTemplates[newTemplate] = newRelative
	manifest.Routes = append(manifest.Routes, rendering.RouteRecord{Path: route, Template: newTemplate, Title: request.Title})
	if err := m.writeManifest(m.siteDirValue(), manifest); err != nil {
		_ = os.Remove(newPath)
		m.writeCMSAppError(w, r, err)
		return
	}
	principal := principalFromContext(r.Context())
	record, err := m.store.CreatePage(r.Context(), projectKey, document, principal.User.Username)
	if err != nil {
		_ = os.Remove(newPath)
		m.removeRouteFromManifest(route, newTemplate)
		m.writeCMSAppError(w, r, err)
		return
	}
	if err := m.store.RecordCreatedPage(r.Context(), projectKey, route, principal.User.Username); err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.content.create", "page", projectKey+":"+route,
		"通过内容管理新建条目", map[string]any{"route": route, "collection": request.Collection, "base": base.Route})
	created, _ := m.store.ListCreatedPages(r.Context(), projectKey)
	httpapi.WriteOK(w, r, map[string]any{"item": m.entryPayload(r.Context(), projectKey, record, created, articles), "preview_updated": previewUpdated})
}

func (m *Module) removeRouteFromManifest(route, template string) {
	manifest, err := rendering.LoadManifest(m.siteDirValue())
	if err != nil {
		return
	}
	routes := make([]rendering.RouteRecord, 0, len(manifest.Routes))
	for _, item := range manifest.Routes {
		if rendering.NormalizeRoute(item.Path) == rendering.NormalizeRoute(route) {
			continue
		}
		routes = append(routes, item)
	}
	manifest.Routes = routes
	if template != "" {
		delete(manifest.MirrorTemplates, template)
	}
	_ = m.writeManifest(m.siteDirValue(), manifest)
}

func (m *Module) handleDeleteEntry(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	m.entryMu.Lock()
	defer m.entryMu.Unlock()
	record, err := m.store.GetPage(r.Context(), projectKey, route)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	articles := m.articleRoutes(r.Context(), projectKey)
	collection := collectionKeyForRoute(route, articles)
	if deletable, reason := m.entryDeleteStatus(r.Context(), projectKey, route, collection); !deletable {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"route": {reason}}))
		return
	}
	template := ""
	if record.Document.Mirror != nil {
		template = record.Document.Mirror.Template
	}
	if err := m.store.DeletePage(r.Context(), projectKey, route); err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	_ = m.store.ForgetCreatedPage(r.Context(), projectKey, route)
	manifest, manifestErr := rendering.LoadManifest(m.siteDirValue())
	templateRelative := ""
	dropTemplate := template
	if manifestErr == nil {
		templateRelative = manifest.MirrorTemplates[template]
		for _, item := range manifest.Routes {
			if rendering.NormalizeRoute(item.Path) != rendering.NormalizeRoute(route) && item.Template == template {
				// 模板被其他路由共用时只移除当前路由，避免误删共用模板文件。
				dropTemplate = ""
				templateRelative = ""
				break
			}
		}
		m.removeRouteFromManifest(route, dropTemplate)
	}
	if templateRelative != "" && strings.HasPrefix(templateRelative, "templates/mirror/") {
		_ = os.Remove(filepath.Join(m.siteDirValue(), filepath.FromSlash(templateRelative)))
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.content.delete", "page", projectKey+":"+route,
		"通过内容管理删除条目", map[string]any{"route": route, "collection": collection})
	httpapi.WriteOK(w, r, map[string]any{"deleted": true, "route": route, "preview_updated": previewUpdated})
}

// assetQuery 对素材列表做搜索、引用过滤、排序与分页；未传 page_size 时返回全部，兼容素材库全量读取。
type assetQuery struct {
	Keyword  string
	Usage    string
	Sort     string
	Page     int
	PageSize int
}

func parseAssetQuery(r *http.Request) assetQuery {
	query := assetQuery{
		Keyword:  strings.ToLower(strings.TrimSpace(httpapi.Query(r, "q"))),
		Usage:    strings.ToLower(strings.TrimSpace(httpapi.Query(r, "usage"))),
		Sort:     strings.ToLower(strings.TrimSpace(httpapi.Query(r, "sort"))),
		Page:     queryInt(r, "page", 1),
		PageSize: queryInt(r, "page_size", 0),
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize < 0 || query.PageSize > 100 {
		query.PageSize = 100
	}
	if query.Sort != "name" && query.Sort != "size" {
		query.Sort = "recent"
	}
	if query.Usage != "used" && query.Usage != "unused" {
		query.Usage = ""
	}
	return query
}

func assetMatchesQuery(payload map[string]any, query assetQuery) bool {
	slotCount, _ := payload["slot_count"].(int)
	if query.Usage == "used" && slotCount == 0 {
		return false
	}
	if query.Usage == "unused" && slotCount > 0 {
		return false
	}
	if query.Keyword == "" {
		return true
	}
	filename, _ := payload["filename"].(string)
	mime, _ := payload["mime"].(string)
	id := fmt.Sprintf("%v", payload["id"])
	haystack := strings.ToLower(filename + " " + mime + " " + id)
	return strings.Contains(haystack, query.Keyword)
}

func sortAssetItems(items []map[string]any, order string) {
	sort.SliceStable(items, func(i, j int) bool {
		switch order {
		case "name":
			left, _ := items[i]["filename"].(string)
			right, _ := items[j]["filename"].(string)
			if strings.EqualFold(left, right) {
				return fmt.Sprintf("%v", items[i]["id"]) < fmt.Sprintf("%v", items[j]["id"])
			}
			return strings.ToLower(left) < strings.ToLower(right)
		case "size":
			left, _ := items[i]["size"].(int64)
			right, _ := items[j]["size"].(int64)
			return left > right
		default:
			left, _ := items[i]["id"].(int64)
			right, _ := items[j]["id"].(int64)
			return left > right
		}
	})
}
