package cms

import (
	"bytes"
	"errors"
	"html"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

const previewStaticPrefix = "/api/sitecreator/cms/preview/static/"

var regexpPreviewStaticURL = regexp.MustCompile(`(^|[^A-Za-z0-9:])/static/`)
var regexpPreviewScript = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)

// rewritePreviewStaticURLs 把预览 HTML/CSS 中的 /static/ 引用改写到同源只读代理。
func rewritePreviewStaticURLs(body string) string {
	return regexpPreviewStaticURL.ReplaceAllString(body, "${1}"+previewStaticPrefix)
}

// stripPreviewScripts 移除预览页中的脚本标签；预览通过沙箱与 CSP 禁止执行脚本，
// 提前剥离可避免浏览器因沙箱拦截脚本而输出无意义的控制台错误。
func stripPreviewScripts(body string) string {
	return regexpPreviewScript.ReplaceAllString(body, "")
}

// handlePreviewPage 返回带文本块定位注释的预览 HTML，与公开站点共用同一个渲染器。
func (m *Module) handlePreviewPage(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	route, err := m.routeFromQuery(r)
	if err != nil {
		writePreviewError(w, http.StatusBadRequest, "页面路由无效")
		return
	}
	site, err := m.store.GetSite(r.Context(), projectKey)
	if err != nil {
		m.writePreviewStoreError(w, r, err)
		return
	}
	siteDocument := m.applyLocalePolicy(site.Document)
	renderer, err := m.rendererFor(r.Context(), projectKey)
	if err != nil {
		if m.logger != nil {
			m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Error("加载预览渲染器失败", "error", err)
		}
		writePreviewError(w, http.StatusServiceUnavailable, "预览渲染器暂不可用")
		return
	}
	locale := previewLocale(r, siteDocument)
	previewRoute := rendering.RouteForLocale(route, locale, siteDocument.DefaultLocale)
	var buffer bytes.Buffer
	if err := renderer.RenderRouteWithOptions(&buffer, previewRoute, rendering.RouteRenderOptions{AnnotateTextBlocks: true}); err != nil {
		if errors.Is(err, rendering.ErrRouteNotFound) {
			writePreviewError(w, http.StatusNotFound, "未找到该页面路由")
			return
		}
		if m.logger != nil {
			m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Error("渲染预览页面失败", "error", err, "route", route, "locale", locale)
		}
		writePreviewError(w, http.StatusInternalServerError, "预览渲染失败")
		return
	}
	body := stripPreviewScripts(rewritePreviewStaticURLs(buffer.String()))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "script-src 'none'; object-src 'none'; base-uri 'none'; frame-ancestors 'self'")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, body)
}

func previewLocale(r *http.Request, site rendering.SiteContent) string {
	fallback := rendering.NormalizeLocaleCode(site.DefaultLocale)
	if fallback == "" {
		fallback = rendering.LocaleEnglish
	}
	requested := rendering.NormalizeLocaleCode(httpapi.Query(r, "locale"))
	if requested == "" || !rendering.SupportedLocale(requested) {
		return fallback
	}
	for _, item := range rendering.EnabledLocales(site) {
		if rendering.NormalizeLocaleCode(item.Code) == requested {
			return requested
		}
	}
	return fallback
}

func (m *Module) writePreviewStoreError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, cmsstore.ErrNotFound) {
		writePreviewError(w, http.StatusNotFound, "未找到该站点内容")
		return
	}
	if m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Error("读取预览内容失败", "error", err)
	}
	writePreviewError(w, http.StatusInternalServerError, "读取预览内容失败")
}

func writePreviewError(w http.ResponseWriter, status int, message string) {
	body := `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>预览不可用</title>` +
		`<style>body{margin:0;font-family:system-ui,sans-serif;background:#f6f7f9;color:#1f2937}main{max-width:560px;margin:14vh auto;padding:28px;background:#fff;border:1px solid #e5e7eb;border-radius:12px}` +
		`p{color:#6b7280;line-height:1.6}</style></head><body><main><h1>预览不可用</h1><p>` + html.EscapeString(message) + `</p></main></body></html>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// handlePreviewStatic 只读代理站点的静态资源，并把 CSS 内的 /static/ 引用改写到同一代理。
func (m *Module) handlePreviewStatic(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimPrefix(r.PathValue("path"), "/")
	clean := path.Clean("/" + raw)
	if clean == "/" || clean == "." {
		http.NotFound(w, r)
		return
	}
	root := filepath.Join(m.siteDirValue(), "static")
	target := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(target)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(strings.ToLower(target), ".css") {
		data, err := io.ReadAll(io.LimitReader(file, 8<<20))
		if err != nil {
			http.Error(w, "Static asset read failed", http.StatusInternalServerError)
			return
		}
		body := rewritePreviewStaticURLs(string(data))
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.WriteString(w, body)
		}
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}
