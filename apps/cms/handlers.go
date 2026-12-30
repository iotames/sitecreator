package cms

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/apperror"
	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

type principalContextKey struct{}

func principalFromContext(ctx context.Context) *system.Principal {
	principal, _ := ctx.Value(principalContextKey{}).(*system.Principal)
	return principal
}

func unsafeMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

// protected 复用 EasyAdmin 持久化会话与权限；写操作额外验证同源请求标记，阻止跨站表单提交。
func (m *Module) protected(permission string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawCookie := ""
		if cookie, err := r.Cookie(auth.CookieName); err == nil {
			rawCookie = cookie.Value
		}
		principal, err := m.auth.Authenticate(r.Context(), rawCookie)
		if err != nil {
			httpapi.WriteAppError(w, r, err)
			return
		}
		if unsafeMethod(r.Method) {
			if strings.TrimSpace(r.Header.Get("X-Requested-With")) != "fetch" || !sameOrigin(r) {
				httpapi.WriteError(w, r, http.StatusForbidden, "AUTH_CSRF_INVALID", "请求来源校验失败，请刷新页面后重试")
				return
			}
		}
		if !auth.Has(principal.Perms, permission) {
			httpapi.WriteError(w, r, http.StatusForbidden, "AUTH_FORBIDDEN", "没有权限执行该操作")
			return
		}
		ctx := context.WithValue(r.Context(), principalContextKey{}, principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func sameOrigin(r *http.Request) bool {
	raw := strings.TrimSpace(r.Header.Get("Origin"))
	if raw == "" {
		raw = strings.TrimSpace(r.Header.Get("Referer"))
	}
	if raw == "" {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return strings.EqualFold(parsed.Scheme, scheme) && strings.EqualFold(parsed.Host, r.Host)
}

func (m *Module) projectFromQuery(r *http.Request) string {
	project := httpapi.Query(r, "project")
	if project == "" {
		return m.siteKeyValue()
	}
	return project
}

func (m *Module) routeFromQuery(r *http.Request) (string, error) {
	route := rendering.NormalizeRoute(httpapi.Query(r, "route"))
	if route == "" {
		return "", apperror.Validation(map[string][]string{"route": {"route 参数不能为空"}})
	}
	return route, nil
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func (m *Module) sitePayload(record cmsstore.SiteRecord) map[string]any {
	return map[string]any{
		"project_key":              record.ProjectKey,
		"name":                     record.Name,
		"version":                  record.Version,
		"page_count":               record.PageCount,
		"updated_at":               formatTime(record.UpdatedAt),
		"updated_by":               record.UpdatedBy,
		"document":                 m.applyLocalePolicy(record.Document),
		"preview_url":              m.publicURL(),
		"release_approval_enabled": m.releaseApprovalEnabled(),
		"enabled_locales":          m.allowedLocales(),
	}
}

func pagePayload(record cmsstore.PageRecord) map[string]any {
	return map[string]any{
		"project_key": record.ProjectKey,
		"route":       record.Route,
		"title":       record.Title,
		"template":    record.Template,
		"version":     record.Version,
		"updated_at":  formatTime(record.UpdatedAt),
		"updated_by":  record.UpdatedBy,
		"document":    record.Document,
	}
}

func (m *Module) writeCMSAppError(w http.ResponseWriter, r *http.Request, err error) {
	var validation *cmsstore.ValidationError
	if errors.As(err, &validation) {
		httpapi.WriteAppError(w, r, apperror.Validation(validation.Fields))
		return
	}
	if errors.Is(err, cmsstore.ErrNotFound) {
		httpapi.WriteAppError(w, r, apperror.NotFound("SITECREATOR_CMS_NOT_FOUND", "站点内容不存在或已被删除"))
		return
	}
	var conflict *cmsstore.ConflictError
	if errors.As(err, &conflict) {
		httpapi.WriteAppError(w, r, apperror.Conflict("SITECREATOR_CMS_VERSION_CONFLICT", "内容已被其他人更新，请刷新后再保存").
			WithDetails(map[string]any{"current_version": conflict.CurrentVersion}))
		return
	}
	if m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Error("CMS 请求处理失败", "error", err, "path", r.URL.Path)
	}
	httpapi.WriteAppError(w, r, apperror.Internal("站点内容处理失败"))
}

func (m *Module) handleListSites(w http.ResponseWriter, r *http.Request) {
	sites, err := m.store.ListSites(r.Context())
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(sites))
	for _, site := range sites {
		items = append(items, m.sitePayload(site))
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items, "preview_url": m.publicURL()})
}

func (m *Module) handleGetSite(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	site, err := m.store.GetSite(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, m.attachActiveRelease(r.Context(), m.sitePayload(site), projectKey))
}

type updateSiteRequest struct {
	BaseVersion int64                 `json:"base_version"`
	Document    rendering.SiteContent `json:"document"`
}

func (m *Module) handleUpdateSite(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	var request updateSiteRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	principal := principalFromContext(r.Context())
	site, err := m.store.UpdateSite(r.Context(), projectKey, request.BaseVersion, request.Document, principal.User.Username)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.site.update", "site", projectKey, "更新站点设置", map[string]any{"version": site.Version})
	httpapi.WriteOK(w, r, map[string]any{
		"item":            m.attachActiveRelease(r.Context(), m.sitePayload(site), projectKey),
		"preview_updated": previewUpdated,
	})
}

func (m *Module) handleListPages(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	pages, err := m.store.ListPages(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	articles := m.articleRoutes(r.Context(), projectKey)
	items := make([]map[string]any, 0, len(pages))
	for _, page := range pages {
		key := collectionKeyForRoute(page.Route, articles)
		items = append(items, map[string]any{
			"route": page.Route, "title": page.Title, "template": page.Template, "version": page.Version,
			"updated_at": page.UpdatedAt, "updated_by": page.UpdatedBy,
			"collection": key, "collection_label": collectionLabel(key),
		})
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) handleGetPage(w http.ResponseWriter, r *http.Request) {
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	page, err := m.store.GetPage(r.Context(), m.projectFromQuery(r), route)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, pagePayload(page))
}

type updatePageRequest struct {
	BaseVersion int64                 `json:"base_version"`
	Document    rendering.PageContent `json:"document"`
}

func (m *Module) handleUpdatePage(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	var request updatePageRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	if err := m.validatePageComposition(route, &request.Document); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	principal := principalFromContext(r.Context())
	page, err := m.store.UpdatePage(r.Context(), projectKey, route, request.BaseVersion, request.Document, principal.User.Username)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.page.update", "page", projectKey+":"+route, "更新页面内容", map[string]any{"version": page.Version, "route": route})
	httpapi.WriteOK(w, r, map[string]any{"item": pagePayload(page), "preview_updated": previewUpdated})
}

func (m *Module) handleListRevisions(w http.ResponseWriter, r *http.Request) {
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	items, err := m.store.ListPageRevisions(r.Context(), m.projectFromQuery(r), route, 50)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) handleGetRevision(w http.ResponseWriter, r *http.Request) {
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	version, err := strconv.ParseInt(strings.TrimSpace(httpapi.Query(r, "version")), 10, 64)
	if err != nil || version < 1 {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"version": {"version 必须为正整数"}}))
		return
	}
	revision, err := m.store.GetPageRevision(r.Context(), m.projectFromQuery(r), route, version)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{
		"version":    revision.Version,
		"document":   revision.Document,
		"created_at": formatTime(revision.CreatedAt),
		"created_by": revision.CreatedBy,
	})
}

type restoreRevisionRequest struct {
	BaseVersion     int64 `json:"base_version"`
	RevisionVersion int64 `json:"revision_version"`
}

func (m *Module) handleRestoreRevision(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	route, err := m.routeFromQuery(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	var request restoreRevisionRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	principal := principalFromContext(r.Context())
	page, err := m.store.RestorePageRevision(r.Context(), projectKey, route, request.BaseVersion, request.RevisionVersion, principal.User.Username)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.page.restore", "page", projectKey+":"+route,
		"恢复页面历史版本", map[string]any{"version": page.Version, "restored_from": request.RevisionVersion})
	httpapi.WriteOK(w, r, map[string]any{"item": pagePayload(page), "preview_updated": previewUpdated})
}
