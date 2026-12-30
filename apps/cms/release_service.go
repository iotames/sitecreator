package cms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/iotames/easyadmin/infra/apperror"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

const releaseSnapshotManifestFile = "release-manifest.json"

var releaseDigestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// releaseSnapshotManifest 是快照内固定的版本绑定，记录 Runtime、组件契约与内容版本。
type releaseSnapshotManifest struct {
	SchemaVersion      string                           `json:"schema_version"`
	ProjectKey         string                           `json:"project_key"`
	RuntimeVersion     string                           `json:"runtime_version"`
	ComponentContracts []rendering.ComponentContractRef `json:"component_contracts"`
	SiteVersion        int64                            `json:"site_version"`
	PageCount          int                              `json:"page_count"`
}

func (m *Module) releaseRoot() string {
	return filepath.Join(m.siteDirValue(), "releases")
}

func (m *Module) releaseSnapshotDir(digest string) (string, error) {
	digest = strings.TrimSpace(digest)
	if !releaseDigestPattern.MatchString(digest) {
		return "", fmt.Errorf("cms: 非法 Release 摘要 %q", digest)
	}
	return filepath.Join(m.releaseRoot(), digest), nil
}

// createReleaseSnapshot 将当前工作区内容与模板/静态资源固化为不可变 Release 快照并登记待审批。
func (m *Module) createReleaseSnapshot(ctx context.Context, projectKey, actor string) (cmsstore.ReleaseRecord, error) {
	if err := os.MkdirAll(m.releaseRoot(), 0o755); err != nil {
		return cmsstore.ReleaseRecord{}, fmt.Errorf("cms: 创建 Release 目录: %w", err)
	}
	staging, err := os.MkdirTemp(m.releaseRoot(), ".staging-")
	if err != nil {
		return cmsstore.ReleaseRecord{}, fmt.Errorf("cms: 创建 Release 临时目录: %w", err)
	}
	defer func() { _ = os.RemoveAll(staging) }()

	if err := copyReleaseTemplateAssets(m.siteDirValue(), staging); err != nil {
		return cmsstore.ReleaseRecord{}, err
	}
	site, err := m.store.GetSite(ctx, projectKey)
	if err != nil {
		return cmsstore.ReleaseRecord{}, err
	}
	pages, err := m.store.AllPages(ctx, projectKey)
	if err != nil {
		return cmsstore.ReleaseRecord{}, err
	}
	m.annotateCollections(ctx, projectKey, pages)
	for index := range pages {
		if err := m.validatePageComposition(pages[index].Route, &pages[index]); err != nil {
			return cmsstore.ReleaseRecord{}, err
		}
	}
	if err := rendering.ExportContent(staging, m.applyLocalePolicy(site.Document), pages); err != nil {
		return cmsstore.ReleaseRecord{}, fmt.Errorf("cms: 固化 Release 内容: %w", err)
	}
	contracts, _ := m.componentContractSummary()
	manifest := releaseSnapshotManifest{
		SchemaVersion:      "1",
		ProjectKey:         projectKey,
		RuntimeVersion:     rendering.RuntimeVersion,
		ComponentContracts: contracts,
		SiteVersion:        site.Version,
		PageCount:          len(pages),
	}
	rawManifest, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return cmsstore.ReleaseRecord{}, err
	}
	if err := os.WriteFile(filepath.Join(staging, releaseSnapshotManifestFile), rawManifest, 0o644); err != nil {
		return cmsstore.ReleaseRecord{}, fmt.Errorf("cms: 写入 Release 清单: %w", err)
	}
	if _, err := rendering.LoadWithComponents(staging, site.Document, pages, m.components); err != nil {
		return cmsstore.ReleaseRecord{}, fmt.Errorf("cms: 校验 Release 快照 %w", err)
	}
	digest, err := hashReleaseDirectory(staging)
	if err != nil {
		return cmsstore.ReleaseRecord{}, err
	}
	finalDir, err := m.releaseSnapshotDir(digest)
	if err != nil {
		return cmsstore.ReleaseRecord{}, err
	}
	if _, statErr := os.Stat(finalDir); errors.Is(statErr, os.ErrNotExist) {
		if err := os.Rename(staging, finalDir); err != nil {
			return cmsstore.ReleaseRecord{}, fmt.Errorf("cms: 落盘 Release 快照: %w", err)
		}
	} else if statErr != nil {
		return cmsstore.ReleaseRecord{}, statErr
	}
	return m.store.CreateRelease(ctx, cmsstore.ReleaseRecord{
		ProjectKey: projectKey, Digest: digest, SiteVersion: site.Version,
		PageCount: len(pages), CreatedBy: actor,
	})
}

func safeReleaseRelative(relative string) (string, error) {
	trimmed := strings.TrimSpace(relative)
	if trimmed == "" {
		return "", nil
	}
	cleaned := filepath.ToSlash(filepath.Clean(trimmed))
	if cleaned == "." {
		return "", nil
	}
	if !filepath.IsLocal(filepath.FromSlash(cleaned)) || strings.HasPrefix(cleaned, "../") || cleaned == ".." {
		return "", fmt.Errorf("cms: 非法站点资源路径 %q", relative)
	}
	return cleaned, nil
}

func copyReleaseTemplateAssets(siteDir, staging string) error {
	manifest, err := rendering.LoadManifest(siteDir)
	if err != nil {
		return err
	}
	if err := copyReleasePath(siteDir, staging, "runtime-manifest.json"); err != nil {
		return err
	}
	for _, dir := range []string{"templates", "static"} {
		source := filepath.Join(siteDir, dir)
		info, statErr := os.Stat(source)
		if statErr == nil && info.IsDir() {
			if err := copyReleaseTree(siteDir, staging, dir); err != nil {
				return err
			}
		} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
	}
	extra := make([]string, 0, len(manifest.Partials)+len(manifest.Templates)+len(manifest.MirrorTemplates)+len(manifest.StaticFiles))
	extra = append(extra, manifest.Partials...)
	for _, relative := range manifest.Templates {
		extra = append(extra, relative)
	}
	for _, relative := range manifest.MirrorTemplates {
		extra = append(extra, relative)
	}
	extra = append(extra, manifest.StaticFiles...)
	for _, relative := range extra {
		clean, cleanErr := safeReleaseRelative(relative)
		if cleanErr != nil {
			return cleanErr
		}
		if clean == "" || strings.HasPrefix(clean, "templates/") || strings.HasPrefix(clean, "static/") {
			continue
		}
		target := filepath.Join(staging, filepath.FromSlash(clean))
		if _, statErr := os.Stat(target); statErr == nil {
			continue
		}
		if err := copyReleasePath(siteDir, staging, clean); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func copyReleasePath(siteDir, staging, relative string) error {
	clean, err := safeReleaseRelative(relative)
	if err != nil {
		return err
	}
	if clean == "" {
		return nil
	}
	source := filepath.Join(siteDir, filepath.FromSlash(clean))
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return copyReleaseTree(siteDir, staging, clean)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("cms: 拒绝复制非常规文件 %q", relative)
	}
	return copyReleaseFile(source, filepath.Join(staging, filepath.FromSlash(clean)))
}

func copyReleaseTree(siteDir, staging, relative string) error {
	root := filepath.Join(siteDir, filepath.FromSlash(relative))
	return filepath.WalkDir(root, func(current string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(siteDir, current)
		if err != nil {
			return err
		}
		target := filepath.Join(staging, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		return copyReleaseFile(current, target)
	})
}

func copyReleaseFile(source, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	reader, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	writer, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(writer, reader); err != nil {
		_ = writer.Close()
		return err
	}
	return writer.Close()
}

func hashReleaseDirectory(root string) (string, error) {
	paths := make([]string, 0)
	err := filepath.WalkDir(root, func(current string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("cms: Release 快照包含非常规文件 %q", current)
		}
		paths = append(paths, current)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	overall := sha256.New()
	for _, current := range paths {
		rel, err := filepath.Rel(root, current)
		if err != nil {
			return "", err
		}
		file, err := os.Open(current)
		if err != nil {
			return "", err
		}
		fileHasher := sha256.New()
		_, copyErr := io.Copy(fileHasher, file)
		_ = file.Close()
		if copyErr != nil {
			return "", copyErr
		}
		overall.Write([]byte(filepath.ToSlash(rel)))
		overall.Write([]byte{0})
		overall.Write([]byte(hex.EncodeToString(fileHasher.Sum(nil))))
		overall.Write([]byte{'\n'})
	}
	return hex.EncodeToString(overall.Sum(nil)), nil
}

func shortDigest(digest string) string {
	if len(digest) > 12 {
		return digest[:12]
	}
	return digest
}

func (m *Module) attachActiveRelease(ctx context.Context, payload map[string]any, projectKey string) map[string]any {
	release, err := m.store.ActiveRelease(ctx, projectKey)
	if err != nil {
		return payload
	}
	payload["active_release"] = m.releasePayload(release, release.ID)
	return payload
}

func (m *Module) releasePayload(record cmsstore.ReleaseRecord, activeID int64) map[string]any {
	return map[string]any{
		"id": record.ID, "project_key": record.ProjectKey, "digest": record.Digest,
		"short_digest": shortDigest(record.Digest), "status": record.Status,
		"site_version": record.SiteVersion, "page_count": record.PageCount,
		"created_by": record.CreatedBy, "created_at": formatTime(record.CreatedAt),
		"decided_by": record.DecidedBy, "decided_at": formatTime(record.DecidedAt),
		"decision_note": record.DecisionNote, "published_at": formatTime(record.PublishedAt),
		"active": record.ID == activeID,
	}
}

func (m *Module) writeReleaseError(w http.ResponseWriter, r *http.Request, err error) {
	var validation *cmsstore.ValidationError
	if errors.As(err, &validation) {
		httpapi.WriteAppError(w, r, apperror.Validation(validation.Fields))
		return
	}
	if errors.Is(err, cmsstore.ErrNotFound) {
		httpapi.WriteAppError(w, r, apperror.NotFound("SITECREATOR_CMS_RELEASE_NOT_FOUND", "发布版本不存在"))
		return
	}
	if errors.Is(err, cmsstore.ErrReleaseState) {
		httpapi.WriteAppError(w, r, apperror.Conflict("SITECREATOR_CMS_RELEASE_STATE", "当前发布版本状态不允许该操作"))
		return
	}
	if m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Error("Release 请求处理失败", "error", err, "path", r.URL.Path)
	}
	httpapi.WriteAppError(w, r, apperror.Internal("发布版本处理失败"))
}

func (m *Module) parseReleaseID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id < 1 {
		return 0, apperror.Validation(map[string][]string{"id": {"发布版本 id 必须为正整数"}})
	}
	return id, nil
}

func (m *Module) handleListReleases(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	records, err := m.store.ListReleases(r.Context(), projectKey, 50)
	if err != nil {
		m.writeReleaseError(w, r, err)
		return
	}
	var activeID int64
	if active, activeErr := m.store.ActiveRelease(r.Context(), projectKey); activeErr == nil {
		activeID = active.ID
	}
	items := make([]map[string]any, 0, len(records))
	for _, record := range records {
		items = append(items, m.releasePayload(record, activeID))
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items, "active_release_id": activeID})
}

func (m *Module) handleCreateRelease(w http.ResponseWriter, r *http.Request) {
	if !m.requireReleaseApproval(w, r) {
		return
	}
	projectKey := m.projectFromQuery(r)
	principal := principalFromContext(r.Context())
	record, err := m.createReleaseSnapshot(r.Context(), projectKey, principal.User.Username)
	if err != nil {
		m.writeReleaseError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.release.create", "release", fmt.Sprintf("%s:%d", projectKey, record.ID),
		"提交站点发布版本待审批", map[string]any{"digest": record.Digest, "site_version": record.SiteVersion, "page_count": record.PageCount})
	httpapi.WriteOK(w, r, map[string]any{"item": m.releasePayload(record, 0)})
}

type releaseDecisionRequest struct {
	Note string `json:"note"`
}

func (m *Module) handleApproveRelease(w http.ResponseWriter, r *http.Request) {
	m.decideReleaseHTTP(w, r, true)
}

func (m *Module) handleRejectRelease(w http.ResponseWriter, r *http.Request) {
	m.decideReleaseHTTP(w, r, false)
}

func (m *Module) decideReleaseHTTP(w http.ResponseWriter, r *http.Request, approve bool) {
	if !m.requireReleaseApproval(w, r) {
		return
	}
	id, err := m.parseReleaseID(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	var request releaseDecisionRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpapi.DecodeJSON(r, &request); err != nil {
			httpapi.WriteAppError(w, r, err)
			return
		}
	}
	projectKey := m.projectFromQuery(r)
	principal := principalFromContext(r.Context())
	var record cmsstore.ReleaseRecord
	if approve {
		record, err = m.store.ApproveRelease(r.Context(), projectKey, id, principal.User.Username, request.Note)
	} else {
		record, err = m.store.RejectRelease(r.Context(), projectKey, id, principal.User.Username, request.Note)
	}
	if err != nil {
		m.writeReleaseError(w, r, err)
		return
	}
	action := "sitecreator.cms.release.reject"
	summary := "拒绝站点发布版本"
	if approve {
		action = "sitecreator.cms.release.approve"
		summary = "批准站点发布版本"
	}
	m.recordAudit(r.Context(), r, action, "release", fmt.Sprintf("%s:%d", projectKey, id), summary,
		map[string]any{"digest": record.Digest, "note": record.DecisionNote})
	httpapi.WriteOK(w, r, map[string]any{"item": m.releasePayload(record, 0)})
}

func (m *Module) handlePublishRelease(w http.ResponseWriter, r *http.Request) {
	if !m.requireReleaseApproval(w, r) {
		return
	}
	id, err := m.parseReleaseID(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	projectKey := m.projectFromQuery(r)
	record, err := m.store.PublishRelease(r.Context(), projectKey, id)
	if err != nil {
		m.writeReleaseError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.release.publish", "release", fmt.Sprintf("%s:%d", projectKey, id),
		"发布站点版本", map[string]any{"digest": record.Digest, "site_version": record.SiteVersion})
	httpapi.WriteOK(w, r, map[string]any{"item": m.releasePayload(record, record.ID)})
}

func (m *Module) handleRollbackRelease(w http.ResponseWriter, r *http.Request) {
	if !m.requireReleaseApproval(w, r) {
		return
	}
	id, err := m.parseReleaseID(r)
	if err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	projectKey := m.projectFromQuery(r)
	record, err := m.store.RollbackRelease(r.Context(), projectKey, id)
	if err != nil {
		m.writeReleaseError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.release.rollback", "release", fmt.Sprintf("%s:%d", projectKey, id),
		"回滚站点发布版本", map[string]any{"digest": record.Digest, "site_version": record.SiteVersion})
	httpapi.WriteOK(w, r, map[string]any{"item": m.releasePayload(record, record.ID)})
}

// requireReleaseApproval 在发布审批流程关闭时拒绝 Release 写操作，避免绕过「保存即生效」模式。
func (m *Module) requireReleaseApproval(w http.ResponseWriter, r *http.Request) bool {
	if m.releaseApprovalEnabled() {
		return true
	}
	httpapi.WriteAppError(w, r, apperror.Conflict("SITECREATOR_CMS_RELEASE_APPROVAL_DISABLED",
		"当前未启用发布审批流程（SITECREATOR_RELEASE_APPROVAL=false），保存草稿会即时生效"))
	return false
}
