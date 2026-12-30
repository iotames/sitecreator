package factory

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/discovery"
)

func (m *Module) registerDiscoveryRoutes(reg module.Registrar) error {
	routes := []struct {
		pattern string
		perm    string
		handler http.Handler
	}{
		{"GET /api/sitecreator/projects/{project}/sources", PermissionRead, http.HandlerFunc(m.listSources)},
		{"POST /api/sitecreator/projects/{project}/sources", PermissionWrite, http.HandlerFunc(m.createSource)},
		{"GET /api/sitecreator/projects/{project}/sources/{sourceKey}", PermissionRead, http.HandlerFunc(m.getSource)},
	}
	for _, route := range routes {
		if err := reg.Handle(route.pattern, m.protected(route.perm, route.handler)); err != nil {
			return err
		}
	}
	return m.registerEvidenceRoutes(reg)
}

func (m *Module) sourceProject(w http.ResponseWriter, r *http.Request) (string, bool) {
	project := strings.TrimSpace(r.PathValue("project"))
	current, ok := m.currentProject()
	if !ok {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_PROJECT_UNAVAILABLE", "站点项目标识未配置")
		return "", false
	}
	if project == "" || project != current {
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_PROJECT_NOT_FOUND", "站点项目不存在")
		return "", false
	}
	return current, true
}

func (m *Module) listSources(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.sourceRepo == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_SOURCE_UNAVAILABLE", "来源登记仓储未就绪")
		return
	}
	items, err := m.sourceRepo.ListSources(r.Context(), project)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_SOURCE_STORAGE_FAILED", "读取来源登记失败")
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) getSource(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.sourceRepo == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_SOURCE_UNAVAILABLE", "来源登记仓储未就绪")
		return
	}
	sourceKey := strings.TrimSpace(r.PathValue("sourceKey"))
	if sourceKey == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "sourceKey 不能为空")
		return
	}
	item, err := m.sourceRepo.GetSource(r.Context(), project, sourceKey)
	if err != nil {
		writeSourceError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": item})
}

type createSourceRequest struct {
	SourceKey          string                       `json:"source_key"`
	SourceType         discovery.SourceType         `json:"source_type"`
	URI                string                       `json:"uri"`
	AuthorizationState discovery.AuthorizationState `json:"authorization_state"`
	CaptureMode        discovery.CaptureMode        `json:"capture_mode"`
	AllowedHosts       []string                     `json:"allowed_hosts"`
	Limits             discovery.Limits             `json:"limits"`
	Notes              string                       `json:"notes"`
}

func (m *Module) createSource(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.sourceRepo == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_SOURCE_UNAVAILABLE", "来源登记仓储未就绪")
		return
	}
	var request createSourceRequest
	if !decodeJSONBody(w, r, &request) {
		return
	}
	source, err := discovery.NormalizeSource(discovery.ReferenceSource{
		ProjectID:          project,
		SourceKey:          request.SourceKey,
		SourceType:         request.SourceType,
		URI:                request.URI,
		AuthorizationState: request.AuthorizationState,
		CaptureMode:        request.CaptureMode,
		AllowedHosts:       request.AllowedHosts,
		Limits:             request.Limits,
		Notes:              request.Notes,
	})
	if err != nil {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_SOURCE_INVALID", err.Error())
		return
	}
	source.ID, err = randomID("source")
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_SOURCE_ID_FAILED", "生成来源标识失败")
		return
	}
	now := time.Now().UTC()
	source.CreatedAt = now
	source.UpdatedAt = now
	if err := m.sourceRepo.CreateSource(r.Context(), source); err != nil {
		writeSourceError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.source.create", "reference_source", source.SourceKey, "登记参考来源", map[string]any{
		"source_type": source.SourceType,
		"uri":         source.URI,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": source})
}

func writeSourceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, discovery.ErrNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_SOURCE_NOT_FOUND", "来源登记不存在")
	case errors.Is(err, discovery.ErrConflict):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_SOURCE_EXISTS", "同名来源登记已存在")
	default:
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_SOURCE_STORAGE_FAILED", "来源登记存储失败")
	}
}
