package rendering

import (
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	collectionBlockStartPrefix = "<!--CMS:collection:start:"
	collectionBlockEndPrefix   = "<!--CMS:collection:end:"
)

var (
	regexpCollectionMarker = regexp.MustCompile(`<!--CMS:collection:(?:start|end):[A-Za-z0-9_-]+-->`)
	regexpImageTag         = regexp.MustCompile(`(?i)<img\b[^>]*>`)
	regexpImageSrc         = regexp.MustCompile(`(?i)\bsrc="([^"]+)"`)
	regexpImageWidth       = regexp.MustCompile(`(?i)\bwidth="(\d+)"`)
	regexpImageHeight      = regexp.MustCompile(`(?i)\bheight="(\d+)"`)
	regexpHeadClose        = regexp.MustCompile(`(?i)</head>`)
)

const collectionBlockStyles = `<style id="site-collection-styles">` +
	`.site-collection-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:20px}` +
	`.site-collection-card{display:flex;flex-direction:column;background:#fff;border:1px solid #e5e7eb;border-radius:10px;overflow:hidden}` +
	`.site-collection-media{display:block;aspect-ratio:4/5;overflow:hidden;background:#f3f4f6}` +
	`.site-collection-media img{width:100%;height:100%;object-fit:cover;display:block}` +
	`.site-collection-body{padding:14px 16px 16px;display:flex;flex-direction:column;gap:8px;flex:1}` +
	`.site-collection-body h3{margin:0;font-size:1.05rem;line-height:1.35}` +
	`.site-collection-body h3 a{color:inherit;text-decoration:none}` +
	`.site-collection-body p{margin:0;color:#4b5563;font-size:.92rem;line-height:1.55}` +
	`.site-collection-more{margin-top:auto;font-size:.9rem;font-weight:600;color:#0f766e;text-decoration:none}` +
	`.site-collection-empty{margin:0;padding:18px;border:1px dashed #cbd5e1;border-radius:10px;color:#64748b}` +
	`</style>`

// CollectionBlockStartMarker 返回集合区块的起始标记。
func CollectionBlockStartMarker(key string) string {
	return collectionBlockStartPrefix + key + "-->"
}

// CollectionBlockEndMarker 返回集合区块的结束标记。
func CollectionBlockEndMarker(key string) string {
	return collectionBlockEndPrefix + key + "-->"
}

// applyCollectionBlocks 将已绑定的集合区块替换为动态卡片；未绑定的遗留标记只移除标记、保留静态内容。
func applyCollectionBlocks(body string, blocks []CollectionBlock, pages []PageContent, templates map[string]string, locale, defaultLocale string) string {
	applied := false
	for _, block := range blocks {
		key := strings.TrimSpace(block.Key)
		if key == "" || strings.TrimSpace(block.Collection) == "" {
			continue
		}
		startMarker := CollectionBlockStartMarker(key)
		endMarker := CollectionBlockEndMarker(key)
		start := strings.Index(body, startMarker)
		if start < 0 {
			continue
		}
		end := strings.Index(body[start+len(startMarker):], endMarker)
		if end < 0 {
			continue
		}
		end += start + len(startMarker)
		inner := buildCollectionBlockHTML(block, pages, templates, locale, defaultLocale)
		body = body[:start+len(startMarker)] + inner + body[end:]
		applied = true
	}
	body = regexpCollectionMarker.ReplaceAllString(body, "")
	if applied {
		body = injectCollectionStyles(body)
	}
	return body
}

func buildCollectionBlockHTML(block CollectionBlock, pages []PageContent, templates map[string]string, locale, defaultLocale string) string {
	items := make([]PageContent, 0, len(pages))
	for _, page := range pages {
		if page.Collection != "" && page.Collection == block.Collection {
			items = append(items, page)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Route < items[j].Route })
	if block.Limit > 0 && len(items) > block.Limit {
		items = items[:block.Limit]
	}
	var builder strings.Builder
	builder.WriteString(`<div class="site-collection-block" data-site-collection="` + html.EscapeString(block.Collection) + `" style="grid-column:1/-1">`)
	if title := strings.TrimSpace(block.Title); title != "" {
		builder.WriteString(`<h2 class="site-collection-title">` + html.EscapeString(title) + `</h2>`)
	}
	if len(items) == 0 {
		builder.WriteString(`<p class="site-collection-empty">` + html.EscapeString(collectionEmptyText(locale)) + `</p></div>`)
		return builder.String()
	}
	builder.WriteString(`<div class="site-collection-grid">`)
	for _, item := range items {
		href := html.EscapeString(RouteForLocale(item.Route, locale, defaultLocale))
		title := html.EscapeString(collectionDisplayTitle(item.Title))
		builder.WriteString(`<article class="site-collection-card"><a class="site-collection-media" href="` + href + `">`)
		if image := collectionCardImage(item, templates); image != "" {
			builder.WriteString(`<img src="` + html.EscapeString(image) + `" alt="` + title + `" loading="lazy">`)
		}
		builder.WriteString(`</a><div class="site-collection-body"><h3><a href="` + href + `">` + title + `</a></h3>`)
		if description := strings.TrimSpace(item.Description); description != "" {
			builder.WriteString(`<p>` + html.EscapeString(description) + `</p>`)
		}
		builder.WriteString(`<a class="site-collection-more" href="` + href + `">` + html.EscapeString(collectionMoreText(locale)) + `</a></div></article>`)
	}
	builder.WriteString(`</div></div>`)
	return builder.String()
}

func collectionCardImage(item PageContent, templates map[string]string) string {
	if item.Mirror == nil {
		return ""
	}
	templateHTML, ok := templates[item.Mirror.Template]
	if !ok {
		return ""
	}
	best := ""
	bestArea := -1
	for _, tag := range regexpImageTag.FindAllString(templateHTML, -1) {
		match := regexpImageSrc.FindStringSubmatch(tag)
		if match == nil {
			continue
		}
		src := strings.TrimSpace(match[1])
		lowerTag := strings.ToLower(tag)
		lowerSrc := strings.ToLower(src)
		if src == "" || strings.HasPrefix(lowerSrc, "data:") || strings.Contains(lowerSrc, ".svg") ||
			strings.Contains(lowerSrc, "logo") || strings.Contains(lowerTag, "avatar") {
			continue
		}
		area := 0
		hasSize := false
		width := 0
		height := 0
		if found := regexpImageWidth.FindStringSubmatch(tag); found != nil {
			width, _ = strconv.Atoi(found[1])
			hasSize = true
		}
		if found := regexpImageHeight.FindStringSubmatch(tag); found != nil {
			height, _ = strconv.Atoi(found[1])
			hasSize = true
		}
		area = width * height
		if hasSize && area < 200*200 {
			continue
		}
		if area > bestArea {
			best = src
			bestArea = area
		}
	}
	return best
}

func collectionDisplayTitle(title string) string {
	title = strings.TrimSpace(title)
	for _, separator := range []string{" – ", " — ", " | "} {
		if index := strings.Index(title, separator); index > 0 {
			return strings.TrimSpace(title[:index])
		}
	}
	return title
}

func collectionEmptyText(locale string) string {
	if strings.HasPrefix(strings.ToLower(NormalizeLocaleCode(locale)), "zh") {
		return "暂无内容，请在内容管理中发布条目。"
	}
	return "No items published yet."
}

func collectionMoreText(locale string) string {
	if strings.HasPrefix(strings.ToLower(NormalizeLocaleCode(locale)), "zh") {
		return "查看详情 →"
	}
	return "View details →"
}

func injectCollectionStyles(body string) string {
	if strings.Contains(body, `id="site-collection-styles"`) {
		return body
	}
	if index := regexpHeadClose.FindStringIndex(body); index != nil {
		return body[:index[0]] + collectionBlockStyles + body[index[0]:]
	}
	return collectionBlockStyles + body
}

// RemoveCollectionBlockMarkers 移除指定集合区块的定位标记，保留标记之间的静态回退内容。
func RemoveCollectionBlockMarkers(templateHTML, key string) string {
	replaced := strings.ReplaceAll(templateHTML, CollectionBlockStartMarker(key), "")
	return strings.ReplaceAll(replaced, CollectionBlockEndMarker(key), "")
}
