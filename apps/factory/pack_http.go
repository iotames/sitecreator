package factory

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/lib/solutionpacks/manifest"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
	"github.com/iotames/sitecreator/lib/solutionpacks/upgrade"
)

var defaultPackLicensePolicy = upgrade.LicensePolicy{
	Allowed: []string{"Apache-2.0", "MIT", "BSD-2-Clause", "BSD-3-Clause", "ISC", "MPL-2.0"},
}

func (m *Module) registerPackRoutes(reg module.Registrar) error {
	base := "/api/sitecreator/projects/{project}"
	routes := []struct {
		pattern string
		perm    string
		handler http.Handler
	}{
		{"POST " + base + "/packs", PermissionWrite, http.HandlerFunc(m.registerPack)},
		{"GET " + base + "/packs", PermissionRead, http.HandlerFunc(m.listPacks)},
		{"GET " + base + "/packs/{key}/versions", PermissionRead, http.HandlerFunc(m.listPackVersions)},
		{"GET " + base + "/packs/{key}/versions/{version}", PermissionRead, http.HandlerFunc(m.getPackVersion)},
		{"POST " + base + "/pack-activations", PermissionPackActivate, http.HandlerFunc(m.activatePack)},
		{"GET " + base + "/pack-activations", PermissionRead, http.HandlerFunc(m.listPackActivations)},
		{"GET " + base + "/pack-activations/{digest}", PermissionRead, http.HandlerFunc(m.getPackActivation)},
		{"POST " + base + "/pack-upgrades/preview", PermissionPackUpgrade, http.HandlerFunc(m.previewPackUpgrade)},
		{"POST " + base + "/pack-upgrades/apply", PermissionPackUpgrade, http.HandlerFunc(m.applyPackUpgrade)},
		{"GET " + base + "/pack-upgrades", PermissionRead, http.HandlerFunc(m.listPackUpgrades)},
		{"GET " + base + "/pack-upgrades/{digest}", PermissionRead, http.HandlerFunc(m.getPackUpgrade)},
		{"POST " + base + "/pack-upgrades/{digest}/rollback", PermissionPackUpgrade, http.HandlerFunc(m.rollbackPackUpgrade)},
		{"GET " + base + "/pack-upgrades/events", PermissionRead, http.HandlerFunc(m.listPackEvents)},
	}
	for _, route := range routes {
		if err := reg.Handle(route.pattern, m.protected(route.perm, route.handler)); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) packUnavailable(w http.ResponseWriter, r *http.Request) bool {
	if m.packRegistry == nil || m.packRepo == nil || m.packUpgrade == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_PACK_UNAVAILABLE", "Solution Pack 服务未就绪")
		return true
	}
	return false
}

func (m *Module) packPathValue(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	value := strings.TrimSpace(r.PathValue(name))
	if value == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", name+" 不能为空")
		return "", false
	}
	return value, true
}

func writePackError(w http.ResponseWriter, r *http.Request, err error) {
	var resolution *registry.ResolutionError
	switch {
	case errors.As(err, &resolution):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_PACK_RESOLUTION_FAILED", resolution.Error())
	case errors.Is(err, registry.ErrPackNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_PACK_NOT_FOUND", "Solution Pack 不存在")
	case errors.Is(err, registry.ErrActivationNotFound), errors.Is(err, upgrade.ErrAppliedNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_PACK_RECORD_NOT_FOUND", "Solution Pack 记录不存在")
	case errors.Is(err, registry.ErrPackConflict), errors.Is(err, registry.ErrActivationConflict):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_PACK_CONFLICT", "Solution Pack 版本或激活内容冲突")
	case errors.Is(err, upgrade.ErrTargetDeprecated):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_PACK_DEPRECATED", "目标 Pack 版本已弃用")
	case errors.Is(err, upgrade.ErrAgentCannotApprove):
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_PACK_AGENT_FORBIDDEN", "Agent 不能批准 Pack 升级")
	case errors.Is(err, upgrade.ErrInvalidApproval):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_PACK_APPROVAL_INVALID", "Pack 升级审批需要精确计划摘要与人类 pack-approver")
	case errors.Is(err, upgrade.ErrIncompatible), errors.Is(err, upgrade.ErrLicenseNotAllowed), errors.Is(err, upgrade.ErrNoMigrationPath), errors.Is(err, upgrade.ErrInvalidPlan):
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_PACK_UPGRADE_INVALID", err.Error())
	case errors.Is(err, upgrade.ErrUpgradeNotApplied):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_PACK_UPGRADE_NOT_APPLIED", "Pack 升级未处于已应用状态")
	case errors.Is(err, upgrade.ErrRollbackUnsupported):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_PACK_ROLLBACK_UNSUPPORTED", "非可逆迁移不能自动回滚，请使用备份检查点恢复")
	case errors.Is(err, upgrade.ErrMigratorRequired):
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_PACK_MIGRATOR_UNAVAILABLE", "Pack 升级迁移器未就绪")
	default:
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_PACK_FAILED", "Solution Pack 操作失败")
	}
}

type registerPackRequest struct {
	Manifest manifest.Manifest `json:"manifest"`
}

func (m *Module) registerPack(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	var request registerPackRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	if err := request.Manifest.Validate(); err != nil {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_PACK_INVALID", err.Error())
		return
	}
	if err := m.packRegistry.RegisterContext(r.Context(), request.Manifest); err != nil {
		writePackError(w, r, err)
		return
	}
	key := request.Manifest.Key + "@" + request.Manifest.Version
	m.recordAudit(r.Context(), r, "sitecreator.pack.register", "pack", key, "显式注册不可变 Solution Pack 版本", map[string]any{
		"pack_key": request.Manifest.Key, "version": request.Manifest.Version, "digest": request.Manifest.Digest(),
	})
	httpapi.WriteOK(w, r, map[string]any{"item": request.Manifest})
}

func (m *Module) listPacks(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": m.packRegistry.Manifests()})
}

func (m *Module) listPackVersions(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	key, ok := m.packPathValue(w, r, "key")
	if !ok {
		return
	}
	items := m.packRegistry.ManifestsFor(key)
	if len(items) == 0 {
		writePackError(w, r, registry.ErrPackNotFound)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) getPackVersion(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	key, ok := m.packPathValue(w, r, "key")
	if !ok {
		return
	}
	version, ok := m.packPathValue(w, r, "version")
	if !ok {
		return
	}
	item, err := m.packRegistry.Get(key, version)
	if err != nil {
		writePackError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": item})
}

type activatePackRequest struct {
	RootKey     string                    `json:"root_key"`
	RootVersion string                    `json:"root_version"`
	Host        manifest.HostRequirements `json:"host"`
}

func (m *Module) activatePack(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	var request activatePackRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	record, err := m.packRegistry.Activate(r.Context(), registry.ResolveRequest{
		RootKey: strings.TrimSpace(request.RootKey), RootVersion: strings.TrimSpace(request.RootVersion), Host: request.Host,
	})
	if err != nil {
		writePackError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.pack.activate", "pack_activation", record.Plan.Digest, "解析并激活 Solution Pack 依赖计划", map[string]any{
		"root_key": record.Plan.RootKey, "packs": record.Plan.Packs,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": record})
}

func (m *Module) listPackActivations(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	items, err := m.packRegistry.Activations(r.Context())
	if err != nil {
		writePackError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items})
}

func (m *Module) getPackActivation(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	digest, ok := m.packPathValue(w, r, "digest")
	if !ok {
		return
	}
	item, err := m.packRegistry.Activation(r.Context(), digest)
	if err != nil {
		writePackError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": item})
}

type packUpgradePlanRequest struct {
	PackKey     string                    `json:"pack_key"`
	FromVersion string                    `json:"from_version"`
	ToVersion   string                    `json:"to_version"`
	Host        manifest.HostRequirements `json:"host"`
	Migrations  []upgrade.Migration       `json:"migrations"`
}

func (m *Module) planPackUpgrade(request packUpgradePlanRequest) (upgrade.Plan, error) {
	return upgrade.PlanUpgrade(m.packRegistry, upgrade.Request{
		PackKey: strings.TrimSpace(request.PackKey), FromVersion: strings.TrimSpace(request.FromVersion),
		ToVersion: strings.TrimSpace(request.ToVersion), Host: request.Host,
		LicensePolicy: defaultPackLicensePolicy, Migrations: request.Migrations,
	})
}

func (m *Module) previewPackUpgrade(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	var request packUpgradePlanRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	plan, err := m.planPackUpgrade(request)
	if err != nil {
		writePackError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": plan})
}

type applyPackUpgradeRequest struct {
	PackKey     string                    `json:"pack_key"`
	FromVersion string                    `json:"from_version"`
	ToVersion   string                    `json:"to_version"`
	Host        manifest.HostRequirements `json:"host"`
	Migrations  []upgrade.Migration       `json:"migrations"`
	PlanDigest  string                    `json:"plan_digest"`
}

func (m *Module) applyPackUpgrade(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	if !m.hasPermission(r, PermissionPackApprove) {
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_PACK_APPROVAL_FORBIDDEN", "没有人类 Pack 升级审批权限")
		return
	}
	var request applyPackUpgradeRequest
	if !decodeContentJSON(w, r, &request) {
		return
	}
	plan, err := m.planPackUpgrade(packUpgradePlanRequest{
		PackKey: request.PackKey, FromVersion: request.FromVersion, ToVersion: request.ToVersion,
		Host: request.Host, Migrations: request.Migrations,
	})
	if err != nil {
		writePackError(w, r, err)
		return
	}
	if strings.TrimSpace(request.PlanDigest) == "" || request.PlanDigest != plan.Digest {
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_PACK_PLAN_DIGEST_MISMATCH", "审批摘要与当前兼容性/迁移计划不一致，请重新预览")
		return
	}
	actor := strings.TrimSpace(m.contentActor(r))
	if actor == "" {
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_PACK_APPROVER_REQUIRED", "缺少人类审批人身份")
		return
	}
	applied, err := m.packUpgrade.Apply(r.Context(), plan, upgrade.Approval{
		PlanDigest: plan.Digest, Approver: actor, Role: upgrade.RolePackApprover,
		ActorKind: upgrade.ActorHuman, ApprovedAt: time.Now().UTC(),
	})
	if err != nil {
		writePackError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.pack.upgrade.apply", "pack_upgrade", plan.Digest, "人类审批并应用 Solution Pack 升级", map[string]any{
		"pack_key": plan.PackKey, "from_version": plan.FromVersion, "to_version": plan.ToVersion,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": applied})
}

func (m *Module) listPackUpgrades(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	packKey := strings.TrimSpace(r.URL.Query().Get("pack_key"))
	httpapi.WriteOK(w, r, map[string]any{"items": m.packUpgrade.AppliedList(packKey)})
}

func (m *Module) getPackUpgrade(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	digest, ok := m.packPathValue(w, r, "digest")
	if !ok {
		return
	}
	item, err := m.packUpgrade.Applied(digest)
	if err != nil {
		writePackError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"item": item})
}

func (m *Module) rollbackPackUpgrade(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	if !m.hasPermission(r, PermissionPackApprove) {
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_PACK_APPROVAL_FORBIDDEN", "没有人类 Pack 升级审批权限")
		return
	}
	digest, ok := m.packPathValue(w, r, "digest")
	if !ok {
		return
	}
	actor := strings.TrimSpace(m.contentActor(r))
	if actor == "" {
		httpapi.WriteError(w, r, http.StatusForbidden, "SITECREATOR_PACK_APPROVER_REQUIRED", "缺少人类审批人身份")
		return
	}
	applied, err := m.packUpgrade.Rollback(r.Context(), digest, upgrade.Approval{
		PlanDigest: digest, Approver: actor, Role: upgrade.RolePackApprover,
		ActorKind: upgrade.ActorHuman, ApprovedAt: time.Now().UTC(),
	})
	if err != nil {
		writePackError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.pack.upgrade.rollback", "pack_upgrade", digest, "人类批准并回滚 Solution Pack 升级", map[string]any{
		"pack_key": applied.Plan.PackKey,
	})
	httpapi.WriteOK(w, r, map[string]any{"item": applied})
}

func (m *Module) listPackEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.sourceProject(w, r); !ok {
		return
	}
	if m.packUnavailable(w, r) {
		return
	}
	packKey := strings.TrimSpace(r.URL.Query().Get("pack_key"))
	httpapi.WriteOK(w, r, map[string]any{"items": m.packUpgrade.EventsFor(packKey)})
}
