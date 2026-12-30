package factory

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/internal/releasestore"
	"github.com/iotames/sitecreator/lib/delivery/deploy"
	"github.com/iotames/sitecreator/lib/delivery/release"
	"github.com/iotames/sitecreator/lib/quality/profile"
	"github.com/iotames/sitecreator/lib/quality/runner"
)

var errReleaseBundlesUnavailable = errors.New("factory: release bundle storage is not configured")

func (m *Module) registerReleaseRoutes(reg module.Registrar) error {
	base := "/api/sitecreator/projects/{project}"
	routes := []struct {
		pattern string
		perm    string
		handler http.Handler
	}{
		{"POST " + base + "/quality/reports", PermissionWrite, http.HandlerFunc(m.evaluateQualityReport)},
		{"GET " + base + "/quality/reports", PermissionRead, http.HandlerFunc(m.listQualityReports)},
		{"GET " + base + "/quality/reports/{digest}", PermissionRead, http.HandlerFunc(m.getQualityReport)},
		{"GET " + base + "/quality/reports/{digest}/findings", PermissionRead, http.HandlerFunc(m.listQualityFindings)},
		{"POST " + base + "/quality/reports/{digest}/reviews", PermissionQualityReview, http.HandlerFunc(m.reviewQualityReport)},
		{"POST " + base + "/releases", PermissionWrite, http.HandlerFunc(m.createRelease)},
		{"GET " + base + "/releases", PermissionRead, http.HandlerFunc(m.listReleases)},
		{"GET " + base + "/releases/{digest}", PermissionRead, http.HandlerFunc(m.getRelease)},
		{"GET " + base + "/releases/{digest}/approvals", PermissionRead, http.HandlerFunc(m.listReleaseApprovals)},
		{"POST " + base + "/releases/{digest}/approvals", PermissionReleaseApprove, http.HandlerFunc(m.approveRelease)},
		{"GET " + base + "/releases/{digest}/events", PermissionRead, http.HandlerFunc(m.listReleaseEvents)},
		{"POST " + base + "/environments/{environment}/deploy", PermissionReleaseDeploy, http.HandlerFunc(m.deployRelease)},
		{"POST " + base + "/environments/{environment}/rollback", PermissionReleaseDeploy, http.HandlerFunc(m.rollbackDeployment)},
		{"GET " + base + "/environments/{environment}", PermissionRead, http.HandlerFunc(m.getEnvironment)},
		{"GET " + base + "/environments/{environment}/deployments", PermissionRead, http.HandlerFunc(m.listEnvironmentDeployments)},
		{"GET " + base + "/environments/{environment}/events", PermissionRead, http.HandlerFunc(m.listEnvironmentEvents)},
	}
	for _, route := range routes {
		if err := reg.Handle(route.pattern, m.protected(route.perm, route.handler)); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) qualityUnavailable(w http.ResponseWriter, r *http.Request) bool {
	if m.qualityService == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_QUALITY_UNAVAILABLE", "质量服务未就绪")
		return true
	}
	return false
}

func (m *Module) releaseUnavailable(w http.ResponseWriter, r *http.Request) bool {
	if m.releaseRegistry == nil || m.releaseStore == nil || m.deployService == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_RELEASE_UNAVAILABLE", "Release 服务未就绪")
		return true
	}
	return false
}

func (m *Module) releaseBundleUnavailable(w http.ResponseWriter, r *http.Request) bool {
	if m.releaseBundles == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_RELEASE_BUNDLE_UNAVAILABLE", "Release Bundle 存储未就绪")
		return true
	}
	return false
}

func (m *Module) releaseDigest(w http.ResponseWriter, r *http.Request) (string, bool) {
	digest := strings.TrimSpace(r.PathValue("digest"))
	if digest == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "digest 不能为空")
		return "", false
	}
	return digest, true
}

func (m *Module) environmentName(w http.ResponseWriter, r *http.Request) (string, bool) {
	environment := strings.TrimSpace(r.PathValue("environment"))
	if environment == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "environment 不能为空")
		return "", false
	}
	return environment, true
}

func (m *Module) hasPermission(r *http.Request, permission string) bool {
	principal := principalFromContext(r.Context())
	if principal == nil {
		return false
	}
	return auth.Has(principal.Perms, permission)
}

func writeQualityError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, profile.ErrReportNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_QUALITY_REPORT_NOT_FOUND", "质量报告不存在")
	case errors.Is(err, profile.ErrDigestMismatch):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_QUALITY_DIGEST_MISMATCH", "审查摘要与质量报告不一致")
	case errors.Is(err, profile.ErrAgentCannotApprove):
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_QUALITY_AGENT_FORBIDDEN", "Agent 不能批准质量报告")
	case errors.Is(err, profile.ErrMissingReviewer):
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_QUALITY_REVIEWER_REQUIRED", "缺少质量审查员身份")
	case errors.Is(err, profile.ErrInvalidDecision):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_QUALITY_DECISION_INVALID", err.Error())
	default:
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_QUALITY_STORAGE_FAILED", "质量存储失败")
	}
}

func writeReleaseError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, release.ErrReleaseNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_RELEASE_NOT_FOUND", "Release 不存在")
	case errors.Is(err, release.ErrApprovalNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_RELEASE_APPROVAL_NOT_FOUND", "Release 审批不存在")
	case errors.Is(err, release.ErrAgentCannotApprove):
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_RELEASE_AGENT_FORBIDDEN", "Agent 不能批准 Release")
	case errors.Is(err, release.ErrQualityGateBlocked):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_GATE_BLOCKED", "质量门禁未通过，禁止审批 Release")
	case errors.Is(err, release.ErrQualityDigestMismatch), errors.Is(err, release.ErrReleaseDigestMismatch):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_RELEASE_DIGEST_MISMATCH", "Release 与质量报告或 Manifest 的摘要不一致")
	case errors.Is(err, release.ErrEnvironmentNotDeclared):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_ENVIRONMENT_UNDECLARED", "Manifest 未声明该环境")
	case errors.Is(err, release.ErrInvalidApproval):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_APPROVAL_INVALID", "审批需要审批人、角色、人类身份与策略")
	case errors.Is(err, release.ErrArtifactMismatch), errors.Is(err, release.ErrPackageMismatch):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_PACKAGE_INVALID", "Release Bundle 与 Manifest 不一致")
	default:
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_RELEASE_STORAGE_FAILED", "Release 存储失败")
	}
}

func writeDeployError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, deploy.ErrUnauthorized):
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_DEPLOY_FORBIDDEN", "部署需要人类操作员权限")
	case errors.Is(err, deploy.ErrNotApproved):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_DEPLOY_NOT_APPROVED", "Release 尚未在该环境获得人工审批")
	case errors.Is(err, deploy.ErrBundleUnavailable), errors.Is(err, releasestore.ErrBundleNotFound):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_DEPLOY_BUNDLE_UNAVAILABLE", "不可变 Bundle 不可用")
	case errors.Is(err, release.ErrReleaseNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_RELEASE_NOT_FOUND", "Release 不存在")
	case errors.Is(err, release.ErrPackageMismatch), errors.Is(err, release.ErrArtifactMismatch):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_DEPLOY_BUNDLE_INVALID", "Bundle 校验失败")
	case errors.Is(err, deploy.ErrHealthCheckFailed):
		httpapi.WriteError(w, r, http.StatusBadGateway, "SITECREATOR_DEPLOY_UNHEALTHY", err.Error())
	case errors.Is(err, errReleaseBundlesUnavailable):
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_RELEASE_BUNDLE_UNAVAILABLE", "Release Bundle 存储未就绪")
	default:
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_DEPLOY_FAILED", "部署失败")
	}
}

type qualityEvaluateRequest struct {
	Profile    *profile.Profile `json:"profile"`
	ProfileKey string           `json:"profile_key"`
	Input      runner.Input     `json:"input"`
}

func (m *Module) evaluateQualityReport(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.qualityUnavailable(w, r) {
		return
	}
	var request qualityEvaluateRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	if strings.TrimSpace(request.Input.ProjectKey) == "" {
		request.Input.ProjectKey = project
	}
	if request.Input.ProjectKey != project {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_QUALITY_SCOPE_MISMATCH", "input.project_key 必须与路径项目一致")
		return
	}
	qualityProfile := profile.BaseProfile("base")
	if key := strings.TrimSpace(request.ProfileKey); key != "" {
		qualityProfile = profile.BaseProfile(key)
	}
	if request.Profile != nil {
		qualityProfile = *request.Profile
	}
	if err := qualityProfile.Validate(); err != nil {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_QUALITY_PROFILE_INVALID", err.Error())
		return
	}
	report, err := m.qualityService.Evaluate(r.Context(), qualityProfile, request.Input)
	if err != nil {
		writeQualityError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.quality.report.evaluate", "quality_report", report.Digest(), "执行质量评估并生成报告", map[string]any{
		"profile_key": report.ProfileKey, "profile_version": report.ProfileVersion, "gate_passed": report.Gate.Passed,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": report})
}

func (m *Module) listQualityReports(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.qualityUnavailable(w, r) {
		return
	}
	limit, ok := parseLimit(r.URL.Query().Get("limit"))
	if !ok {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "limit 必须是 1 到 200 的整数")
		return
	}
	sourceCommit := strings.TrimSpace(r.URL.Query().Get("source_commit"))
	items, err := m.qualityService.List(r.Context(), project, sourceCommit, limit)
	if err != nil {
		writeQualityError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) getQualityReport(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.qualityUnavailable(w, r) {
		return
	}
	digest, ok := m.releaseDigest(w, r)
	if !ok {
		return
	}
	report, err := m.qualityService.Get(r.Context(), digest)
	if err != nil {
		writeQualityError(w, r, err)
		return
	}
	if report.ProjectKey != "" && report.ProjectKey != project {
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_QUALITY_REPORT_NOT_FOUND", "质量报告不存在")
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": report})
}

func (m *Module) listQualityFindings(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.qualityUnavailable(w, r) {
		return
	}
	digest, ok := m.releaseDigest(w, r)
	if !ok {
		return
	}
	report, err := m.qualityService.Get(r.Context(), digest)
	if err != nil {
		writeQualityError(w, r, err)
		return
	}
	if report.ProjectKey != "" && report.ProjectKey != project {
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_QUALITY_REPORT_NOT_FOUND", "质量报告不存在")
		return
	}
	items, err := m.qualityService.Findings(r.Context(), digest)
	if err != nil {
		writeQualityError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

type qualityReviewRequest struct {
	Decision string `json:"decision"`
	Comment  string `json:"comment"`
}

func (m *Module) reviewQualityReport(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.qualityUnavailable(w, r) {
		return
	}
	digest, ok := m.releaseDigest(w, r)
	if !ok {
		return
	}
	var request qualityReviewRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	review := profile.HumanReview{
		ReportDigest: digest, Reviewer: m.contentActor(r), Role: profile.RoleQualityReviewer,
		ActorKind: profile.ActorHuman, Decision: strings.TrimSpace(request.Decision), Comment: request.Comment,
		ReviewedAt: time.Now().UTC(),
	}
	updated, err := m.qualityService.Review(r.Context(), digest, review)
	if err != nil {
		writeQualityError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.quality.report.review", "quality_report", digest, "记录质量报告人工审查", map[string]any{
		"decision": review.Decision, "gate_passed": updated.Gate.Passed,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": updated})
}

type createReleaseRequest struct {
	SourceCommit        string            `json:"source_commit"`
	PackSetDigest       string            `json:"pack_set_digest"`
	RuntimeVersion      string            `json:"runtime_version"`
	ComponentVersions   map[string]string `json:"component_versions"`
	ContentDigest       string            `json:"content_digest"`
	ConfigDigest        string            `json:"config_digest"`
	QualityReportDigest string            `json:"quality_report_digest"`
	Environments        []string          `json:"environments"`
	Files               map[string]string `json:"files"`
}

type releaseView struct {
	Digest   string           `json:"digest"`
	Manifest release.Manifest `json:"manifest"`
}

type createdReleaseView struct {
	Digest       string           `json:"digest"`
	BundleDigest string           `json:"bundle_digest"`
	Manifest     release.Manifest `json:"manifest"`
}

func (m *Module) createRelease(w http.ResponseWriter, r *http.Request) {
	project, ok := m.sourceProject(w, r)
	if !ok {
		return
	}
	if m.releaseUnavailable(w, r) || m.releaseBundleUnavailable(w, r) {
		return
	}
	var request createReleaseRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	reportDigest := strings.TrimSpace(request.QualityReportDigest)
	if reportDigest == "" {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_INVALID", "quality_report_digest 不能为空")
		return
	}
	report, err := m.qualityService.Get(r.Context(), reportDigest)
	if err != nil {
		writeQualityError(w, r, err)
		return
	}
	if report.ProjectKey != "" && report.ProjectKey != project {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_SCOPE_MISMATCH", "质量报告不属于当前项目")
		return
	}
	if !report.Gate.Passed {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_GATE_BLOCKED", "质量门禁未通过："+strings.Join(report.Gate.Reasons, "; "))
		return
	}
	files := make(map[string][]byte, len(request.Files))
	for path, encoded := range request.Files {
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_INVALID", "files 必须为 base64 编码内容")
			return
		}
		files[path] = raw
	}
	manifest, err := release.BuildManifest(release.ManifestInput{
		SourceCommit: request.SourceCommit, PackSetDigest: request.PackSetDigest, RuntimeVersion: request.RuntimeVersion,
		ComponentVersions: request.ComponentVersions, ContentDigest: request.ContentDigest, ConfigDigest: request.ConfigDigest,
		QualityReportDigest: report.Digest(), Environments: request.Environments, Files: files,
	})
	if err != nil {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_INVALID", err.Error())
		return
	}
	bundle, bundleDigest, err := release.Package(manifest, files)
	if err != nil {
		writeReleaseError(w, r, err)
		return
	}
	if err := m.releaseBundles.SaveBundle(r.Context(), bundleDigest, bundle); err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_RELEASE_STORAGE_FAILED", "Release Bundle 保存失败")
		return
	}
	digest, err := m.releaseRegistry.Register(manifest)
	if err != nil {
		writeReleaseError(w, r, err)
		return
	}
	if err := m.releaseStore.SaveBundle(r.Context(), digest, bundleDigest, len(bundle)); err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_RELEASE_STORAGE_FAILED", "Release Bundle 映射保存失败")
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.release.create", "release", digest, "创建不可变 Release", map[string]any{
		"bundle_digest": bundleDigest, "quality_report_digest": report.Digest(), "environments": manifest.Environments,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": createdReleaseView{Digest: digest, BundleDigest: bundleDigest, Manifest: manifest}})
}

func (m *Module) listReleases(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) {
		return
	}
	manifests := m.releaseRegistry.Manifests()
	items := make([]releaseView, 0, len(manifests))
	for _, manifest := range manifests {
		items = append(items, releaseView{Digest: manifest.Digest(), Manifest: manifest})
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) getRelease(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) {
		return
	}
	digest, ok := m.releaseDigest(w, r)
	if !ok {
		return
	}
	manifest, err := m.releaseRegistry.Manifest(digest)
	if err != nil {
		writeReleaseError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": releaseView{Digest: digest, Manifest: manifest}})
}

func (m *Module) listReleaseApprovals(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) {
		return
	}
	digest, ok := m.releaseDigest(w, r)
	if !ok {
		return
	}
	if _, err := m.releaseRegistry.Manifest(digest); err != nil {
		writeReleaseError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": m.releaseRegistry.Approvals(digest)})
}

type approveReleaseRequest struct {
	Environment string `json:"environment"`
	Policy      string `json:"policy"`
}

func (m *Module) approveRelease(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) {
		return
	}
	digest, ok := m.releaseDigest(w, r)
	if !ok {
		return
	}
	var request approveReleaseRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	environment := strings.TrimSpace(request.Environment)
	if environment == "" {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_RELEASE_APPROVAL_INVALID", "environment 不能为空")
		return
	}
	manifest, err := m.releaseRegistry.Manifest(digest)
	if err != nil {
		writeReleaseError(w, r, err)
		return
	}
	report, err := m.qualityService.Get(r.Context(), manifest.QualityReportDigest)
	if err != nil {
		writeQualityError(w, r, err)
		return
	}
	policy := strings.TrimSpace(request.Policy)
	if policy == "" {
		policy = string(report.Policy)
	}
	approval, err := m.releaseRegistry.Approve(release.ApprovalRequest{
		ReleaseDigest: digest, Environment: environment, Approver: m.contentActor(r),
		Role: release.RoleReleaseApprover, ActorKind: release.ActorHuman, Policy: policy,
		QualityReport: report, ApprovedAt: time.Now().UTC(),
	})
	if err != nil {
		writeReleaseError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.release.approve", "release", digest, "人类批准 Release 部署到环境", map[string]any{
		"environment": environment, "approval_digest": approval.Digest(),
	})
	httpapi.WriteOK(w, r, map[string]any{"item": approval})
}

func (m *Module) listReleaseEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) {
		return
	}
	digest, ok := m.releaseDigest(w, r)
	if !ok {
		return
	}
	if _, err := m.releaseRegistry.Manifest(digest); err != nil {
		writeReleaseError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": m.releaseRegistry.EventsFor(digest)})
}

type deployReleaseRequest struct {
	ReleaseDigest string `json:"release_digest"`
}

func (m *Module) releaseBundle(ctx context.Context, releaseDigest string) ([]byte, error) {
	if m.releaseBundles == nil {
		return nil, errReleaseBundlesUnavailable
	}
	bundleDigest, err := m.releaseStore.BundleDigest(ctx, releaseDigest)
	if err != nil {
		return nil, err
	}
	return m.releaseBundles.LoadBundle(ctx, bundleDigest)
}

func (m *Module) checkDeployEnvironment(w http.ResponseWriter, r *http.Request, environment string) bool {
	if strings.EqualFold(environment, "production") && !m.hasPermission(r, PermissionReleaseDeployProduction) {
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_DEPLOY_PRODUCTION_FORBIDDEN", "Production 部署需要额外授权")
		return false
	}
	return true
}

func (m *Module) deployRelease(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) || m.releaseBundleUnavailable(w, r) {
		return
	}
	environment, ok := m.environmentName(w, r)
	if !ok {
		return
	}
	if !m.checkDeployEnvironment(w, r, environment) {
		return
	}
	var request deployReleaseRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	digest := strings.TrimSpace(request.ReleaseDigest)
	if digest == "" {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_DEPLOY_INVALID", "release_digest 不能为空")
		return
	}
	bundle, err := m.releaseBundle(r.Context(), digest)
	if err != nil {
		writeDeployError(w, r, err)
		return
	}
	deployment, err := m.deployService.Deploy(r.Context(), deploy.DeployRequest{
		Environment: environment, ReleaseDigest: digest, Bundle: bundle,
		Authorization: deploy.Authorization{Actor: m.contentActor(r), Role: deploy.RoleReleaseOperator, ActorKind: deploy.ActorHuman},
	})
	if err != nil {
		writeDeployError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.release.deploy", "deployment", deployment.ID, "部署已审批 Release", map[string]any{
		"environment": environment, "release_digest": digest, "status": deployment.Status,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": deployment})
}

func (m *Module) rollbackDeployment(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) || m.releaseBundleUnavailable(w, r) {
		return
	}
	environment, ok := m.environmentName(w, r)
	if !ok {
		return
	}
	if !m.checkDeployEnvironment(w, r, environment) {
		return
	}
	var request deployReleaseRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	digest := strings.TrimSpace(request.ReleaseDigest)
	if digest == "" {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_DEPLOY_INVALID", "release_digest 不能为空")
		return
	}
	bundle, err := m.releaseBundle(r.Context(), digest)
	if err != nil {
		writeDeployError(w, r, err)
		return
	}
	deployment, err := m.deployService.Rollback(r.Context(), deploy.RollbackRequest{
		Environment: environment, TargetReleaseDigest: digest, Bundle: bundle,
		Authorization: deploy.Authorization{Actor: m.contentActor(r), Role: deploy.RoleReleaseOperator, ActorKind: deploy.ActorHuman},
	})
	if err != nil {
		writeDeployError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.release.rollback", "deployment", deployment.ID, "回滚环境到已审批不可变 Release", map[string]any{
		"environment": environment, "release_digest": digest, "status": deployment.Status,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": deployment})
}

func (m *Module) getEnvironment(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) {
		return
	}
	environment, ok := m.environmentName(w, r)
	if !ok {
		return
	}
	payload := map[string]any{"environment": environment}
	active, err := m.deployService.Adapter.Active(r.Context(), environment)
	if err != nil && !errors.Is(err, deploy.ErrNoActiveRelease) {
		writeDeployError(w, r, err)
		return
	}
	if err == nil {
		payload["active"] = active
	} else {
		payload["active"] = nil
	}
	deployments, err := m.deployService.DeploymentsFor(r.Context(), environment)
	if err != nil {
		writeDeployError(w, r, err)
		return
	}
	events, err := m.deployService.EventsFor(r.Context(), environment)
	if err != nil {
		writeDeployError(w, r, err)
		return
	}
	payload["deployments"] = deployments
	payload["events"] = events
	httpapi.WriteOK(w, r, payload)
}

func (m *Module) listEnvironmentDeployments(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) {
		return
	}
	environment, ok := m.environmentName(w, r)
	if !ok {
		return
	}
	items, err := m.deployService.DeploymentsFor(r.Context(), environment)
	if err != nil {
		writeDeployError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) listEnvironmentEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.releaseUnavailable(w, r) {
		return
	}
	environment, ok := m.environmentName(w, r)
	if !ok {
		return
	}
	items, err := m.deployService.EventsFor(r.Context(), environment)
	if err != nil {
		writeDeployError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}
