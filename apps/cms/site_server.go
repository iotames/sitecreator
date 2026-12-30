package cms

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

type publicSiteServer struct {
	server *http.Server
}

func (m *Module) startPublicSite(ctx context.Context) error {
	listenAddr := m.siteListenValue()
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("cms: listen public site on %s: %w", listenAddr, err)
	}
	server := &http.Server{
		Handler:           &publicSiteHandler{module: m},
		ReadHeaderTimeout: 5 * time.Second,
	}
	m.siteServer = &publicSiteServer{server: server}
	go func() {
		serveErr := server.Serve(listener)
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) && m.logger != nil {
			m.logger.Error("公开站点服务异常退出", "error", serveErr, "addr", listenAddr)
		}
	}()
	if m.logger != nil {
		m.logger.Info("SiteCreator 仿站已启动", "addr", m.publicURL(), "project", m.siteKeyValue())
	}
	_ = ctx
	return nil
}

func (m *Module) stopPublicSite(ctx context.Context) error {
	if m.siteServer == nil || m.siteServer.server == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return m.siteServer.server.Shutdown(ctx)
}

type publicSiteHandler struct {
	module *Module
}

func (h *publicSiteHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/static/") {
		h.serveStatic(w, r)
		return
	}
	runtime, err := h.module.publicRuntime(r.Context())
	if err != nil {
		if h.module.logger != nil {
			h.module.logger.Error("加载公开站点渲染器失败", "error", err)
		}
		http.Error(w, "Site temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	resolved, err := runtime.resolver.Resolve(rendering.ResolveRequest{
		Host:        r.Host,
		Path:        r.URL.Path,
		Channel:     "web",
		Environment: runtime.environment,
	})
	if err != nil {
		if errors.Is(err, rendering.ErrRouteNotFound) {
			h.writeNotFound(w, r)
			return
		}
		if h.module.logger != nil {
			h.module.logger.Error("解析公开站点路由失败", "error", err, "path", r.URL.Path)
		}
		http.Error(w, "Site temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	renderRoute := rendering.RouteForLocale(resolved.Route, rendering.NormalizeLocaleCode(resolved.Locale), runtime.defaultLocale)
	var buffer bytes.Buffer
	if err := runtime.renderer.RenderRoute(&buffer, renderRoute); err != nil {
		if errors.Is(err, rendering.ErrRouteNotFound) {
			h.writeNotFound(w, r)
			return
		}
		if h.module.logger != nil {
			h.module.logger.Error("渲染公开站点页面失败", "error", err, "path", r.URL.Path)
		}
		http.Error(w, "Site rendering failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(buffer.Bytes())
}

func (h *publicSiteHandler) serveStatic(w http.ResponseWriter, r *http.Request) {
	relative := strings.TrimPrefix(r.URL.Path, "/static/")
	clean := strings.TrimPrefix(path.Clean("/"+relative), "/")
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		http.NotFound(w, r)
		return
	}
	root := filepath.Join(h.module.siteDirValue(), "static")
	if h.module.releaseApprovalEnabled() {
		release, err := h.module.store.ActiveRelease(r.Context(), h.module.siteKeyValue())
		if err == nil {
			dir, dirErr := h.module.releaseSnapshotDir(release.Digest)
			if dirErr != nil {
				http.Error(w, "Site temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			root = filepath.Join(dir, "static")
		} else if !errors.Is(err, cmsstore.ErrNotFound) {
			http.Error(w, "Site temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	target := filepath.Join(root, filepath.FromSlash(clean))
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
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (h *publicSiteHandler) writeNotFound(w http.ResponseWriter, r *http.Request) {
	title := html.EscapeString("Page not found · " + h.module.siteKeyValue())
	body := `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` +
		title + `</title></head><body><main style="max-width:720px;margin:12vh auto;padding:24px;font-family:system-ui,sans-serif"><p>404</p><h1>Page not found</h1><p>The requested page does not exist.</p><p><a href="/">Return to home</a></p></main></body></html>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
}
