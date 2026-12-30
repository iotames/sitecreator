package factory

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/content"
)

// maxContentRequestBodyBytes 覆盖素材上传的 base64 体积（默认上传策略 20 MiB）。
const maxContentRequestBodyBytes = 32 << 20

func (m *Module) registerContentRoutes(reg module.Registrar) error {
	routes := []struct {
		pattern string
		perm    string
		handler http.Handler
	}{
		{"GET /api/sitecreator/projects/{project}/content/types", PermissionRead, http.HandlerFunc(m.listContentTypes)},
		{"POST /api/sitecreator/projects/{project}/content/types", PermissionWrite, http.HandlerFunc(m.registerContentType)},
		{"GET /api/sitecreator/projects/{project}/content/entries", PermissionRead, http.HandlerFunc(m.listContentEntries)},
		{"POST /api/sitecreator/projects/{project}/content/entries", PermissionWrite, http.HandlerFunc(m.createContentEntry)},
		{"GET /api/sitecreator/projects/{project}/content/entry", PermissionRead, http.HandlerFunc(m.getContentEntry)},
		{"PUT /api/sitecreator/projects/{project}/content/entry/draft", PermissionWrite, http.HandlerFunc(m.updateContentDraft)},
		{"GET /api/sitecreator/projects/{project}/content/entry/revisions", PermissionRead, http.HandlerFunc(m.listContentRevisions)},
		{"GET /api/sitecreator/projects/{project}/content/entry/revision", PermissionRead, http.HandlerFunc(m.getContentRevision)},
		{"POST /api/sitecreator/projects/{project}/content/entry/restore", PermissionWrite, http.HandlerFunc(m.restoreContentRevision)},
		{"GET /api/sitecreator/projects/{project}/content/entry/diff", PermissionRead, http.HandlerFunc(m.diffContentRevisions)},
		{"POST /api/sitecreator/projects/{project}/content/entry/transition", PermissionWrite, http.HandlerFunc(m.transitionContentEntry)},
		{"POST /api/sitecreator/projects/{project}/content/entry/schedule", PermissionWrite, http.HandlerFunc(m.scheduleContentEntry)},
		{"GET /api/sitecreator/projects/{project}/content/entry/history", PermissionRead, http.HandlerFunc(m.contentEntryHistory)},
		{"POST /api/sitecreator/projects/{project}/content/scheduled/publish", PermissionWrite, http.HandlerFunc(m.publishDueContent)},
		{"GET /api/sitecreator/projects/{project}/content/relations", PermissionRead, http.HandlerFunc(m.listContentRelations)},
		{"POST /api/sitecreator/projects/{project}/content/relations", PermissionWrite, http.HandlerFunc(m.addContentRelation)},
		{"DELETE /api/sitecreator/projects/{project}/content/relations", PermissionWrite, http.HandlerFunc(m.removeContentRelation)},
		{"GET /api/sitecreator/projects/{project}/content/terms", PermissionRead, http.HandlerFunc(m.listContentTerms)},
		{"POST /api/sitecreator/projects/{project}/content/terms", PermissionWrite, http.HandlerFunc(m.createContentTerm)},
		{"GET /api/sitecreator/projects/{project}/content/entry/terms", PermissionRead, http.HandlerFunc(m.contentEntryTerms)},
		{"POST /api/sitecreator/projects/{project}/content/entry/terms", PermissionWrite, http.HandlerFunc(m.bindContentTerm)},
		{"GET /api/sitecreator/projects/{project}/content/locales", PermissionRead, http.HandlerFunc(m.listContentVariants)},
		{"POST /api/sitecreator/projects/{project}/content/locales/variant", PermissionWrite, http.HandlerFunc(m.setContentVariant)},
		{"POST /api/sitecreator/projects/{project}/content/locales/review", PermissionWrite, http.HandlerFunc(m.reviewContentVariant)},
		{"POST /api/sitecreator/projects/{project}/content/locales/approve", PermissionWrite, http.HandlerFunc(m.approveContentVariant)},
		{"GET /api/sitecreator/projects/{project}/content/locales/resolve", PermissionRead, http.HandlerFunc(m.resolveContentLocale)},
		{"POST /api/sitecreator/projects/{project}/content/assets", PermissionWrite, http.HandlerFunc(m.uploadContentAsset)},
		{"GET /api/sitecreator/projects/{project}/content/assets/{assetID}", PermissionRead, http.HandlerFunc(m.getContentAsset)},
		{"PUT /api/sitecreator/projects/{project}/content/assets/{assetID}/rights", PermissionWrite, http.HandlerFunc(m.setContentAssetRights)},
		{"DELETE /api/sitecreator/projects/{project}/content/assets/{assetID}", PermissionWrite, http.HandlerFunc(m.deleteContentAsset)},
		{"GET /api/sitecreator/projects/{project}/content/assets/{assetID}/content", PermissionRead, http.HandlerFunc(m.readContentAssetContent)},
		{"GET /api/sitecreator/projects/{project}/content/assets/{assetID}/references", PermissionRead, http.HandlerFunc(m.listContentAssetReferences)},
		{"POST /api/sitecreator/projects/{project}/content/assets/{assetID}/references", PermissionWrite, http.HandlerFunc(m.addContentAssetReference)},
		{"DELETE /api/sitecreator/projects/{project}/content/assets/{assetID}/references", PermissionWrite, http.HandlerFunc(m.removeContentAssetReference)},
		{"GET /api/sitecreator/projects/{project}/content/assets/{assetID}/renditions", PermissionRead, http.HandlerFunc(m.listContentAssetRenditions)},
		{"POST /api/sitecreator/projects/{project}/content/assets/{assetID}/renditions", PermissionWrite, http.HandlerFunc(m.createContentAssetRendition)},
		{"GET /api/sitecreator/projects/{project}/content/assets/{assetID}/audit", PermissionRead, http.HandlerFunc(m.listContentAssetAudit)},
	}
	for _, route := range routes {
		if err := reg.Handle(route.pattern, m.protected(route.perm, route.handler)); err != nil {
			return err
		}
	}
	return nil
}

func decodeContentJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxContentRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "请求体不是有效 JSON")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

func (m *Module) contentScope(w http.ResponseWriter, r *http.Request) (content.Scope, bool) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return content.Scope{}, false
	}
	experience := strings.TrimSpace(r.URL.Query().Get("experience"))
	if experience == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_CONTENT_SCOPE_REQUIRED", "experience 查询参数不能为空")
		return content.Scope{}, false
	}
	scope := content.Scope{ProjectKey: project, ExperienceKey: experience}
	if err := scope.Validate(); err != nil {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_CONTENT_SCOPE_INVALID", err.Error())
		return content.Scope{}, false
	}
	return scope, true
}

func (m *Module) contentActor(r *http.Request) string {
	principal := principalFromContext(r.Context())
	if principal == nil || principal.User == nil {
		return ""
	}
	return principal.User.Username
}

func (m *Module) contentUnavailable(w http.ResponseWriter, r *http.Request) bool {
	if m.contentRepo == nil || m.contentWorkflow == nil || m.contentLocale == nil || m.contentAssets == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_CONTENT_UNAVAILABLE", "内容服务未就绪")
		return true
	}
	return false
}

func writeContentError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, content.ErrNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_CONTENT_NOT_FOUND", "内容对象不存在")
	case errors.Is(err, content.ErrDuplicateKey):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_CONTENT_DUPLICATE", "内容对象已存在")
	case errors.Is(err, content.ErrRevisionConflict):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_CONTENT_REVISION_CONFLICT", "内容版本已被其他写入更新")
	case errors.Is(err, content.ErrRightsBlocked):
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_CONTENT_RIGHTS_BLOCKED", "素材权利状态不允许该用途")
	case errors.Is(err, content.ErrInvalid), errors.Is(err, content.ErrScopeDenied),
		errors.Is(err, content.ErrLocaleInvalid), errors.Is(err, content.ErrTransitionDenied):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_CONTENT_INVALID", err.Error())
	default:
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_CONTENT_STORAGE_FAILED", "内容存储失败")
	}
}

func queryInt(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	value, err := strconv.Atoi(raw)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", name+" 必须是整数")
		return 0, false
	}
	return value, true
}

func requireQueryKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if key == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "key 查询参数不能为空")
		return "", false
	}
	return key, true
}

type contentTypeRequest struct {
	Key         string          `json:"key"`
	Version     string          `json:"version"`
	Pack        string          `json:"pack"`
	Lifecycle   string          `json:"lifecycle"`
	Description string          `json:"description"`
	Localized   bool            `json:"localized"`
	Schema      json.RawMessage `json:"schema"`
}

func (m *Module) listContentTypes(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.contentScope(w, r); !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	items, err := m.contentRepo.ListContentTypes(r.Context())
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) registerContentType(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request contentTypeRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	contentType := content.ContentType{
		Key: request.Key, Version: request.Version, Pack: request.Pack, Lifecycle: request.Lifecycle,
		Description: request.Description, Localized: request.Localized, Schema: request.Schema,
	}
	if err := m.contentRepo.RegisterContentType(r.Context(), contentType); err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.type.register", "content_type", contentType.Key, "登记内容类型", map[string]any{
		"version": contentType.Version, "project": scope.ProjectKey,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": contentType})
}

type createEntryRequest struct {
	Key                string          `json:"key"`
	ContentType        string          `json:"content_type"`
	ContentTypeVersion string          `json:"content_type_version"`
	Payload            json.RawMessage `json:"payload"`
	Source             string          `json:"source"`
}

func (m *Module) createContentEntry(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request createEntryRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	entry, err := m.contentRepo.CreateEntry(r.Context(), scope, content.CreateEntryInput{
		Key: request.Key, ContentType: request.ContentType, ContentTypeVersion: request.ContentTypeVersion,
		Payload: request.Payload, Actor: m.contentActor(r), Source: request.Source,
	})
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.entry.create", "content_entry", entry.Key, "创建内容条目", map[string]any{
		"content_type": entry.ContentType, "experience": scope.ExperienceKey,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": entry})
}

func (m *Module) listContentEntries(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	filter := content.ListFilter{
		ContentType: strings.TrimSpace(r.URL.Query().Get("content_type")),
		Status:      strings.TrimSpace(r.URL.Query().Get("status")),
	}
	items, err := m.contentRepo.ListEntries(r.Context(), scope, filter)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) getContentEntry(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	key, ok := requireQueryKey(w, r)
	if !ok {
		return
	}
	entry, err := m.contentRepo.GetEntry(r.Context(), scope, key)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": entry})
}

type updateDraftRequest struct {
	Key                string          `json:"key"`
	ExpectedRevision   int             `json:"expected_revision"`
	ContentTypeVersion string          `json:"content_type_version"`
	Payload            json.RawMessage `json:"payload"`
	Source             string          `json:"source"`
	Note               string          `json:"note"`
}

func (m *Module) updateContentDraft(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request updateDraftRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	input := content.RevisionInput{Actor: m.contentActor(r), Source: request.Source, Note: request.Note}
	var (
		entry    content.Entry
		revision content.Revision
		err      error
	)
	if strings.TrimSpace(request.ContentTypeVersion) != "" {
		entry, revision, err = m.contentRepo.UpdateDraftVersion(r.Context(), scope, request.Key, request.ExpectedRevision, request.ContentTypeVersion, request.Payload, input)
	} else {
		entry, revision, err = m.contentRepo.UpdateDraft(r.Context(), scope, request.Key, request.ExpectedRevision, request.Payload, input)
	}
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.entry.draft", "content_entry", entry.Key, "写入内容草稿版本", map[string]any{
		"revision": revision.Number, "experience": scope.ExperienceKey,
	})
	httpapi.WriteOK(w, r, map[string]any{"entry": entry, "revision": revision})
}

func (m *Module) listContentRevisions(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	key, ok := requireQueryKey(w, r)
	if !ok {
		return
	}
	items, err := m.contentRepo.ListRevisions(r.Context(), scope, key)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) getContentRevision(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	key, ok := requireQueryKey(w, r)
	if !ok {
		return
	}
	number, ok := queryInt(w, r, "number")
	if !ok {
		return
	}
	revision, err := m.contentRepo.GetRevision(r.Context(), scope, key, number)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": revision})
}

type restoreRevisionRequest struct {
	Key    string `json:"key"`
	Number int    `json:"number"`
}

func (m *Module) restoreContentRevision(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request restoreRevisionRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	entry, revision, err := m.contentRepo.RestoreRevision(r.Context(), scope, request.Key, request.Number, m.contentActor(r))
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.entry.restore", "content_entry", entry.Key, "恢复内容历史版本", map[string]any{
		"restored_from": request.Number, "revision": revision.Number,
	})
	httpapi.WriteOK(w, r, map[string]any{"entry": entry, "revision": revision})
}

func (m *Module) diffContentRevisions(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	key, ok := requireQueryKey(w, r)
	if !ok {
		return
	}
	from, ok := queryInt(w, r, "from")
	if !ok {
		return
	}
	to, ok := queryInt(w, r, "to")
	if !ok {
		return
	}
	diff, err := m.contentRepo.DiffRevisions(r.Context(), scope, key, from, to)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": diff})
}

type transitionRequest struct {
	Key    string `json:"key"`
	To     string `json:"to"`
	Role   string `json:"role"`
	Reason string `json:"reason"`
}

func (m *Module) transitionContentEntry(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request transitionRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	record, err := m.contentWorkflow.Transition(r.Context(), scope, request.Key, content.WorkflowState(request.To), m.contentActor(r), content.Role(request.Role), request.Reason)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.entry.transition", "content_entry", request.Key, "内容状态迁移", map[string]any{
		"from": record.From, "to": record.To, "role": record.Role,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": record})
}

type scheduleRequest struct {
	Key          string `json:"key"`
	Role         string `json:"role"`
	ScheduledFor string `json:"scheduled_for"`
	Reason       string `json:"reason"`
}

func (m *Module) scheduleContentEntry(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request scheduleRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	scheduledFor, err := time.Parse(time.RFC3339, strings.TrimSpace(request.ScheduledFor))
	if err != nil {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_CONTENT_INVALID", "scheduled_for 必须是 RFC3339 时间")
		return
	}
	record, err := m.contentWorkflow.Schedule(r.Context(), scope, request.Key, m.contentActor(r), content.Role(request.Role), scheduledFor.UTC(), request.Reason)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.entry.schedule", "content_entry", request.Key, "定时发布内容", map[string]any{
		"scheduled_for": scheduledFor.UTC().Format(time.RFC3339), "role": record.Role,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": record})
}

func (m *Module) contentEntryHistory(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	key, ok := requireQueryKey(w, r)
	if !ok {
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": m.contentWorkflow.History(scope, key)})
}

type publishDueRequest struct {
	Now string `json:"now"`
}

func (m *Module) publishDueContent(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request publishDueRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	now := time.Now().UTC()
	if strings.TrimSpace(request.Now) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(request.Now))
		if err != nil {
			httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_CONTENT_INVALID", "now 必须是 RFC3339 时间")
			return
		}
		now = parsed.UTC()
	}
	published, err := m.contentWorkflow.PublishDue(r.Context(), scope, now)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.scheduled.publish", "content_entry", scope.ExperienceKey, "发布到期内容", map[string]any{
		"published": len(published),
	})
	httpapi.WriteOK(w, r, map[string]any{"items": published})
}

func (m *Module) listContentRelations(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	key, ok := requireQueryKey(w, r)
	if !ok {
		return
	}
	items, err := m.contentRepo.ListRelations(r.Context(), scope, key)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

type relationRequest struct {
	FromKey string `json:"from_key"`
	ToKey   string `json:"to_key"`
	Type    string `json:"type"`
	Field   string `json:"field"`
}

func (m *Module) addContentRelation(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request relationRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	relation := content.Relation{FromKey: request.FromKey, ToKey: request.ToKey, Type: request.Type, Field: request.Field}
	if err := m.contentRepo.AddRelation(r.Context(), scope, relation); err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.relation.add", "content_entry", relation.FromKey, "新增内容关系", map[string]any{
		"to": relation.ToKey, "type": relation.Type,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": relation})
}

func (m *Module) removeContentRelation(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	query := r.URL.Query()
	from, to, relationType := strings.TrimSpace(query.Get("from")), strings.TrimSpace(query.Get("to")), strings.TrimSpace(query.Get("type"))
	if from == "" || to == "" || relationType == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "from/to/type 查询参数不能为空")
		return
	}
	if err := m.contentRepo.RemoveRelation(r.Context(), scope, from, to, relationType); err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.relation.remove", "content_entry", from, "删除内容关系", map[string]any{
		"to": to, "type": relationType,
	})
	httpapi.WriteOK(w, r, map[string]any{"removed": true})
}

func (m *Module) listContentTerms(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	items, err := m.contentRepo.ListTerms(r.Context(), scope)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

type termRequest struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	ParentKey string `json:"parent_key"`
}

func (m *Module) createContentTerm(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request termRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	term := content.TaxonomyTerm{Key: request.Key, Label: request.Label, ParentKey: request.ParentKey}
	if err := m.contentRepo.CreateTerm(r.Context(), scope, term); err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.term.create", "content_term", term.Key, "创建分类词", nil)
	httpapi.WriteOK(w, r, map[string]any{"item": term})
}

func (m *Module) contentEntryTerms(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	key, ok := requireQueryKey(w, r)
	if !ok {
		return
	}
	items, err := m.contentRepo.EntryTerms(r.Context(), scope, key)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

type bindTermRequest struct {
	Key     string `json:"key"`
	TermKey string `json:"term_key"`
}

func (m *Module) bindContentTerm(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request bindTermRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	if err := m.contentRepo.BindTerm(r.Context(), scope, request.Key, request.TermKey); err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.term.bind", "content_entry", request.Key, "绑定分类词", map[string]any{
		"term": request.TermKey,
	})
	httpapi.WriteOK(w, r, map[string]any{"bound": true})
}

func (m *Module) listContentVariants(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	key, ok := requireQueryKey(w, r)
	if !ok {
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": m.contentLocale.ListVariants(scope, key)})
}

type variantRequest struct {
	Key            string          `json:"key"`
	Locale         string          `json:"locale"`
	SourceLocale   string          `json:"source_locale"`
	Revision       int             `json:"revision"`
	Payload        json.RawMessage `json:"payload"`
	FallbackLocale string          `json:"fallback_locale"`
}

func (m *Module) setContentVariant(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request variantRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	variant, err := m.contentLocale.SetVariant(r.Context(), scope, request.Key, request.Locale, request.SourceLocale, request.Revision, request.Payload, request.FallbackLocale)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.locale.variant", "content_entry", request.Key, "写入语言变体", map[string]any{
		"locale": variant.Locale, "revision": variant.Revision,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": variant})
}

type localeActionRequest struct {
	Key    string `json:"key"`
	Locale string `json:"locale"`
}

func (m *Module) reviewContentVariant(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request localeActionRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	variant, err := m.contentLocale.MarkReviewed(r.Context(), scope, request.Key, request.Locale, m.contentActor(r))
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.locale.review", "content_entry", request.Key, "标记语言变体已审查", map[string]any{
		"locale": variant.Locale,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": variant})
}

func (m *Module) approveContentVariant(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request localeActionRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	variant, err := m.contentLocale.ApproveLocale(r.Context(), scope, request.Key, request.Locale, m.contentActor(r))
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.locale.approve", "content_entry", request.Key, "批准语言变体", map[string]any{
		"locale": variant.Locale,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": variant})
}

func (m *Module) resolveContentLocale(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	key, ok := requireQueryKey(w, r)
	if !ok {
		return
	}
	locale := strings.TrimSpace(r.URL.Query().Get("locale"))
	if locale == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "locale 查询参数不能为空")
		return
	}
	resolved, err := m.contentLocale.Resolve(r.Context(), scope, key, locale)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": resolved})
}

type uploadAssetRequest struct {
	FileName   string         `json:"file_name"`
	MediaType  string         `json:"media_type"`
	DataBase64 string         `json:"data_base64"`
	Source     string         `json:"source"`
	Rights     content.Rights `json:"rights"`
}

func (m *Module) uploadContentAsset(w http.ResponseWriter, r *http.Request) {
	scope, ok := m.contentScope(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request uploadAssetRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(request.DataBase64)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_CONTENT_INVALID", "data_base64 不是有效 base64")
		return
	}
	asset, err := m.contentAssets.Upload(r.Context(), scope.ProjectKey, m.contentActor(r), request.FileName, request.MediaType, data, request.Source, request.Rights)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.asset.upload", "content_asset", asset.ID, "上传素材", map[string]any{
		"experience": scope.ExperienceKey, "sha256": asset.SHA256,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": asset})
}

func (m *Module) getContentAsset(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	asset, err := m.contentAssets.Get(r.Context(), project, r.PathValue("assetID"))
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": asset})
}

type assetRightsRequest struct {
	Rights content.Rights `json:"rights"`
}

func (m *Module) setContentAssetRights(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request assetRightsRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	assetID := r.PathValue("assetID")
	if err := m.contentAssets.SetRights(r.Context(), project, assetID, m.contentActor(r), request.Rights); err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.asset.rights", "content_asset", assetID, "记录素材权利决定", map[string]any{
		"status": request.Rights.Status,
	})
	httpapi.WriteOK(w, r, map[string]any{"updated": true})
}

func (m *Module) deleteContentAsset(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	force := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("force")), "true") || r.URL.Query().Get("force") == "1"
	assetID := r.PathValue("assetID")
	if err := m.contentAssets.Delete(r.Context(), project, assetID, m.contentActor(r), force); err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.asset.delete", "content_asset", assetID, "软删除素材", map[string]any{"force": force})
	httpapi.WriteOK(w, r, map[string]any{"deleted": true})
}

func (m *Module) readContentAssetContent(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	assetID := r.PathValue("assetID")
	asset, err := m.contentAssets.Get(r.Context(), project, assetID)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	use := strings.TrimSpace(r.URL.Query().Get("use"))
	if use == "" {
		use = "preview"
	}
	data, err := m.contentAssets.ReadAuthorized(r.Context(), project, assetID, use)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", asset.MediaType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (m *Module) listContentAssetReferences(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	assetID := r.PathValue("assetID")
	if _, err := m.contentAssets.Get(r.Context(), project, assetID); err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": m.contentAssets.References(assetID)})
}

type assetReferenceRequest struct {
	Reference string `json:"reference"`
}

func (m *Module) addContentAssetReference(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request assetReferenceRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	assetID := r.PathValue("assetID")
	if err := m.contentAssets.AddReference(r.Context(), project, assetID, request.Reference); err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.asset.reference", "content_asset", assetID, "登记素材引用", map[string]any{"reference": request.Reference})
	httpapi.WriteOK(w, r, map[string]any{"item": request.Reference})
}

func (m *Module) removeContentAssetReference(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	reference := strings.TrimSpace(r.URL.Query().Get("reference"))
	if reference == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "reference 查询参数不能为空")
		return
	}
	assetID := r.PathValue("assetID")
	if _, err := m.contentAssets.Get(r.Context(), project, assetID); err != nil {
		writeContentError(w, r, err)
		return
	}
	m.contentAssets.RemoveReference(project, assetID, reference)
	m.recordAudit(r.Context(), r, "sitecreator.content.asset.unreference", "content_asset", assetID, "移除素材引用", map[string]any{"reference": reference})
	httpapi.WriteOK(w, r, map[string]any{"removed": reference})
}

func (m *Module) listContentAssetRenditions(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	assetID := r.PathValue("assetID")
	if _, err := m.contentAssets.Get(r.Context(), project, assetID); err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": m.contentAssets.ListRenditions(assetID)})
}

type renditionRequest struct {
	Kind string `json:"kind"`
}

func (m *Module) createContentAssetRendition(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	var request renditionRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	assetID := r.PathValue("assetID")
	rendition, err := m.contentAssets.CreateRendition(r.Context(), project, assetID, request.Kind)
	if err != nil {
		writeContentError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.content.asset.rendition", "content_asset", assetID, "生成素材派生", map[string]any{"kind": rendition.Kind, "id": rendition.ID})
	httpapi.WriteOK(w, r, map[string]any{"item": rendition})
}

func (m *Module) listContentAssetAudit(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.contentUnavailable(w, r) {
		return
	}
	assetID := r.PathValue("assetID")
	if _, err := m.contentAssets.Get(r.Context(), project, assetID); err != nil {
		writeContentError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": m.contentAssets.AuditEvents(assetID)})
}
