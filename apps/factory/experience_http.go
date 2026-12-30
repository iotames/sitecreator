package factory

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/experience"
)

func (m *Module) registerExperienceRoutes(reg module.Registrar) error {
	routes := []struct {
		pattern string
		perm    string
		handler http.Handler
	}{
		{"GET /api/sitecreator/projects/{project}/blueprints", PermissionRead, http.HandlerFunc(m.listBlueprints)},
		{"POST /api/sitecreator/projects/{project}/blueprints", PermissionWrite, http.HandlerFunc(m.createBlueprintCandidate)},
		{"GET /api/sitecreator/projects/{project}/blueprints/latest", PermissionRead, http.HandlerFunc(m.latestBlueprint)},
		{"GET /api/sitecreator/projects/{project}/blueprints/{version}", PermissionRead, http.HandlerFunc(m.getBlueprint)},
		{"GET /api/sitecreator/projects/{project}/blueprints/{version}/summary", PermissionRead, http.HandlerFunc(m.blueprintSummary)},
		{"GET /api/sitecreator/projects/{project}/blueprints/{version}/records", PermissionRead, http.HandlerFunc(m.blueprintRecords)},
		{"POST /api/sitecreator/projects/{project}/blueprints/{version}/reviews", PermissionWrite, http.HandlerFunc(m.reviewBlueprint)},
	}
	for _, route := range routes {
		if err := reg.Handle(route.pattern, m.protected(route.perm, route.handler)); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) blueprintUnavailable(w http.ResponseWriter, r *http.Request) bool {
	if m.blueprintRepo == nil || m.blueprintGovernance == nil || m.blueprintCatalog == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_BLUEPRINT_UNAVAILABLE", "Blueprint 服务未就绪")
		return true
	}
	return false
}

func (m *Module) blueprintExperience(w http.ResponseWriter, r *http.Request) (string, bool) {
	experienceKey := strings.TrimSpace(r.URL.Query().Get("experience"))
	if experienceKey == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "experience 查询参数不能为空")
		return "", false
	}
	return experienceKey, true
}

func (m *Module) blueprintVersion(w http.ResponseWriter, r *http.Request) (int, bool) {
	version, err := strconv.Atoi(strings.TrimSpace(r.PathValue("version")))
	if err != nil || version <= 0 {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "version 必须是正整数")
		return 0, false
	}
	return version, true
}

// blueprintActor 把 EasyAdmin 会话身份映射为治理 Actor；批准角色来自真实平台权限。
func (m *Module) blueprintActor(r *http.Request) experience.Actor {
	principal := principalFromContext(r.Context())
	if principal == nil || principal.User == nil {
		return experience.Actor{Kind: experience.ActorHuman}
	}
	roles := make([]string, 0, 1)
	if auth.Has(principal.Perms, PermissionBlueprintApprove) {
		roles = append(roles, experience.RoleBlueprintApprover)
	}
	return experience.Actor{ID: principal.User.Username, Kind: experience.ActorHuman, Roles: roles}
}

func writeBlueprintError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, experience.ErrBlueprintNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_BLUEPRINT_NOT_FOUND", "Blueprint 版本不存在")
	case errors.Is(err, experience.ErrBlueprintDuplicate):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_BLUEPRINT_DUPLICATE", "候选 Blueprint 与最新版本完全相同")
	case errors.Is(err, experience.ErrDigestMismatch):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_BLUEPRINT_DIGEST_MISMATCH", "审批 Digest 与候选版本不一致")
	case errors.Is(err, experience.ErrApprovalDenied):
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_BLUEPRINT_APPROVAL_DENIED", "没有批准 Blueprint 的权限")
	case errors.Is(err, experience.ErrDecisionInvalid):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_BLUEPRINT_DECISION_INVALID", err.Error())
	default:
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_BLUEPRINT_STORAGE_FAILED", "Blueprint 存储失败")
	}
}

type createBlueprintRequest struct {
	Blueprint   experience.Blueprint `json:"blueprint"`
	FromVersion int                  `json:"from_version"`
	Note        string               `json:"note"`
}

func (m *Module) createBlueprintCandidate(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.blueprintUnavailable(w, r) {
		return
	}
	var request createBlueprintRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	if strings.TrimSpace(request.Blueprint.ProjectKey) != project {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_BLUEPRINT_SCOPE_MISMATCH", "Blueprint project_key 必须与路径项目一致")
		return
	}
	if err := request.Blueprint.ValidateSchema(); err != nil {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_BLUEPRINT_INVALID", err.Error())
		return
	}
	if err := request.Blueprint.Validate(m.blueprintCatalog); err != nil {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_BLUEPRINT_INVALID", err.Error())
		return
	}
	version, err := m.blueprintRepo.CreateCandidate(r.Context(), experience.CandidateInput{
		Blueprint:   request.Blueprint,
		CreatedBy:   m.contentActor(r),
		FromVersion: request.FromVersion,
		Note:        request.Note,
	})
	if err != nil {
		writeBlueprintError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.blueprint.candidate.create", "blueprint_version", version.ExperienceKey, "创建 Blueprint 候选版本", map[string]any{
		"version": version.Version, "digest": version.Digest,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": version})
}

func (m *Module) listBlueprints(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.blueprintUnavailable(w, r) {
		return
	}
	experienceKey, ok := m.blueprintExperience(w, r)
	if !ok {
		return
	}
	items, err := m.blueprintRepo.List(r.Context(), project, experienceKey)
	if err != nil {
		writeBlueprintError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) latestBlueprint(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.blueprintUnavailable(w, r) {
		return
	}
	experienceKey, ok := m.blueprintExperience(w, r)
	if !ok {
		return
	}
	item, err := m.blueprintRepo.Latest(r.Context(), project, experienceKey)
	if err != nil {
		writeBlueprintError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": item})
}

func (m *Module) getBlueprint(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.blueprintUnavailable(w, r) {
		return
	}
	experienceKey, ok := m.blueprintExperience(w, r)
	if !ok {
		return
	}
	version, ok := m.blueprintVersion(w, r)
	if !ok {
		return
	}
	item, err := m.blueprintRepo.Get(r.Context(), project, experienceKey, version)
	if err != nil {
		writeBlueprintError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": item})
}

func (m *Module) blueprintSummary(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.blueprintUnavailable(w, r) {
		return
	}
	experienceKey, ok := m.blueprintExperience(w, r)
	if !ok {
		return
	}
	version, ok := m.blueprintVersion(w, r)
	if !ok {
		return
	}
	summary, err := m.blueprintGovernance.Summary(r.Context(), project, experienceKey, version, m.blueprintCatalog)
	if err != nil {
		writeBlueprintError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": summary})
}

func (m *Module) blueprintRecords(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.blueprintUnavailable(w, r) {
		return
	}
	experienceKey, ok := m.blueprintExperience(w, r)
	if !ok {
		return
	}
	if _, ok := m.blueprintVersion(w, r); !ok {
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": m.blueprintGovernance.Records(project, experienceKey)})
}

type blueprintReviewRequest struct {
	Digest        string                    `json:"digest"`
	Decision      experience.ReviewDecision `json:"decision"`
	Reason        string                    `json:"reason"`
	PolicyVersion string                    `json:"policy_version"`
}

func (m *Module) reviewBlueprint(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.blueprintUnavailable(w, r) {
		return
	}
	experienceKey, ok := m.blueprintExperience(w, r)
	if !ok {
		return
	}
	version, ok := m.blueprintVersion(w, r)
	if !ok {
		return
	}
	var request blueprintReviewRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	if strings.TrimSpace(request.Digest) == "" {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_BLUEPRINT_INVALID", "digest 不能为空")
		return
	}
	record, err := m.blueprintGovernance.Review(r.Context(), m.blueprintActor(r), project, experienceKey, version, request.Digest, request.Decision, request.Reason, request.PolicyVersion)
	if err != nil {
		writeBlueprintError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.blueprint.review", "blueprint_version", experienceKey, "Blueprint 审查/审批", map[string]any{
		"version": version, "decision": record.Decision, "digest": record.Digest,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": record})
}
