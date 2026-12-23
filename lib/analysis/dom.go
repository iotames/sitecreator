package analysis

import (
	"bytes"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

type pageContext struct {
	base       *url.URL
	assetIndex map[string]string
}

func parseHTML(body []byte) (*html.Node, error) {
	return html.Parse(bytes.NewReader(body))
}

func walk(n *html.Node, fn func(*html.Node)) {
	if n == nil {
		return
	}
	fn(n)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		walk(child, fn)
	}
}

func findFirst(n *html.Node, tag string) *html.Node {
	var found *html.Node
	walk(n, func(node *html.Node) {
		if found == nil && node.Type == html.ElementNode && node.Data == tag {
			found = node
		}
	})
	return found
}

func attrValue(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if strings.EqualFold(attr.Key, key) {
			return strings.TrimSpace(attr.Val)
		}
	}
	return ""
}

func hasAttr(n *html.Node, key string) bool {
	for _, attr := range n.Attr {
		if strings.EqualFold(attr.Key, key) {
			return true
		}
	}
	return false
}

func classList(n *html.Node) []string {
	raw := attrValue(n, "class")
	if raw == "" {
		return nil
	}
	return strings.Fields(raw)
}

func hasClassHint(n *html.Node, hints ...string) bool {
	for _, class := range classList(n) {
		lower := strings.ToLower(class)
		for _, hint := range hints {
			if strings.Contains(lower, hint) {
				return true
			}
		}
	}
	return false
}

func collapseSpace(value string) string {
	var b strings.Builder
	lastSpace := false
	for _, r := range value {
		if unicode.IsSpace(r) {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

func rawText(n *html.Node) string {
	var b strings.Builder
	var walkText func(*html.Node)
	walkText = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
			return
		}
		if node.Type == html.ElementNode {
			switch node.Data {
			case "script", "style", "noscript", "template", "svg":
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walkText(child)
		}
	}
	walkText(n)
	return b.String()
}

func nodeText(n *html.Node) string {
	return collapseSpace(rawText(n))
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func resolveURL(base *url.URL, raw string) (string, bool) {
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
	abs.Fragment = ""
	return abs.String(), true
}

func (c *pageContext) imageFor(n *html.Node) Image {
	raw := attrValue(n, "src")
	if raw == "" || strings.HasPrefix(strings.ToLower(raw), "data:") {
		raw = attrValue(n, "data-src")
	}
	abs, ok := resolveURL(c.base, raw)
	if !ok {
		return Image{}
	}
	lower := strings.ToLower(abs)
	if strings.Contains(lower, "spacer") || strings.Contains(lower, "blank.gif") || strings.Contains(lower, "pixel.gif") {
		return Image{}
	}
	if w := attrValue(n, "width"); w == "1" {
		if h := attrValue(n, "height"); h == "1" {
			return Image{}
		}
	}
	return Image{URL: abs, LocalPath: c.assetIndex[abs], Alt: truncate(attrValue(n, "alt"), 160)}
}

func isCTAElement(n *html.Node) bool {
	if n.Data == "button" {
		return true
	}
	if n.Data != "a" {
		return false
	}
	if hasAttr(n, "role") && strings.EqualFold(attrValue(n, "role"), "button") {
		return true
	}
	for _, class := range classList(n) {
		lower := strings.ToLower(class)
		if strings.Contains(lower, "btn") || strings.Contains(lower, "button") || strings.Contains(lower, "cta") {
			return true
		}
	}
	return false
}

func extractHeadings(doc *html.Node) []Heading {
	var headings []Heading
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || len(n.Data) != 2 || n.Data[0] != 'h' || n.Data[1] < '1' || n.Data[1] > '4' {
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

func extractLinks(doc *html.Node, ctx *pageContext) []Link {
	seen := make(map[string]bool)
	var links []Link
	total := 0
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "a" || total >= 250 {
			return
		}
		abs, ok := resolveURL(ctx.base, attrValue(n, "href"))
		if !ok {
			return
		}
		text := truncate(nodeText(n), 100)
		if text == "" {
			return
		}
		key := abs + "\x00" + text
		if seen[key] {
			return
		}
		seen[key] = true
		parsed, err := url.Parse(abs)
		links = append(links, Link{URL: abs, Text: text, Internal: err == nil && strings.EqualFold(parsed.Hostname(), ctx.base.Hostname())})
		total++
	})
	return links
}

func extractNav(doc *html.Node, ctx *pageContext) []NavItem {
	seen := make(map[string]bool)
	var items []NavItem
	var walkNav func(*html.Node, string)
	walkNav = func(n *html.Node, region string) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "header":
				if region == "" {
					region = "header"
				}
			case "footer":
				if region == "" {
					region = "footer"
				}
			case "nav":
				if region == "" {
					region = "header"
				}
			case "a":
				if region != "" {
					abs, ok := resolveURL(ctx.base, attrValue(n, "href"))
					if ok {
						parsed, err := url.Parse(abs)
						if err == nil && strings.EqualFold(parsed.Hostname(), ctx.base.Hostname()) {
							text := truncate(nodeText(n), 60)
							if text != "" && !seen[abs] && len(items) < 80 {
								seen[abs] = true
								items = append(items, NavItem{Text: text, URL: abs, Region: region, Internal: true})
							}
						}
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walkNav(child, region)
		}
	}
	walkNav(doc, "")
	return items
}

func extractImages(doc *html.Node, ctx *pageContext) []Image {
	seen := make(map[string]bool)
	var images []Image
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "img" || len(images) >= 60 {
			return
		}
		image := ctx.imageFor(n)
		if image.URL == "" || seen[image.URL] {
			return
		}
		seen[image.URL] = true
		images = append(images, image)
	})
	return images
}

func parseForm(n *html.Node, ctx *pageContext) Form {
	form := Form{Method: "GET"}
	if action, ok := resolveURL(ctx.base, attrValue(n, "action")); ok {
		form.Action = action
	}
	if method := strings.ToUpper(attrValue(n, "method")); method != "" {
		form.Method = method
	}
	labels := make(map[string]string)
	walk(n, func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "label" {
			labelFor := attrValue(node, "for")
			if text := nodeText(node); labelFor != "" && text != "" {
				labels[labelFor] = truncate(text, 80)
			}
		}
	})
	walk(n, func(node *html.Node) {
		if node.Type != html.ElementNode || len(form.Fields) >= 30 {
			return
		}
		fieldType := ""
		switch node.Data {
		case "input":
			fieldType = strings.ToLower(attrValue(node, "type"))
			if fieldType == "" {
				fieldType = "text"
			}
			switch fieldType {
			case "hidden", "submit", "button", "reset", "image":
				return
			}
		case "select":
			fieldType = "select"
		case "textarea":
			fieldType = "textarea"
		default:
			return
		}
		name := attrValue(node, "name")
		if name == "" {
			name = attrValue(node, "id")
		}
		if name == "" {
			return
		}
		label := labels[attrValue(node, "id")]
		if label == "" {
			for parent := node.Parent; parent != nil && parent != n; parent = parent.Parent {
				if parent.Type == html.ElementNode && parent.Data == "label" {
					label = truncate(nodeText(parent), 80)
					break
				}
			}
		}
		form.Fields = append(form.Fields, FormField{
			Name:        truncate(name, 80),
			Type:        fieldType,
			Label:       label,
			Placeholder: truncate(attrValue(node, "placeholder"), 80),
			Required:    hasAttr(node, "required") || strings.EqualFold(attrValue(node, "aria-required"), "true"),
		})
	})
	return form
}

func extractForms(doc *html.Node, ctx *pageContext) []Form {
	var forms []Form
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "form" && len(forms) < 6 {
			form := parseForm(n, ctx)
			if !isNoiseForm(form) {
				forms = append(forms, form)
			}
		}
	})
	return forms
}

func extractTables(n *html.Node) []Table {
	var tables []Table
	walk(n, func(tableNode *html.Node) {
		if len(tables) >= 4 || tableNode.Type != html.ElementNode || tableNode.Data != "table" {
			return
		}
		table := Table{}
		walk(tableNode, func(rowNode *html.Node) {
			if rowNode.Type != html.ElementNode || rowNode.Data != "tr" || len(table.Rows) >= 12 {
				return
			}
			var cells []string
			hasHeader := false
			for cell := rowNode.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.Type != html.ElementNode || (cell.Data != "th" && cell.Data != "td") {
					continue
				}
				if cell.Data == "th" {
					hasHeader = true
				}
				cells = append(cells, truncate(nodeText(cell), 160))
				if len(cells) >= 12 {
					break
				}
			}
			if len(cells) == 0 {
				return
			}
			if len(table.Headers) == 0 && len(table.Rows) == 0 && hasHeader && len(cells) >= 2 {
				table.Headers = cells
				return
			}
			table.Rows = append(table.Rows, cells)
		})
		if len(table.Rows) > 0 || len(table.Headers) > 0 {
			tables = append(tables, table)
		}
	})
	return tables
}

func extractFAQsLegacy(n *html.Node) []QA {
	var questions []string
	walk(n, func(node *html.Node) {
		if node.Type != html.ElementNode {
			return
		}
		if node.Data == "h3" || node.Data == "h4" || hasClassHint(node, "accordion-title", "toggle-title", "faq-question", "accordion-item-title") {
			if hasClassHint(node, "accordion-title", "toggle-title", "faq-question", "accordion-item-title") {
				// 跳过外层容器，仅取直接标题类节点。
				if node.Data != "div" && node.Data != "span" && node.Data != "a" && node.Data != "h3" && node.Data != "h4" {
					return
				}
			}
			if text := truncate(nodeText(node), 160); text != "" && len(questions) < 20 {
				questions = append(questions, text)
			}
		}
	})
	var faqs []QA
	for i, question := range questions {
		answer := ""
		if i+1 < len(questions) {
			answer = ""
		}
		faqs = append(faqs, QA{Question: question, Answer: answer})
	}
	return faqs
}

func excludeNode(n *html.Node, excludeChrome bool) bool {
	if n.Type != html.ElementNode {
		return false
	}
	switch n.Data {
	case "script", "style", "noscript", "template", "svg", "iframe":
		return true
	}
	if excludeChrome {
		switch n.Data {
		case "header", "footer", "nav", "aside":
			return true
		}
	}
	return false
}

type cardGroup struct {
	nodes []*html.Node
	cards []Card
	score int
}

func findBestCardGroup(root *html.Node, ctx *pageContext, excludeChrome bool) *cardGroup {
	var best *cardGroup
	var visit func(*html.Node)
	visit = func(parent *html.Node) {
		if parent.Type == html.ElementNode && !isChromeContainer(parent, excludeChrome) {
			best = considerCardChildren(parent, ctx, best)
		}
		for child := parent.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.ElementNode && !excludeNode(child, excludeChrome) {
				visit(child)
			}
		}
	}
	visit(root)
	return best
}

func isChromeContainer(n *html.Node, excludeChrome bool) bool {
	switch n.Data {
	case "nav", "header", "footer", "aside":
		return true
	case "ul", "ol":
		return !hasClassHint(n, "product", "card", "post", "grid", "list")
	}
	if hasClassHint(n, "breadcrumb", "pagination", "menu", "navbar", "cart", "social", "share", "filter", "tabs") {
		return true
	}
	return false
}

func considerCardChildren(parent *html.Node, ctx *pageContext, best *cardGroup) *cardGroup {
	byTag := make(map[string][]*html.Node)
	var order []string
	for child := parent.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || excludeNode(child, false) {
			continue
		}
		if _, ok := byTag[child.Data]; !ok {
			order = append(order, child.Data)
		}
		byTag[child.Data] = append(byTag[child.Data], child)
	}
	for _, tag := range order {
		nodes := byTag[tag]
		if len(nodes) < 2 || len(nodes) > 40 {
			continue
		}
		if !sharesCardClass(nodes) {
			continue
		}
		var cards []Card
		imageCount, linkCount, headingCount := 0, 0, 0
		for _, node := range nodes {
			card := extractCard(node, ctx)
			if card.Title == "" && card.Image == "" {
				continue
			}
			cards = append(cards, card)
			if card.Image != "" {
				imageCount++
			}
			if card.Link != "" {
				linkCount++
			}
			if card.Title != "" {
				headingCount++
			}
		}
		if len(cards) < 2 {
			continue
		}
		score := len(cards)*10 + imageCount*3 + linkCount*3 + headingCount*2
		if tag == "article" {
			score += 15
		}
		if hasClassHint(parent, "grid", "products", "cards", "posts", "loop") {
			score += 8
		}
		if best == nil || score > best.score {
			best = &cardGroup{nodes: nodes, cards: cards, score: score}
		}
	}
	return best
}

func sharesCardClass(nodes []*html.Node) bool {
	if len(nodes) == 0 {
		return false
	}
	counts := make(map[string]int)
	for _, node := range nodes {
		seen := make(map[string]bool)
		for _, class := range classList(node) {
			lower := strings.ToLower(class)
			if seen[lower] || isNoiseClass(lower) {
				continue
			}
			seen[lower] = true
			counts[lower]++
		}
	}
	threshold := (len(nodes) + 1) / 2
	for class, count := range counts {
		if count < threshold {
			continue
		}
		if strings.Contains(class, "card") || strings.Contains(class, "product") || strings.Contains(class, "item") ||
			strings.Contains(class, "post") || strings.Contains(class, "entry") || strings.Contains(class, "tile") ||
			strings.Contains(class, "loop") {
			return true
		}
	}
	return false
}

func isNoiseClass(class string) bool {
	for _, marker := range []string{"first", "last", "odd", "even", "active", "current", "selected", "elementor-element-", "post-", "product_cat-", "product_tag-", "status-", "type-", "instock", "outofstock", "lazyload", "wd-negative-gap"} {
		if strings.Contains(class, marker) {
			return true
		}
	}
	return false
}

func extractCard(node *html.Node, ctx *pageContext) Card {
	var card Card
	walk(node, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		switch n.Data {
		case "h2", "h3", "h4", "h5":
			if card.Title == "" {
				card.Title = truncate(nodeText(n), 140)
			}
		case "img":
			if card.Image == "" {
				image := ctx.imageFor(n)
				if image.URL != "" {
					card.Image = image.URL
					card.ImageLocal = image.LocalPath
				}
			}
		case "a":
			if card.Link == "" {
				if abs, ok := resolveURL(ctx.base, attrValue(n, "href")); ok {
					card.Link = abs
					if card.Title == "" {
						if text := truncate(nodeText(n), 100); text != "" && len([]rune(text)) <= 90 {
							card.Title = text
						}
					}
				}
			}
		case "p":
			if card.Text == "" {
				text := truncate(nodeText(n), 240)
				if text != "" && text != card.Title {
					card.Text = text
				}
			}
		case "dl":
			card.Meta = append(card.Meta, extractDL(n)...)
		}
	})
	if len(card.Meta) > 8 {
		card.Meta = card.Meta[:8]
	}
	return card
}

func extractDL(dl *html.Node) []MetaItem {
	var labels, values []string
	walk(dl, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		switch n.Data {
		case "dt":
			if text := truncate(nodeText(n), 60); text != "" {
				labels = append(labels, text)
			}
		case "dd":
			if text := truncate(nodeText(n), 120); text != "" {
				values = append(values, text)
			}
		}
	})
	var out []MetaItem
	for i := 0; i < len(labels) && i < len(values); i++ {
		out = append(out, MetaItem{Label: labels[i], Value: values[i]})
	}
	return out
}

func signatureForCard(n *html.Node) string {
	classes := classList(n)
	sort.Strings(classes)
	return n.Data + "|" + strings.Join(classes, ".")
}

func summarizeError(stage string, err error) string {
	return fmt.Sprintf("%s: %v", stage, err)
}
