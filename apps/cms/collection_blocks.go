package cms

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/iotames/easyadmin/infra/apperror"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/lib/rendering"
	"golang.org/x/net/html"
)

const (
	collectionBlockDefaultLimit = 12
	collectionBlockMaxLimit     = 48
)

// annotateCollections 为渲染器标注每一页的集合归属；归属规则与内容管理共用 collectionKeyForRoute。
func (m *Module) annotateCollections(ctx context.Context, projectKey string, pages []rendering.PageContent) {
	articles := m.articleRoutes(ctx, projectKey)
	for index := range pages {
		pages[index].Collection = collectionKeyForRoute(pages[index].Route, articles)
	}
}

func bindableCollection(key string) bool {
	return key == "products" || key == "product-categories" || key == "articles"
}

func clampCollectionLimit(limit int) int {
	if limit <= 0 {
		return collectionBlockDefaultLimit
	}
	if limit > collectionBlockMaxLimit {
		return collectionBlockMaxLimit
	}
	return limit
}

func nextCollectionBlockKey(blocks []rendering.CollectionBlock, collection string) string {
	used := make(map[string]bool, len(blocks))
	for _, block := range blocks {
		used[block.Key] = true
	}
	for index := 1; ; index++ {
		key := collection + "-" + strconv.Itoa(index)
		if !used[key] {
			return key
		}
	}
}

func (m *Module) collectionRoutes(ctx context.Context, projectKey, collection string) map[string]bool {
	out := map[string]bool{}
	pages, err := m.store.AllPages(ctx, projectKey)
	if err != nil {
		return out
	}
	articles := m.articleRoutes(ctx, projectKey)
	for _, page := range pages {
		if collectionKeyForRoute(page.Route, articles) == collection {
			out[rendering.NormalizeRoute(page.Route)] = true
		}
	}
	return out
}

type collectionRegion struct {
	tag        string
	class      string
	id         string
	occurrence int
	distinct   int
}

func elementAttr(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func nodeElementDepth(node *html.Node) int {
	depth := 0
	for current := node.Parent; current != nil; current = current.Parent {
		if current.Type == html.ElementNode {
			depth++
		}
	}
	return depth
}

func collectAnchorRoutes(node *html.Node, routes map[string]bool, out map[string]struct{}) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		if child.Data == "a" {
			href := strings.TrimSpace(elementAttr(child, "href"))
			if index := strings.IndexAny(href, "#?"); index >= 0 {
				href = href[:index]
			}
			route := rendering.NormalizeRoute(href)
			if routes[route] {
				out[route] = struct{}{}
			}
		}
		collectAnchorRoutes(child, routes, out)
	}
}

func nodeLinksToRoute(node *html.Node, routes map[string]bool) bool {
	if node.Type == html.ElementNode && node.Data == "a" {
		href := strings.TrimSpace(elementAttr(node, "href"))
		if index := strings.IndexAny(href, "#?"); index >= 0 {
			href = href[:index]
		}
		if routes[rendering.NormalizeRoute(href)] {
			return true
		}
	}
	hrefs := map[string]struct{}{}
	collectAnchorRoutes(node, routes, hrefs)
	return len(hrefs) > 0
}

func directCardChildCount(node *html.Node, routes map[string]bool) int {
	count := 0
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		if nodeLinksToRoute(child, routes) {
			count++
		}
	}
	return count
}

// detectCollectionRegion 在模板中寻找“直接子元素是条目卡片”的列表容器：
// 以直接子卡片数量为主、覆盖的不同条目数为辅，避免误选包住侧边栏与正文的整块布局。
func detectCollectionRegion(templateHTML string, routes map[string]bool) (collectionRegion, bool) {
	doc, err := html.Parse(strings.NewReader(templateHTML))
	if err != nil {
		return collectionRegion{}, false
	}
	counters := map[string]int{}
	best := collectionRegion{}
	bestCards := 0
	bestDepth := -1
	var walk func(node *html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			class := elementAttr(node, "class")
			id := elementAttr(node, "id")
			counterKey := node.Data + "\x00" + class + "\x00" + id
			occurrence := counters[counterKey]
			counters[counterKey]++
			if class != "" || id != "" {
				hrefs := map[string]struct{}{}
				collectAnchorRoutes(node, routes, hrefs)
				cards := directCardChildCount(node, routes)
				if len(hrefs) >= 2 && cards >= 2 {
					depth := nodeElementDepth(node)
					better := cards > bestCards ||
						(cards == bestCards && len(hrefs) > best.distinct) ||
						(cards == bestCards && len(hrefs) == best.distinct && depth > bestDepth)
					if better {
						best = collectionRegion{tag: node.Data, class: class, id: id, occurrence: occurrence, distinct: len(hrefs)}
						bestCards = cards
						bestDepth = depth
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	return best, best.distinct >= 2
}

func regionMatchesTag(tagText string, region collectionRegion) bool {
	if region.class != "" {
		return strings.Contains(tagText, `class="`+region.class+`"`)
	}
	return region.id != "" && strings.Contains(tagText, `id="`+region.id+`"`)
}

func matchingCloseTag(body string, from int, tag string) (int, bool) {
	re := regexp.MustCompile(`(?is)<(/?)` + regexp.QuoteMeta(tag) + `\b[^>]*>`)
	depth := 1
	rest := body[from:]
	for _, loc := range re.FindAllStringIndex(rest, -1) {
		token := rest[loc[0]:loc[1]]
		if strings.HasSuffix(token, "/>") {
			continue
		}
		if strings.HasPrefix(token, "</") {
			depth--
			if depth == 0 {
				return from + loc[0], true
			}
			continue
		}
		depth++
	}
	return 0, false
}

// locateCollectionRegion 把 DOM 中识别出的容器映射回原始模板字节区间，避免整页重序列化。
func locateCollectionRegion(templateHTML string, region collectionRegion) (int, int, bool) {
	openRe := regexp.MustCompile(`(?is)<` + regexp.QuoteMeta(region.tag) + `\b[^>]*>`)
	seen := 0
	for _, loc := range openRe.FindAllStringIndex(templateHTML, -1) {
		if !regionMatchesTag(templateHTML[loc[0]:loc[1]], region) {
			continue
		}
		if seen == region.occurrence {
			closeStart, ok := matchingCloseTag(templateHTML, loc[1], region.tag)
			if !ok {
				return 0, 0, false
			}
			return loc[1], closeStart, true
		}
		seen++
	}
	return 0, 0, false
}

func wrapCollectionRegion(templateHTML, key string, startTagEnd, closeStart int) string {
	return templateHTML[:startTagEnd] + rendering.CollectionBlockStartMarker(key) +
		templateHTML[startTagEnd:closeStart] + rendering.CollectionBlockEndMarker(key) + templateHTML[closeStart:]
}

type bindCollectionBlockRequest struct {
	Collection  string `json:"collection"`
	Limit       int    `json:"limit"`
	Title       string `json:"title"`
	BaseVersion int64  `json:"base_version"`
}

func (m *Module) handleBindCollectionBlock(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	var request bindCollectionBlockRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	collection := strings.TrimSpace(request.Collection)
	if !bindableCollection(collection) {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"collection": {"仅支持绑定产品、产品分类或文章集合"}}))
		return
	}
	principal := principalFromContext(r.Context())
	record, err := m.store.GetPage(r.Context(), projectKey, route)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	document := record.Document
	if document.Mirror == nil {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"route": {"只有镜像模板页面可以绑定集合区块"}}))
		return
	}
	for _, block := range document.Mirror.CollectionBlocks {
		if block.Collection == collection {
			httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"collection": {"本页已绑定该集合的动态列表"}}))
			return
		}
	}
	manifest, err := rendering.LoadManifest(m.siteDirValue())
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	relative := manifest.MirrorTemplates[document.Mirror.Template]
	if relative == "" {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"route": {"该页面模板不在镜像模板清单中"}}))
		return
	}
	templatePath := filepath.Join(m.siteDirValue(), filepath.FromSlash(relative))
	original, err := os.ReadFile(templatePath)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	region, ok := detectCollectionRegion(string(original), m.collectionRoutes(r.Context(), projectKey, collection))
	if !ok {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"collection": {"未能在本页模板中找到「" + collectionLabel(collection) + "」列表（至少需要 2 条指向该集合条目的卡片链接）"}}))
		return
	}
	startTagEnd, closeStart, ok := locateCollectionRegion(string(original), region)
	if !ok {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"collection": {"已识别到列表区域，但无法在模板中精确定位，请检查模板结构"}}))
		return
	}
	key := nextCollectionBlockKey(document.Mirror.CollectionBlocks, collection)
	wrapped := wrapCollectionRegion(string(original), key, startTagEnd, closeStart)
	if err := os.WriteFile(templatePath, []byte(wrapped), 0o644); err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	block := rendering.CollectionBlock{Key: key, Collection: collection, Limit: clampCollectionLimit(request.Limit), Title: strings.TrimSpace(request.Title)}
	document.Mirror.CollectionBlocks = append(document.Mirror.CollectionBlocks, block)
	updated, err := m.store.UpdatePage(r.Context(), projectKey, route, request.BaseVersion, document, principal.User.Username)
	if err != nil {
		_ = os.WriteFile(templatePath, original, 0o644)
		m.writeCMSAppError(w, r, err)
		return
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.collection.bind", "page", projectKey+":"+route, "绑定集合区块", map[string]any{"key": key, "collection": collection, "version": updated.Version})
	httpapi.WriteOK(w, r, map[string]any{"item": pagePayload(updated), "block": block, "preview_updated": previewUpdated})
}

func (m *Module) handleUnbindCollectionBlock(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	key := strings.TrimSpace(httpapi.Query(r, "key"))
	baseVersion, err := strconv.ParseInt(strings.TrimSpace(httpapi.Query(r, "base_version")), 10, 64)
	if key == "" || err != nil || baseVersion <= 0 {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"key": {"缺少集合区块标识或版本号"}}))
		return
	}
	principal := principalFromContext(r.Context())
	record, err := m.store.GetPage(r.Context(), projectKey, route)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	document := record.Document
	if document.Mirror == nil {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"route": {"该页面没有集合区块"}}))
		return
	}
	index := -1
	for position, block := range document.Mirror.CollectionBlocks {
		if block.Key == key {
			index = position
			break
		}
	}
	if index < 0 {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"key": {"未找到该集合区块"}}))
		return
	}
	manifest, err := rendering.LoadManifest(m.siteDirValue())
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	relative := manifest.MirrorTemplates[document.Mirror.Template]
	templatePath := filepath.Join(m.siteDirValue(), filepath.FromSlash(relative))
	original, readErr := os.ReadFile(templatePath)
	restored := ""
	if readErr == nil {
		restored = rendering.RemoveCollectionBlockMarkers(string(original), key)
		if restored != string(original) {
			if writeErr := os.WriteFile(templatePath, []byte(restored), 0o644); writeErr != nil {
				m.writeCMSAppError(w, r, writeErr)
				return
			}
		}
	}
	document.Mirror.CollectionBlocks = append(document.Mirror.CollectionBlocks[:index], document.Mirror.CollectionBlocks[index+1:]...)
	updated, err := m.store.UpdatePage(r.Context(), projectKey, route, baseVersion, document, principal.User.Username)
	if err != nil {
		if readErr == nil && restored != string(original) {
			_ = os.WriteFile(templatePath, original, 0o644)
		}
		m.writeCMSAppError(w, r, err)
		return
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.collection.unbind", "page", projectKey+":"+route, "取消集合区块绑定", map[string]any{"key": key, "version": updated.Version})
	httpapi.WriteOK(w, r, map[string]any{"item": pagePayload(updated), "preview_updated": previewUpdated})
}
