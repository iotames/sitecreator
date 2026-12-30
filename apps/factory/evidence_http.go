package factory

import (
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/infra/storage"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/discovery"
)

const maxEvidenceMultipartOverhead = 2 << 20

func (m *Module) registerEvidenceRoutes(reg module.Registrar) error {
	routes := []struct {
		pattern string
		perm    string
		handler http.Handler
	}{
		{"GET /api/sitecreator/projects/{project}/sources/{sourceKey}/captures", PermissionRead, http.HandlerFunc(m.listEvidenceCaptures)},
		{"POST /api/sitecreator/projects/{project}/sources/{sourceKey}/captures", PermissionWrite, http.HandlerFunc(m.createEvidenceCapture)},
		{"GET /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}", PermissionRead, http.HandlerFunc(m.getEvidenceCapture)},
		{"GET /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/content", PermissionRead, http.HandlerFunc(m.downloadEvidenceCapture)},
		{"DELETE /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}", PermissionWrite, http.HandlerFunc(m.deleteEvidenceCapture)},
		{"GET /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/assets", PermissionRead, http.HandlerFunc(m.listEvidenceAssets)},
		{"POST /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/assets", PermissionWrite, http.HandlerFunc(m.createEvidenceAsset)},
		{"GET /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/findings", PermissionRead, http.HandlerFunc(m.listEvidenceFindings)},
		{"POST /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/findings", PermissionWrite, http.HandlerFunc(m.createEvidenceFinding)},
		{"GET /api/sitecreator/projects/{project}/sources/{sourceKey}/edges", PermissionRead, http.HandlerFunc(m.listEvidenceEdges)},
		{"POST /api/sitecreator/projects/{project}/sources/{sourceKey}/edges", PermissionWrite, http.HandlerFunc(m.createEvidenceEdge)},
	}
	for _, route := range routes {
		if err := reg.Handle(route.pattern, m.protected(route.perm, route.handler)); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) evidenceSource(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return "", "", false
	}
	if m.evidenceService == nil || m.sourceRepo == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_EVIDENCE_UNAVAILABLE", "证据存储未就绪")
		return "", "", false
	}
	sourceKey := strings.TrimSpace(r.PathValue("sourceKey"))
	if sourceKey == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "sourceKey 不能为空")
		return "", "", false
	}
	if _, err := m.sourceRepo.GetSource(r.Context(), project, sourceKey); err != nil {
		writeSourceError(w, r, err)
		return "", "", false
	}
	return project, sourceKey, true
}

func (m *Module) evidenceCapture(w http.ResponseWriter, r *http.Request) (string, discovery.SourceCapture, bool) {
	project, sourceKey, ok := m.evidenceSource(w, r)
	if !ok {
		return "", discovery.SourceCapture{}, false
	}
	captureID := strings.TrimSpace(r.PathValue("captureID"))
	if captureID == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "captureID 不能为空")
		return "", discovery.SourceCapture{}, false
	}
	capture, err := m.evidenceService.GetCapture(r.Context(), project, captureID)
	if err != nil {
		writeEvidenceError(w, r, err)
		return "", discovery.SourceCapture{}, false
	}
	if capture.SourceKey != sourceKey {
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_EVIDENCE_NOT_FOUND", "证据 Capture 不存在")
		return "", discovery.SourceCapture{}, false
	}
	return project, capture, true
}

func (m *Module) listEvidenceCaptures(w http.ResponseWriter, r *http.Request) {
	project, sourceKey, ok := m.evidenceSource(w, r)
	if !ok {
		return
	}
	items, err := m.evidenceService.ListCaptures(r.Context(), project, sourceKey)
	if err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) getEvidenceCapture(w http.ResponseWriter, r *http.Request) {
	_, capture, ok := m.evidenceCapture(w, r)
	if !ok {
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": capture})
}

func (m *Module) createEvidenceCapture(w http.ResponseWriter, r *http.Request) {
	project, sourceKey, ok := m.evidenceSource(w, r)
	if !ok {
		return
	}
	source, err := m.sourceRepo.GetSource(r.Context(), project, sourceKey)
	if err != nil {
		writeSourceError(w, r, err)
		return
	}
	upload, ok := parseEvidenceUpload(w, r, source.Limits.MaxPageBytes)
	if !ok {
		return
	}
	defer upload.cleanup()
	metadata, ok := upload.metadata(w, r)
	if !ok {
		return
	}
	capture, err := m.evidenceService.CaptureForProject(r.Context(), project, discovery.CaptureInput{
		SourceKey: sourceKey, Location: metadata["location"], FinalLocation: metadata["final_location"],
		MIME: metadata["mime"], ExtractorVersion: metadata["extractor_version"],
		RightsState: discovery.RightsState(metadata["rights_state"]), HTTPStatus: upload.httpStatus,
		Metadata: json.RawMessage(metadata["metadata"]), CapturedAt: upload.capturedAt,
		LegalHold: upload.legalHold, RetainUntil: upload.retainUntil, Content: upload.file,
	})
	if err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.evidence.capture.create", "source_capture", capture.ID,
		"保存不可变来源采集", map[string]any{"source_key": capture.SourceKey, "sha256": capture.SHA256, "size": capture.Size})
	httpapi.WriteOK(w, r, map[string]any{"item": capture})
}

func (m *Module) downloadEvidenceCapture(w http.ResponseWriter, r *http.Request) {
	project, sourceKey, ok := m.evidenceSource(w, r)
	if !ok {
		return
	}
	captureID := strings.TrimSpace(r.PathValue("captureID"))
	capture, reader, err := m.evidenceService.OpenCapture(r.Context(), project, captureID)
	if err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	defer func() { _ = reader.Close() }()
	if capture.SourceKey != sourceKey {
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_EVIDENCE_NOT_FOUND", "证据 Capture 不存在")
		return
	}
	w.Header().Set("Content-Type", capture.MIME)
	w.Header().Set("Content-Length", strconv.FormatInt(capture.Size, 10))
	w.Header().Set("Content-Disposition", `attachment; filename="`+capture.ID+`.bin"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("ETag", `"`+capture.SHA256+`"`)
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, reader); err != nil {
		return
	}
}

func (m *Module) deleteEvidenceCapture(w http.ResponseWriter, r *http.Request) {
	project, capture, ok := m.evidenceCapture(w, r)
	if !ok {
		return
	}
	if err := m.evidenceService.DeleteCapture(r.Context(), project, capture.ID); err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.evidence.capture.delete", "source_capture", capture.ID,
		"删除已过保留期的来源采集", map[string]any{"source_key": capture.SourceKey, "sha256": capture.SHA256})
	httpapi.WriteOK(w, r, map[string]any{"deleted": true, "id": capture.ID})
}

func (m *Module) createEvidenceAsset(w http.ResponseWriter, r *http.Request) {
	project, capture, ok := m.evidenceCapture(w, r)
	if !ok {
		return
	}
	source, err := m.sourceRepo.GetSource(r.Context(), project, capture.SourceKey)
	if err != nil {
		writeSourceError(w, r, err)
		return
	}
	upload, ok := parseEvidenceUpload(w, r, source.Limits.MaxAssetBytes)
	if !ok {
		return
	}
	defer upload.cleanup()
	metadata, ok := upload.metadata(w, r)
	if !ok {
		return
	}
	asset, err := m.evidenceService.CaptureAsset(r.Context(), project, discovery.AssetInput{
		CaptureID: capture.ID, Location: metadata["location"], AssetKind: metadata["asset_kind"],
		MIME: metadata["mime"], ExtractorVersion: metadata["extractor_version"],
		RightsState: discovery.RightsState(metadata["rights_state"]), CapturedAt: upload.capturedAt,
		Content: upload.file,
	})
	if err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.evidence.asset.create", "source_asset", asset.ID,
		"保存来源资产", map[string]any{"capture_id": capture.ID, "sha256": asset.SHA256, "size": asset.Size})
	httpapi.WriteOK(w, r, map[string]any{"item": asset})
}

func (m *Module) listEvidenceAssets(w http.ResponseWriter, r *http.Request) {
	project, capture, ok := m.evidenceCapture(w, r)
	if !ok {
		return
	}
	items, err := m.evidenceService.ListAssets(r.Context(), project, capture.ID)
	if err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

type createFindingRequest struct {
	Kind             string                   `json:"kind"`
	Statement        string                   `json:"statement"`
	Anchor           discovery.EvidenceAnchor `json:"anchor"`
	Details          json.RawMessage          `json:"details,omitempty"`
	ExtractorVersion string                   `json:"extractor_version"`
	RightsState      discovery.RightsState    `json:"rights_state,omitempty"`
}

func (m *Module) createEvidenceFinding(w http.ResponseWriter, r *http.Request) {
	project, capture, ok := m.evidenceCapture(w, r)
	if !ok {
		return
	}
	var request createFindingRequest
	if !decodeJSONBody(w, r, &request) {
		return
	}
	finding, err := m.evidenceService.AddFinding(r.Context(), project, discovery.EvidenceFinding{
		SourceKey: capture.SourceKey, CaptureID: capture.ID, Kind: request.Kind,
		Statement: request.Statement, Anchor: request.Anchor, Details: request.Details,
		ExtractorVersion: request.ExtractorVersion, RightsState: request.RightsState,
	})
	if err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.evidence.finding.create", "evidence_finding", finding.ID,
		"记录带锚点的证据发现", map[string]any{"capture_id": capture.ID, "kind": finding.Kind})
	httpapi.WriteOK(w, r, map[string]any{"item": finding})
}

func (m *Module) listEvidenceFindings(w http.ResponseWriter, r *http.Request) {
	project, capture, ok := m.evidenceCapture(w, r)
	if !ok {
		return
	}
	items, err := m.evidenceService.ListFindings(r.Context(), project, capture.ID)
	if err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

type createCrawlEdgeRequest struct {
	FromLocation string `json:"from_location"`
	ToLocation   string `json:"to_location"`
	Relation     string `json:"relation"`
	Status       string `json:"status"`
	SkipReason   string `json:"skip_reason,omitempty"`
	Depth        int    `json:"depth"`
}

func (m *Module) createEvidenceEdge(w http.ResponseWriter, r *http.Request) {
	project, sourceKey, ok := m.evidenceSource(w, r)
	if !ok {
		return
	}
	var request createCrawlEdgeRequest
	if !decodeJSONBody(w, r, &request) {
		return
	}
	edge, err := m.evidenceService.AddCrawlEdge(r.Context(), project, discovery.CrawlEdge{
		SourceKey: sourceKey, FromLocation: request.FromLocation, ToLocation: request.ToLocation,
		Relation: request.Relation, Status: request.Status, SkipReason: request.SkipReason, Depth: request.Depth,
	})
	if err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.evidence.edge.create", "crawl_edge", edge.ID,
		"记录来源抓取关系", map[string]any{"source_key": sourceKey, "relation": edge.Relation, "status": edge.Status})
	httpapi.WriteOK(w, r, map[string]any{"item": edge})
}

func (m *Module) listEvidenceEdges(w http.ResponseWriter, r *http.Request) {
	project, sourceKey, ok := m.evidenceSource(w, r)
	if !ok {
		return
	}
	items, err := m.evidenceService.ListCrawlEdges(r.Context(), project, sourceKey)
	if err != nil {
		writeEvidenceError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

type evidenceUpload struct {
	file        multipart.File
	header      *multipart.FileHeader
	multipart   *multipart.Form
	httpStatus  int
	legalHold   bool
	retainUntil *time.Time
	capturedAt  time.Time
}

func parseEvidenceUpload(w http.ResponseWriter, r *http.Request, contentLimit int64) (*evidenceUpload, bool) {
	if contentLimit <= 0 {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_EVIDENCE_UNAVAILABLE", "来源采集限额无效")
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, contentLimit+maxEvidenceMultipartOverhead)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httpapi.WriteError(w, r, http.StatusRequestEntityTooLarge, "SITECREATOR_EVIDENCE_TOO_LARGE", "上传内容超过来源限额")
		} else {
			httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "请求不是有效的 multipart 上传")
		}
		return nil, false
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		_ = r.MultipartForm.RemoveAll()
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "缺少上传文件字段 file")
		return nil, false
	}
	upload := &evidenceUpload{file: file, header: header, multipart: r.MultipartForm}
	if raw := strings.TrimSpace(r.FormValue("http_status")); raw != "" {
		status, err := strconv.Atoi(raw)
		if err != nil {
			upload.cleanup()
			httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "http_status 必须是整数")
			return nil, false
		}
		upload.httpStatus = status
	}
	if raw := strings.TrimSpace(r.FormValue("legal_hold")); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			upload.cleanup()
			httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "legal_hold 必须是布尔值")
			return nil, false
		}
		upload.legalHold = value
	}
	if raw := strings.TrimSpace(r.FormValue("retain_until")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			upload.cleanup()
			httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "retain_until 必须是 RFC3339 时间")
			return nil, false
		}
		upload.retainUntil = &parsed
	}
	if raw := strings.TrimSpace(r.FormValue("captured_at")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			upload.cleanup()
			httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "captured_at 必须是 RFC3339 时间")
			return nil, false
		}
		upload.capturedAt = parsed
	}
	return upload, true
}

func (u *evidenceUpload) cleanup() {
	if u == nil {
		return
	}
	if u.file != nil {
		_ = u.file.Close()
	}
	if u.multipart != nil {
		_ = u.multipart.RemoveAll()
	}
}

func (u *evidenceUpload) metadata(w http.ResponseWriter, r *http.Request) (map[string]string, bool) {
	values := map[string]string{
		"location":          strings.TrimSpace(r.FormValue("location")),
		"final_location":    strings.TrimSpace(r.FormValue("final_location")),
		"mime":              strings.ToLower(strings.TrimSpace(r.FormValue("mime"))),
		"extractor_version": strings.TrimSpace(r.FormValue("extractor_version")),
		"rights_state":      strings.TrimSpace(r.FormValue("rights_state")),
		"asset_kind":        strings.TrimSpace(r.FormValue("asset_kind")),
		"metadata":          strings.TrimSpace(r.FormValue("metadata")),
	}
	if values["location"] == "" {
		values["location"] = strings.TrimSpace(u.header.Filename)
	}
	if values["mime"] == "" {
		mime, err := detectUploadMIME(u.file)
		if err != nil {
			httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "读取上传内容失败")
			return nil, false
		}
		values["mime"] = mime
	}
	return values, true
}

func detectUploadMIME(file multipart.File) (string, error) {
	buffer := make([]byte, 512)
	count, err := file.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if count == 0 {
		return "application/octet-stream", nil
	}
	return http.DetectContentType(buffer[:count]), nil
}

func writeEvidenceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, discovery.ErrNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_EVIDENCE_NOT_FOUND", "证据记录不存在")
	case errors.Is(err, discovery.ErrConflict):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_EVIDENCE_EXISTS", "证据标识已存在")
	case errors.Is(err, discovery.ErrRetentionHold):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_EVIDENCE_RETENTION_HOLD", "证据处于法律保全或保留期内，不能删除")
	case errors.Is(err, discovery.ErrEvidenceReferenced):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_EVIDENCE_REFERENCED", "证据仍被资产或 Finding 引用，不能删除")
	case errors.Is(err, discovery.ErrRightsProhibited):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_EVIDENCE_RIGHTS_PROHIBITED", "权利状态禁止保存该证据")
	case errors.Is(err, discovery.ErrLimitExceeded):
		httpapi.WriteError(w, r, http.StatusRequestEntityTooLarge, "SITECREATOR_EVIDENCE_TOO_LARGE", "证据内容超过来源限额")
	case errors.Is(err, discovery.ErrInvalid):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_EVIDENCE_INVALID", err.Error())
	case errors.Is(err, storage.ErrTooLarge):
		httpapi.WriteError(w, r, http.StatusRequestEntityTooLarge, "SITECREATOR_EVIDENCE_TOO_LARGE", "证据内容超过存储限额")
	default:
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_EVIDENCE_STORAGE_FAILED", "证据存储操作失败")
	}
}
