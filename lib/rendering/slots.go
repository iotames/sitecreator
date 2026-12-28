package rendering

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// 图片槽位类型与品牌聚合键。槽位 key 取模板中的原始图片路径，绑定素材后渲染时统一替换。
const (
	SlotKindLogo       = "logo"
	SlotKindFavicon    = "favicon"
	SlotKindImage      = "image"
	SlotKindBackground = "background"

	BrandSlotLogo    = "brand:logo"
	BrandSlotFavicon = "brand:favicon"
)

// ImageSlot 描述镜像模板中一个可被素材替换的图片槽位及其影响范围。
type ImageSlot struct {
	Key       string   `json:"key"`
	Kind      string   `json:"kind"`
	Label     string   `json:"label"`
	Uses      int      `json:"uses"`
	PageCount int      `json:"page_count"`
	Pages     []string `json:"pages"`
}

var (
	regexpImgTag      = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	regexpImgSrc      = regexp.MustCompile(`(?i)\ssrc\s*=\s*"([^"]*)"`)
	regexpImgSrcset   = regexp.MustCompile(`(?i)\ssrcset\s*=\s*"([^"]*)"`)
	regexpImgSrcAny   = regexp.MustCompile(`(?i)(\ssrc\s*=\s*")([^"]*)(")`)
	regexpImgSrcsetAt = regexp.MustCompile(`(?i)\s+srcset\s*=\s*"[^"]*"`)
	regexpImgSizesAt  = regexp.MustCompile(`(?i)\s+sizes\s*=\s*"[^"]*"`)
	regexpCSSURL      = regexp.MustCompile(`(?i)url\(\s*['"]?(/static/[^'")\s]+)['"]?\s*\)`)
	regexpIconLinkTag = regexp.MustCompile(`(?is)<link\b[^>]*\brel\s*=\s*"[^"]*icon[^"]*"[^>]*>`)
	regexpLinkHrefAny = regexp.MustCompile(`(?i)(\shref\s*=\s*")([^"]*)(")`)
	regexpLogoHint    = regexp.MustCompile(`(?i)\b(?:alt|class|id)\s*=\s*"[^"]*logo[^"]*"`)
)

// normalizeSlotKey 只接受站点静态资源路径作为槽位 key。
func normalizeSlotKey(raw string) string {
	value := strings.TrimSpace(html.UnescapeString(raw))
	if !strings.HasPrefix(value, "/static/") || strings.ContainsAny(value, "\"'<>") {
		return ""
	}
	return value
}

// imgSlotKey 取 <img> 的 src 作为槽位 key；缺 src 时退回 srcset 的第一个候选。
func imgSlotKey(tag string) string {
	if match := regexpImgSrc.FindStringSubmatch(tag); len(match) == 2 {
		if key := normalizeSlotKey(match[1]); key != "" {
			return key
		}
	}
	if match := regexpImgSrcset.FindStringSubmatch(tag); len(match) == 2 {
		for _, candidate := range strings.Split(match[1], ",") {
			fields := strings.Fields(strings.TrimSpace(candidate))
			if len(fields) == 0 {
				continue
			}
			if key := normalizeSlotKey(fields[0]); key != "" {
				return key
			}
		}
	}
	return ""
}

func insertTagAttribute(tag, attribute string) string {
	trimmed := strings.TrimRight(tag, " \t\r\n")
	if strings.HasSuffix(trimmed, "/>") {
		return strings.TrimSuffix(trimmed, "/>") + attribute + "/>"
	}
	if strings.HasSuffix(trimmed, ">") {
		return strings.TrimSuffix(trimmed, ">") + attribute + ">"
	}
	return tag
}

type templateSlotStats struct {
	uses       int
	templates  map[string]bool
	background bool
	logoLike   bool
}

// looksLikeLogoKey 通过文件名中的 logo 线索识别非 SVG 品牌 Logo。
func looksLikeLogoKey(key string) bool {
	name := strings.ToLower(key)
	if index := strings.LastIndex(name, "/"); index >= 0 {
		name = name[index+1:]
	}
	return strings.Contains(name, "logo")
}

// collectTemplateSlotStats 统计单个模板中的图片槽位引用：<img> 标签、内联 background url() 与 icon 链接。
func collectTemplateSlotStats(body string) (map[string]*templateSlotStats, int) {
	stats := map[string]*templateSlotStats{}
	add := func(key string, background, logoLike bool) {
		item, ok := stats[key]
		if !ok {
			item = &templateSlotStats{templates: map[string]bool{}}
			stats[key] = item
		}
		item.uses++
		if background {
			item.background = true
		}
		if logoLike {
			item.logoLike = true
		}
	}
	for _, tag := range regexpImgTag.FindAllString(body, -1) {
		if key := imgSlotKey(tag); key != "" {
			add(key, false, looksLikeLogoKey(key) || regexpLogoHint.MatchString(tag))
		}
	}
	for _, match := range regexpCSSURL.FindAllStringSubmatch(body, -1) {
		if key := normalizeSlotKey(match[1]); key != "" {
			add(key, true, false)
		}
	}
	faviconUses := len(regexpIconLinkTag.FindAllString(body, -1))
	return stats, faviconUses
}

// scanMirrorSlots 扫描已加载的镜像模板，返回槽位明细、Logo 槽位集合与是否存在 icon 链接。
func scanMirrorSlots(mirrorTemplates map[string]string, templatePages map[string][]string) ([]ImageSlot, map[string]bool, bool) {
	totalTemplates := len(mirrorTemplates)
	byKey := map[string]*templateSlotStats{}
	templateSet := map[string]map[string]bool{}
	faviconPages := map[string]bool{}
	faviconUses := 0
	for name, body := range mirrorTemplates {
		stats, iconUses := collectTemplateSlotStats(body)
		for key, item := range stats {
			target, ok := byKey[key]
			if !ok {
				target = &templateSlotStats{templates: map[string]bool{}}
				byKey[key] = target
			}
			target.uses += item.uses
			if item.background {
				target.background = true
			}
			if item.logoLike {
				target.logoLike = true
			}
			target.templates[name] = true
			if templateSet[key] == nil {
				templateSet[key] = map[string]bool{}
			}
			templateSet[key][name] = true
		}
		if iconUses > 0 {
			faviconUses += iconUses
			for _, page := range templatePages[name] {
				faviconPages[page] = true
			}
		}
	}
	slots := make([]ImageSlot, 0, len(byKey)+2)
	logoKeys := map[string]bool{}
	logoPages := map[string]bool{}
	logoUses := 0
	for key, item := range byKey {
		pages := pagesForTemplates(item.templates, templatePages)
		kind := SlotKindImage
		if item.background {
			kind = SlotKindBackground
		} else if item.logoLike || (strings.HasSuffix(strings.ToLower(key), ".svg") && totalTemplates > 0 && len(item.templates)*2 >= totalTemplates) {
			kind = SlotKindLogo
			logoKeys[key] = true
			logoUses += item.uses
			for _, page := range pages {
				logoPages[page] = true
			}
		}
		slots = append(slots, ImageSlot{
			Key:       key,
			Kind:      kind,
			Label:     slotLabel(kind, key),
			Uses:      item.uses,
			PageCount: len(pages),
			Pages:     pages,
		})
	}
	sort.SliceStable(slots, func(i, j int) bool {
		if slots[i].PageCount != slots[j].PageCount {
			return slots[i].PageCount > slots[j].PageCount
		}
		if slots[i].Uses != slots[j].Uses {
			return slots[i].Uses > slots[j].Uses
		}
		return slots[i].Key < slots[j].Key
	})
	brand := make([]ImageSlot, 0, 2)
	if len(logoKeys) > 0 {
		pages := sortedKeys(logoPages)
		brand = append(brand, ImageSlot{
			Key:       BrandSlotLogo,
			Kind:      SlotKindLogo,
			Label:     "站点 Logo（桌面与移动版统一）",
			Uses:      logoUses,
			PageCount: len(pages),
			Pages:     pages,
		})
	}
	if faviconUses > 0 {
		pages := sortedKeys(faviconPages)
		brand = append(brand, ImageSlot{
			Key:       BrandSlotFavicon,
			Kind:      SlotKindFavicon,
			Label:     "浏览器图标（Favicon）",
			Uses:      faviconUses,
			PageCount: len(pages),
			Pages:     pages,
		})
	}
	return append(brand, slots...), logoKeys, faviconUses > 0
}

func pagesForTemplates(templates map[string]bool, templatePages map[string][]string) []string {
	set := map[string]bool{}
	for name := range templates {
		for _, page := range templatePages[name] {
			set[page] = true
		}
	}
	return sortedKeys(set)
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func slotLabel(kind, key string) string {
	name := key
	if index := strings.LastIndex(key, "/"); index >= 0 && index+1 < len(key) {
		name = key[index+1:]
	}
	switch kind {
	case SlotKindLogo:
		return "站点 Logo · " + name
	case SlotKindBackground:
		return "背景图 · " + name
	default:
		return "页面图片 · " + name
	}
}

// ScanImageSlots 扫描站点实例的镜像模板，返回全部图片槽位（含品牌聚合槽位），按影响页面数排序。
func ScanImageSlots(siteDir string) ([]ImageSlot, error) {
	manifest, err := LoadManifest(siteDir)
	if err != nil {
		return nil, err
	}
	templatePages := map[string][]string{}
	for _, route := range manifest.Routes {
		templatePages[route.Template] = append(templatePages[route.Template], route.Path)
	}
	mirrorTemplates := make(map[string]string, len(manifest.MirrorTemplates))
	for name, relative := range manifest.MirrorTemplates {
		body, err := os.ReadFile(filepath.Join(siteDir, filepath.FromSlash(relative)))
		if err != nil {
			return nil, err
		}
		mirrorTemplates[name] = string(body)
	}
	slots, _, _ := scanMirrorSlots(mirrorTemplates, templatePages)
	return slots, nil
}

// annotateMirrorImages 在预览模式下为可替换图片插入 data-cms-slot 定位属性；不改变可见输出。
func annotateMirrorImages(body string) string {
	body = regexpImgTag.ReplaceAllStringFunc(body, func(tag string) string {
		if strings.Contains(tag, "data-cms-slot=") {
			return tag
		}
		key := imgSlotKey(tag)
		if key == "" {
			return tag
		}
		return insertTagAttribute(tag, ` data-cms-slot="`+html.EscapeString(key)+`"`)
	})
	return regexpIconLinkTag.ReplaceAllStringFunc(body, func(tag string) string {
		if strings.Contains(tag, "data-cms-slot=") {
			return tag
		}
		return insertTagAttribute(tag, ` data-cms-slot="`+BrandSlotFavicon+`"`)
	})
}

func isStaticSlotURL(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), "/static/") && !strings.ContainsAny(value, "\"'<>")
}

func rewriteImgTagSource(tag, newURL string) string {
	escaped := html.EscapeString(newURL)
	if regexpImgSrc.MatchString(tag) {
		out := regexpImgSrcAny.ReplaceAllStringFunc(tag, func(match string) string {
			parts := regexpImgSrcAny.FindStringSubmatch(match)
			return parts[1] + escaped + parts[3]
		})
		out = regexpImgSrcsetAt.ReplaceAllString(out, "")
		out = regexpImgSizesAt.ReplaceAllString(out, "")
		return out
	}
	return insertTagAttribute(tag, ` src="`+escaped+`"`)
}

// applyMirrorImageSlots 按绑定重写镜像页面中的图片引用：单独槽位优先于品牌聚合槽位。
func applyMirrorImageSlots(body string, bindings map[string]string, logoKeys map[string]bool) string {
	if len(bindings) == 0 {
		return body
	}
	logoURL := strings.TrimSpace(bindings[BrandSlotLogo])
	faviconURL := strings.TrimSpace(bindings[BrandSlotFavicon])
	if !isStaticSlotURL(logoURL) {
		logoURL = ""
	}
	if !isStaticSlotURL(faviconURL) {
		faviconURL = ""
	}
	hasImgBinding := logoURL != ""
	if !hasImgBinding {
		for key, value := range bindings {
			if isStaticSlotURL(key) && isStaticSlotURL(value) {
				hasImgBinding = true
				break
			}
		}
	}
	if hasImgBinding {
		body = regexpImgTag.ReplaceAllStringFunc(body, func(tag string) string {
			key := imgSlotKey(tag)
			if key == "" {
				return tag
			}
			if value, ok := bindings[key]; ok && isStaticSlotURL(value) {
				return rewriteImgTagSource(tag, value)
			}
			if logoURL != "" && logoKeys[key] {
				return rewriteImgTagSource(tag, logoURL)
			}
			return tag
		})
	}
	body = regexpCSSURL.ReplaceAllStringFunc(body, func(match string) string {
		parts := regexpCSSURL.FindStringSubmatch(match)
		if len(parts) != 2 {
			return match
		}
		value, ok := bindings[parts[1]]
		if !ok || !isStaticSlotURL(value) {
			return match
		}
		return strings.Replace(match, parts[1], value, 1)
	})
	if faviconURL != "" {
		body = regexpIconLinkTag.ReplaceAllStringFunc(body, func(tag string) string {
			return regexpLinkHrefAny.ReplaceAllStringFunc(tag, func(match string) string {
				parts := regexpLinkHrefAny.FindStringSubmatch(match)
				return parts[1] + html.EscapeString(faviconURL) + parts[3]
			})
		})
	}
	return body
}
