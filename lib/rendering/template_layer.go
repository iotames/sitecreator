package rendering

import (
	"regexp"
	"sort"
	"strings"
)

var (
	templateAnchorExpr = regexp.MustCompile(`^[0-9a-f]{6,16}$`)
	templateDigestExpr = regexp.MustCompile(`^[0-9a-f]{10}$`)
)

type byteRange struct {
	start int
	end   int
}

func templateGroupFor(groups []TemplateGroup, collection string) *TemplateGroup {
	collection = strings.TrimSpace(collection)
	if collection == "" {
		return nil
	}
	for index := range groups {
		if strings.TrimSpace(groups[index].Collection) == collection {
			return &groups[index]
		}
	}
	return nil
}

// applyTemplateBlocks 按模板组配置移除停用区块的原始 HTML 区间；不修改模板文件，恢复配置即可还原。
func applyTemplateBlocks(body string, groups []TemplateGroup, collection string) string {
	group := templateGroupFor(groups, collection)
	if group == nil {
		return body
	}
	ranges := make([]byteRange, 0, len(group.Blocks)*2)
	for _, block := range group.Blocks {
		if !block.Disabled {
			continue
		}
		for _, anchor := range block.Anchors {
			start, end, ok := findElementRangeByID(body, strings.TrimSpace(anchor))
			if ok {
				ranges = append(ranges, byteRange{start: start, end: end})
			}
		}
	}
	if len(ranges) == 0 {
		return body
	}
	sort.SliceStable(ranges, func(left, right int) bool {
		if ranges[left].start == ranges[right].start {
			return ranges[left].end > ranges[right].end
		}
		return ranges[left].start < ranges[right].start
	})
	var builder strings.Builder
	builder.Grow(len(body))
	last := 0
	for _, current := range ranges {
		if current.end <= last {
			continue
		}
		if current.start < last {
			last = current.end
			continue
		}
		builder.WriteString(body[last:current.start])
		last = current.end
	}
	builder.WriteString(body[last:])
	return builder.String()
}

func findElementRangeByID(body, id string) (int, int, bool) {
	if !templateAnchorExpr.MatchString(id) {
		return 0, 0, false
	}
	openExpr := regexp.MustCompile(`(?is)<([a-z][a-z0-9:-]*)\b[^>]*\bdata-id="` + regexp.QuoteMeta(id) + `"[^>]*>`)
	loc := openExpr.FindStringSubmatchIndex(body)
	if loc == nil {
		return 0, 0, false
	}
	tag := strings.ToLower(body[loc[2]:loc[3]])
	openTag := body[loc[0]:loc[1]]
	if strings.HasSuffix(strings.TrimSpace(openTag), "/>") {
		return loc[0], loc[1], true
	}
	end, ok := matchingElementEnd(body, loc[1], tag)
	if !ok {
		return 0, 0, false
	}
	return loc[0], end, true
}

func matchingElementEnd(body string, from int, tag string) (int, bool) {
	expr := regexp.MustCompile(`(?is)<(/?)` + regexp.QuoteMeta(tag) + `\b[^>]*>`)
	depth := 1
	rest := body[from:]
	for _, loc := range expr.FindAllStringIndex(rest, -1) {
		token := rest[loc[0]:loc[1]]
		if strings.HasSuffix(strings.TrimSpace(token), "/>") {
			continue
		}
		if strings.HasPrefix(token, "</") {
			depth--
			if depth == 0 {
				return from + loc[1], true
			}
			continue
		}
		depth++
	}
	return 0, false
}

func mirrorTextDigest(key string) string {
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

func mirrorTextOverridden(block TextBlock) bool {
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

func resolveTextBlockValue(block TextBlock, locale, defaultLocale string) string {
	locale = NormalizeLocaleCode(locale)
	defaultLocale = NormalizeLocaleCode(defaultLocale)
	if locale != "" && locale != defaultLocale {
		if translated, ok := block.Translations[locale]; ok && strings.TrimSpace(translated) != "" {
			return translated
		}
	}
	return block.Value
}

// resolveMirrorValues 按“站点全局 < 模板共享 < 页面覆盖”的优先级计算页面文本块最终值。
func resolveMirrorValues(site SiteContent, page PageContent, locale, defaultLocale string) map[string]string {
	values := ResolveMirrorBlocks(site.MirrorBlocks, locale, defaultLocale)
	group := templateGroupFor(site.TemplateGroups, page.Collection)
	shared := make(map[string]TextBlock)
	if group != nil {
		for _, block := range group.TextBlocks {
			if key := strings.TrimSpace(block.Key); key != "" {
				shared[key] = block
			}
		}
	}
	if page.Mirror == nil {
		return values
	}
	for _, block := range page.Mirror.TextBlocks {
		if len(shared) > 0 && !mirrorTextOverridden(block) {
			if templateBlock, ok := shared[mirrorTextDigest(block.Key)]; ok {
				values[block.Key] = resolveTextBlockValue(templateBlock, locale, defaultLocale)
				continue
			}
		}
		values[block.Key] = resolveTextBlockValue(block, locale, defaultLocale)
	}
	return values
}
