package rendering

import (
	"fmt"
	"html"
	"io"
	"strings"
)

const compositionPageCSS = `
:root{--sc-color-1:#1f2937;--sc-color-2:#2563eb;--sc-font-1:system-ui,-apple-system,"Segoe UI",sans-serif;--sc-space-1:8px;--sc-space-2:16px;--sc-space-3:32px;--sc-space-4:64px;--sc-radius:14px;--sc-max:1180px}
*{box-sizing:border-box}html{font-family:var(--sc-font-1);color:var(--sc-color-1);background:#fff;line-height:1.65}body{margin:0}
.sc-skip-link{position:absolute;left:-9999px;top:0;background:#111;color:#fff;padding:8px 12px;z-index:20}.sc-skip-link:focus{left:12px;top:12px}
.sc-shell{width:min(var(--sc-max),calc(100% - 32px));margin-inline:auto}
.sc-site-header{border-bottom:1px solid rgba(15,23,42,.1);background:#fff}.sc-site-header-inner{display:flex;align-items:center;gap:20px;min-height:68px;flex-wrap:wrap}
.sc-site-brand{font-weight:700;font-size:1.1rem;text-decoration:none;color:inherit}.sc-site-nav{display:flex;align-items:center;gap:16px;flex:1;flex-wrap:wrap}.sc-site-nav a{text-decoration:none;color:inherit}.sc-site-nav a:hover{text-decoration:underline}
.sc-site-footer{border-top:1px solid rgba(15,23,42,.1);padding:32px 0;color:#475569}.sc-footer-columns{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:24px}.sc-footer-column h3{font-size:.95rem;margin:0 0 8px}.sc-footer-column p{margin:4px 0}.sc-footer-column a{display:block;color:inherit;margin:4px 0}
main{display:block}.sc-component{display:block;padding:var(--sc-space-3) 0}.sc-component+.sc-component{border-top:1px solid rgba(15,23,42,.06)}
.sc-heading{margin:0 0 var(--sc-space-2);line-height:1.2;text-wrap:balance}.sc-heading.is-center{text-align:center}.sc-heading.is-right{text-align:right}.sc-heading.is-muted{color:#64748b}.sc-heading.is-inverse{color:#fff}
.sc-paragraph{margin:0 0 var(--sc-space-2);max-width:70ch}.sc-paragraph.is-lead{font-size:1.15rem}.sc-paragraph.is-center{text-align:center;margin-inline:auto}.sc-paragraph.is-right{text-align:right;margin-left:auto}.sc-paragraph.is-muted{color:#64748b}.sc-paragraph.is-inverse{color:#e2e8f0}
.sc-button{display:inline-flex;align-items:center;justify-content:center;padding:10px 18px;border-radius:999px;text-decoration:none;font-weight:600;border:1px solid transparent}.sc-button:focus-visible,a:focus-visible{outline:3px solid #93c5fd;outline-offset:2px}.sc-button-primary{background:var(--sc-color-2,#2563eb);color:#fff}.sc-button-secondary{border-color:currentColor;color:inherit}.sc-button-link{padding:0;color:var(--sc-color-2,#2563eb);text-decoration:underline}
.sc-image{margin:0;display:grid;gap:8px}.sc-image img{display:block;width:100%;height:auto;border-radius:var(--sc-radius)}.sc-image-16x9 img{aspect-ratio:16/9;object-fit:cover}.sc-image-4x3 img{aspect-ratio:4/3;object-fit:cover}.sc-image-1x1 img{aspect-ratio:1/1;object-fit:cover}.sc-image figcaption{color:#64748b;font-size:.9rem}
.sc-cards{display:grid;gap:20px;padding:8px 0}.sc-cards-1{grid-template-columns:1fr}.sc-cards-2{grid-template-columns:repeat(2,minmax(0,1fr))}.sc-cards-3{grid-template-columns:repeat(3,minmax(0,1fr))}.sc-cards-heading{grid-column:1/-1;margin:0}.sc-card{border:1px solid rgba(15,23,42,.12);border-radius:var(--sc-radius);padding:20px;background:#fff}.sc-card img{width:100%;height:auto;border-radius:calc(var(--sc-radius) - 4px);margin-bottom:12px}.sc-card h3{margin:0 0 8px}.sc-card p{margin:0 0 12px;color:#475569}.sc-card-link{color:var(--sc-color-2,#2563eb);font-weight:600}
.sc-hero{padding:clamp(48px,8vw,112px) 0;border-radius:var(--sc-radius);margin:24px 0;padding-inline:clamp(20px,5vw,64px)}.sc-hero-light{background:#f8fafc;color:#0f172a}.sc-hero-dark{background:#0f172a;color:#f8fafc}.sc-hero-accent{background:color-mix(in srgb,var(--sc-color-2,#2563eb) 12%,#fff);color:#0f172a}.sc-hero.is-center{text-align:center}.sc-hero-heading{font-size:clamp(2rem,5vw,4rem);line-height:1.08;margin:8px auto 16px;max-width:18ch}.sc-hero-subheading{font-size:clamp(1.05rem,2vw,1.3rem);max-width:62ch;margin:0 auto 24px}.sc-eyebrow{text-transform:uppercase;letter-spacing:.12em;font-size:.78rem;font-weight:700;margin:0}.sc-hero .sc-slot{display:flex;gap:12px;flex-wrap:wrap;margin-top:20px}.sc-hero.is-center .sc-slot{justify-content:center}.sc-hero .sc-component{padding:0;border:0}
.sc-layout{padding:24px;border-radius:var(--sc-radius);margin:12px 0}.sc-layout-narrow{max-width:760px;margin-inline:auto}.sc-layout-wide{max-width:100%}.sc-layout-full{margin-inline:calc(50% - 50vw);border-radius:0;padding-inline:max(24px,calc((100vw - var(--sc-max))/2))}.sc-tone-default{background:transparent}.sc-tone-muted{background:#f1f5f9}.sc-tone-accent{background:color-mix(in srgb,var(--sc-color-2,#2563eb) 10%,#fff)}.sc-layout>.sc-component{padding:16px 0;border:0}
.sc-footer{display:flex;gap:16px;justify-content:space-between;flex-wrap:wrap;padding:16px 0}.sc-footer-links{display:flex;gap:14px;flex-wrap:wrap}.sc-footer a{color:var(--sc-color-2,#2563eb)}
@media(max-width:820px){.sc-cards-2,.sc-cards-3{grid-template-columns:1fr}.sc-site-header-inner{align-items:flex-start;padding:12px 0}.sc-component{padding:24px 0}.sc-layout{padding:18px}}
`

// renderCompositionRoute 用共享组件渲染器和站点级框架输出完整 HTML 页面。
func (r *Renderer) renderCompositionRoute(w io.Writer, page PageContent, localized PageContent, site SiteContent, locale string) error {
	if r.components == nil {
		return fmt.Errorf("component registry is not configured")
	}
	composition, err := r.components.RenderComposition(*page.Composition)
	if err != nil {
		return err
	}
	meta := BuildSEOMetadata(site, localized, locale, "")
	title := strings.TrimSpace(localized.Title)
	if title == "" {
		title = strings.TrimSpace(site.Name)
	}
	lang := NormalizeLocaleCode(locale)
	if lang == "" {
		lang = site.DefaultLocale
	}
	var builder strings.Builder
	builder.WriteString(`<!doctype html><html lang="` + html.EscapeString(lang) + `"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`)
	builder.WriteString(`<title>` + html.EscapeString(title) + `</title>`)
	builder.WriteString(meta.HeadTags())
	if css := DesignTokenCSS(site.DesignTokens); css != "" {
		builder.WriteString(`<style id="sitecreator-design-tokens">` + css + `</style>`)
	}
	builder.WriteString(`<style id="sitecreator-composition">` + compositionPageCSS + `</style></head><body>`)
	builder.WriteString(`<a class="sc-skip-link" href="#main-content">` + html.EscapeString(uiText(locale, "skip_content")) + `</a>`)
	builder.WriteString(`<header class="sc-site-header" role="banner"><div class="sc-shell sc-site-header-inner"><a class="sc-site-brand" href="` + html.EscapeString(RouteForLocale("/", locale, site.DefaultLocale)) + `">` + html.EscapeString(site.Name) + `</a><nav class="sc-site-nav" aria-label="Navigation">`)
	for _, item := range site.Navigation {
		if item.Region != "" && item.Region != "header" {
			continue
		}
		text := strings.TrimSpace(item.Text)
		if text == "" {
			continue
		}
		href := safeHref(LocalizeURL(item.URL, locale, site.DefaultLocale))
		builder.WriteString(`<a href="` + html.EscapeString(href) + `">` + html.EscapeString(text) + `</a>`)
	}
	builder.WriteString(`</nav>` + localeSwitcherHTML(page.Route, locale, site) + `</div></header>`)
	builder.WriteString(`<main id="main-content" class="sc-shell" data-page="` + html.EscapeString(page.Composition.PageKey) + `">`)
	builder.WriteString(composition)
	builder.WriteString(`</main>`)
	renderCompositionSiteFooter(&builder, site, locale)
	builder.WriteString(`</body></html>`)
	_, err = io.WriteString(w, builder.String())
	return err
}

func renderCompositionSiteFooter(builder *strings.Builder, site SiteContent, locale string) {
	builder.WriteString(`<footer class="sc-site-footer" role="contentinfo"><div class="sc-shell">`)
	if len(site.Footer) > 0 {
		builder.WriteString(`<div class="sc-footer-columns">`)
		for _, column := range site.Footer {
			builder.WriteString(`<div class="sc-footer-column"><h3>` + html.EscapeString(column.Title) + `</h3>`)
			for _, line := range column.Text {
				builder.WriteString(`<p>` + html.EscapeString(line) + `</p>`)
			}
			for _, link := range column.Links {
				builder.WriteString(`<a href="` + html.EscapeString(safeHref(LocalizeURL(link.URL, locale, site.DefaultLocale))) + `">` + html.EscapeString(link.Text) + `</a>`)
			}
			builder.WriteString(`</div>`)
		}
		builder.WriteString(`</div>`)
	} else {
		builder.WriteString(`<p>` + html.EscapeString(site.Name) + `</p>`)
	}
	builder.WriteString(`</div></footer>`)
}
