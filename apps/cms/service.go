package cms

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/iotames/easyadmin/infra/audit"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

func (m *Module) prepare(ctx context.Context) error {
	siteDir := m.siteDirValue()
	if _, err := os.Stat(filepath.Join(siteDir, "runtime-manifest.json")); err != nil {
		return fmt.Errorf("cms: 站点目录 %q 尚未生成，请先运行 sitecreator generate: %w", siteDir, err)
	}
	site, pages, err := rendering.LoadContent(siteDir)
	if err != nil {
		return fmt.Errorf("cms: 读取站点初始内容: %w", err)
	}
	created, err := m.store.Seed(ctx, m.siteKeyValue(), site, pages, "seed")
	if err != nil {
		return fmt.Errorf("cms: 灌入站点初始内容: %w", err)
	}
	if m.logger != nil {
		m.logger.Info("SiteCreator CMS 已准备站点内容", "project", m.siteKeyValue(), "seeded", created, "pages", len(pages))
	}
	if _, err := m.refreshPreviewFiles(ctx, m.siteKeyValue()); err != nil && m.logger != nil {
		m.logger.Warn("同步站点静态预览失败，但动态站点仍可使用", "error", err)
	}
	return nil
}

// refreshPreviewFiles 将数据库内容写回站点文件并重建静态预览；失败不改变已提交的数据库版本。
func (m *Module) refreshPreviewFiles(ctx context.Context, projectKey string) (bool, error) {
	m.previewMu.Lock()
	defer m.previewMu.Unlock()
	site, err := m.store.GetSite(ctx, projectKey)
	if err != nil {
		return false, err
	}
	pages, err := m.store.AllPages(ctx, projectKey)
	if err != nil {
		return false, err
	}
	m.annotateCollections(ctx, projectKey, pages)
	siteDir := m.siteDirValue()
	if err := rendering.ExportContent(siteDir, site.Document, pages); err != nil {
		return false, err
	}
	if err := rendering.RenderStatic(ctx, siteDir, filepath.Join(siteDir, "dist")); err != nil {
		return false, err
	}
	return true, nil
}

func (m *Module) rendererFor(ctx context.Context, projectKey string) (*rendering.Renderer, error) {
	site, err := m.store.GetSite(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	pages, err := m.store.AllPages(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	m.annotateCollections(ctx, projectKey, pages)
	summaries, err := m.store.ListPages(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	signature, err := m.rendererSignature(projectKey, site.Version, summaries)
	if err != nil {
		return nil, err
	}
	m.renderMu.RLock()
	if m.renderer != nil && m.renderSignature == signature {
		renderer := m.renderer
		m.renderMu.RUnlock()
		return renderer, nil
	}
	m.renderMu.RUnlock()

	renderer, err := rendering.LoadWithContent(m.siteDirValue(), site.Document, pages)
	if err != nil {
		return nil, err
	}
	m.renderMu.Lock()
	m.renderer = renderer
	m.renderSignature = signature
	m.renderMu.Unlock()
	return renderer, nil
}

func (m *Module) rendererSignature(projectKey string, siteVersion int64, pages []cmsstore.PageSummary) (string, error) {
	manifest, err := rendering.LoadManifest(m.siteDirValue())
	if err != nil {
		return "", err
	}
	parts := []string{projectKey, fmt.Sprintf("site:%d", siteVersion)}
	for _, page := range pages {
		parts = append(parts, fmt.Sprintf("page:%s:%d", page.Route, page.Version))
	}
	templates := make([]string, 0, len(manifest.Templates)+len(manifest.Partials)+len(manifest.MirrorTemplates))
	for _, relative := range manifest.Templates {
		templates = append(templates, relative)
	}
	for _, relative := range manifest.MirrorTemplates {
		templates = append(templates, relative)
	}
	templates = append(templates, manifest.Partials...)
	sort.Strings(templates)
	for _, relative := range templates {
		info, err := os.Stat(filepath.Join(m.siteDirValue(), filepath.FromSlash(relative)))
		if err != nil {
			return "", err
		}
		parts = append(parts, fmt.Sprintf("tmpl:%s:%d:%d", relative, info.ModTime().UnixNano(), info.Size()))
	}
	return strings.Join(parts, "|"), nil
}

func (m *Module) publicURL() string {
	host, port, err := net.SplitHostPort(m.siteListenValue())
	if err != nil {
		return "http://" + m.siteListenValue() + "/"
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/"
}

func (m *Module) recordAudit(ctx context.Context, r *http.Request, action, targetType, targetID, summary string, detail map[string]any) {
	principal := principalFromContext(r.Context())
	if principal == nil || m.audit == nil {
		return
	}
	event := audit.Event{
		ActorID:    &principal.User.ID,
		ActorName:  principal.User.Username,
		Action:     action,
		Outcome:    audit.OutcomeSuccess,
		TargetType: targetType,
		TargetID:   targetID,
		Summary:    summary,
		IP:         requestIP(r),
		UserAgent:  r.UserAgent(),
		RequestID:  httpapi.RequestIDFrom(r),
	}
	if len(detail) > 0 {
		if encoded, err := json.Marshal(detail); err == nil {
			event.DetailJSON = string(encoded)
		}
	}
	if err := m.audit.Record(ctx, event); err != nil && m.logger != nil {
		m.logger.Warn("写入 CMS 审计记录失败", "error", err, "action", action)
	}
}

func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
