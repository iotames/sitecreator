package capture

import (
	"bytes"
	"net/url"
	"path"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var (
	cssURLPattern    = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)\s]+))\s*\)`)
	cssImportPattern = regexp.MustCompile(`(?i)@import\s+(?:url\(\s*)?(?:"([^"]+)"|'([^']+)'|([^)\s;]+))`)
)

var nonPageExtensions = map[string]bool{
	".css": true, ".js": true, ".mjs": true, ".map": true,
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".svg": true,
	".ico": true, ".avif": true, ".bmp": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".mp4": true, ".webm": true, ".mp3": true, ".wav": true,
	".pdf": true, ".zip": true, ".rar": true, ".7z": true,
	".xml": true, ".json": true, ".txt": true, ".rss": true,
	".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true,
}

func normalizeURL(base *url.URL, raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return "", false
	}
	lower := strings.ToLower(raw)
	for _, prefix := range []string{"javascript:", "mailto:", "tel:", "data:", "blob:", "about:"} {
		if strings.HasPrefix(lower, prefix) {
			return "", false
		}
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	abs := base.ResolveReference(ref)
	if abs.Scheme != "http" && abs.Scheme != "https" {
		return "", false
	}
	abs.Scheme = strings.ToLower(abs.Scheme)
	abs.Host = strings.ToLower(abs.Host)
	if abs.Path == "" {
		abs.Path = "/"
	}
	abs.Fragment = ""
	return abs.String(), true
}

func isPageCandidate(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	ext := strings.ToLower(path.Ext(parsed.Path))
	if ext == "" {
		return true
	}
	return !nonPageExtensions[ext]
}

func kindFromURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "other"
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".css":
		return "stylesheet"
	case ".js", ".mjs":
		return "script"
	case ".ico":
		return "icon"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".avif", ".bmp":
		return "image"
	case ".woff", ".woff2", ".ttf", ".otf", ".eot":
		return "font"
	default:
		return "other"
	}
}

func assetDirKind(kind string) string {
	switch kind {
	case "stylesheet":
		return "css"
	case "script":
		return "js"
	case "image":
		return "images"
	case "icon":
		return "icons"
	case "font":
		return "fonts"
	default:
		return "other"
	}
}

func parseHTML(base *url.URL, body []byte) (title string, links []string, refs []ResourceRef) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", nil, nil
	}
	seenLinks := make(map[string]bool)
	seenRefs := make(map[string]bool)
	addLink := func(raw string) {
		if abs, ok := normalizeURL(base, raw); ok && !seenLinks[abs] {
			seenLinks[abs] = true
			links = append(links, abs)
		}
	}
	addRef := func(raw, kind, source string) {
		abs, ok := normalizeURL(base, raw)
		if !ok {
			return
		}
		key := abs + "\x00" + kind
		if seenRefs[key] {
			return
		}
		seenRefs[key] = true
		refs = append(refs, ResourceRef{URL: abs, Kind: kind, Source: source})
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "title":
				title = strings.TrimSpace(textContent(n))
			case "a":
				if href := attrValue(n, "href"); href != "" {
					addLink(href)
				}
			case "link":
				if href := attrValue(n, "href"); href != "" {
					rel := strings.ToLower(attrValue(n, "rel"))
					switch {
					case strings.Contains(rel, "stylesheet"):
						addRef(href, "stylesheet", "link[rel=stylesheet]")
					case strings.Contains(rel, "icon"):
						addRef(href, "icon", "link[rel=icon]")
					case strings.Contains(rel, "preload"):
						if kind := preloadKind(attrValue(n, "as")); kind != "" {
							addRef(href, kind, "link[rel=preload]")
						}
					}
				}
			case "script":
				if src := attrValue(n, "src"); src != "" {
					addRef(src, "script", "script[src]")
				}
			case "img":
				if src := attrValue(n, "src"); src != "" {
					addRef(src, "image", "img[src]")
				}
				for _, candidate := range parseSrcset(attrValue(n, "srcset")) {
					addRef(candidate, "image", "img[srcset]")
				}
			case "source":
				if src := attrValue(n, "src"); src != "" {
					addRef(src, "other", "source[src]")
				}
				for _, candidate := range parseSrcset(attrValue(n, "srcset")) {
					addRef(candidate, "image", "source[srcset]")
				}
			case "video":
				if poster := attrValue(n, "poster"); poster != "" {
					addRef(poster, "image", "video[poster]")
				}
			case "style":
				for _, ref := range parseCSSRefs(base, textContent(n)) {
					addRef(ref.URL, ref.Kind, "inline-style")
				}
			}
			if style := attrValue(n, "style"); style != "" {
				for _, ref := range parseCSSRefs(base, style) {
					addRef(ref.URL, ref.Kind, "style-attr")
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	return title, links, refs
}

// parseCSSRefs 解析 CSS 中的 @import 与 url() 引用，返回解析为绝对地址的资源列表。
func parseCSSRefs(base *url.URL, css string) []ResourceRef {
	seen := make(map[string]bool)
	var refs []ResourceRef
	add := func(raw, kind string) {
		raw = strings.TrimSpace(raw)
		if raw == "" || strings.HasPrefix(raw, "#") || strings.HasPrefix(strings.ToLower(raw), "data:") {
			return
		}
		abs, ok := normalizeURL(base, raw)
		if !ok || seen[abs] {
			return
		}
		seen[abs] = true
		if kind == "" {
			kind = kindFromURL(abs)
		}
		refs = append(refs, ResourceRef{URL: abs, Kind: kind})
	}
	for _, match := range cssImportPattern.FindAllStringSubmatch(css, -1) {
		add(firstNonEmpty(match[1:]), "stylesheet")
	}
	for _, match := range cssURLPattern.FindAllStringSubmatch(css, -1) {
		add(firstNonEmpty(match[1:]), "")
	}
	return refs
}

func firstNonEmpty(values []string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func parseSrcset(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var out []string
	for _, candidate := range strings.Split(value, ",") {
		fields := strings.Fields(candidate)
		if len(fields) > 0 {
			out = append(out, fields[0])
		}
	}
	return out
}

func preloadKind(as string) string {
	switch strings.ToLower(strings.TrimSpace(as)) {
	case "style":
		return "stylesheet"
	case "script":
		return "script"
	case "font":
		return "font"
	case "image":
		return "image"
	default:
		return ""
	}
}

func textContent(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	var b strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		b.WriteString(textContent(child))
	}
	return b.String()
}

func attrValue(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, key) {
			return strings.TrimSpace(attr.Val)
		}
	}
	return ""
}
