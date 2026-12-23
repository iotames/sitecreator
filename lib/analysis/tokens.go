package analysis

import (
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/iotames/sitecreator/lib/capture"
)

var (
	cssVariablePattern = regexp.MustCompile(`--([A-Za-z0-9_-]+)\s*:\s*([^;{}]+)`)
	colorPattern       = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\([^)]{1,80}\)|hsla?\([^)]{1,80}\)`)
	fontPattern        = regexp.MustCompile(`font-family\s*:\s*([^;}{]+)`)
	mediaPattern       = regexp.MustCompile(`@media\s*([^{]+)\{`)
	breakpointPattern  = regexp.MustCompile(`(min-width|max-width)\s*:\s*([0-9.]+(?:px|em|rem))`)
)

type tokenCounter struct {
	counts map[string]int
	values map[string]string
	names  map[string]string
}

func newTokenCounter() *tokenCounter {
	return &tokenCounter{counts: make(map[string]int), values: make(map[string]string), names: make(map[string]string)}
}

func (c *tokenCounter) add(name, value string) {
	value = normalizeCSSValue(value)
	if value == "" || len([]rune(value)) > 180 {
		return
	}
	key := name + "\x00" + value
	c.counts[key]++
	c.names[key] = name
	c.values[key] = value
}

func (c *tokenCounter) sorted(limit int) []TokenValue {
	keys := make([]string, 0, len(c.counts))
	for key := range c.counts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		left, right := keys[i], keys[j]
		if c.counts[left] != c.counts[right] {
			return c.counts[left] > c.counts[right]
		}
		if c.values[left] != c.values[right] {
			return c.values[left] < c.values[right]
		}
		return c.names[left] < c.names[right]
	})
	if limit > 0 && len(keys) > limit {
		keys = keys[:limit]
	}
	out := make([]TokenValue, 0, len(keys))
	for _, key := range keys {
		out = append(out, TokenValue{Name: c.names[key], Value: c.values[key], Count: c.counts[key]})
	}
	return out
}

func normalizeCSSValue(value string) string {
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "!important"))
	return value
}

func extractDesignTokens(captureDir string, manifest capture.Manifest, inlineCSS []string) DesignTokens {
	variables := newTokenCounter()
	fonts := newTokenCounter()
	colors := newTokenCounter()
	breakpoints := newTokenCounter()

	for _, css := range inlineCSS {
		scanCSSTokens(css, variables, fonts, colors, breakpoints)
	}
	for _, asset := range manifest.Assets {
		if asset.Error != "" || asset.LocalPath == "" {
			continue
		}
		kind := strings.ToLower(asset.Kind)
		contentType := strings.ToLower(asset.ContentType)
		if kind != "stylesheet" && kind != "css" && !strings.Contains(contentType, "text/css") {
			continue
		}
		localFile, err := safeCapturePath(captureDir, asset.LocalPath)
		if err != nil {
			continue
		}
		body, err := os.ReadFile(localFile)
		if err != nil {
			continue
		}
		scanCSSTokens(string(body), variables, fonts, colors, breakpoints)
	}

	var fontAssets []FontAsset
	for _, asset := range manifest.Assets {
		if asset.Error != "" || asset.LocalPath == "" || strings.ToLower(asset.Kind) != "font" {
			continue
		}
		fontAssets = append(fontAssets, FontAsset{URL: asset.URL, LocalPath: asset.LocalPath, Size: asset.Size})
	}
	return DesignTokens{
		CSSVariables: variables.sorted(150),
		FontFamilies: fonts.sorted(30),
		Colors:       colors.sorted(60),
		Breakpoints:  breakpoints.sorted(20),
		Fonts:        fontAssets,
	}
}

func scanCSSTokens(text string, variables, fonts, colors, breakpoints *tokenCounter) {
	for _, match := range cssVariablePattern.FindAllStringSubmatch(text, -1) {
		variables.add("--"+strings.ToLower(match[1]), match[2])
	}
	for _, match := range colorPattern.FindAllString(text, -1) {
		value := strings.ToLower(normalizeCSSValue(match))
		if isHexColor(value) {
			colors.add("", value)
		} else if strings.HasPrefix(value, "rgb") || strings.HasPrefix(value, "hsl") {
			colors.add("", value)
		}
	}
	for _, match := range fontPattern.FindAllStringSubmatch(text, -1) {
		value := normalizeCSSValue(match[1])
		if value == "" || strings.HasPrefix(strings.ToLower(value), "var(") {
			continue
		}
		fonts.add("", value)
	}
	for _, match := range mediaPattern.FindAllStringSubmatch(text, -1) {
		condition := normalizeCSSValue(match[1])
		for _, size := range breakpointPattern.FindAllStringSubmatch(condition, -1) {
			breakpoints.add(strings.ToLower(size[1]), strings.ToLower(size[2]))
		}
	}
}

func isHexColor(value string) bool {
	if !strings.HasPrefix(value, "#") {
		return false
	}
	switch len(value) - 1 {
	case 3, 4, 6, 8:
		for _, r := range value[1:] {
			if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
				return false
			}
		}
		return true
	default:
		return false
	}
}
