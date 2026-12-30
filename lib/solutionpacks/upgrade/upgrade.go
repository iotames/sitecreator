// Package upgrade 治理 Solution Pack 升级：兼容性报告、迁移预览、审批、备份与回滚。
package upgrade

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/iotames/sitecreator/lib/solutionpacks/manifest"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
)

// MigrationKind 是迁移可逆性分类。
type MigrationKind string

const (
	KindReversible  MigrationKind = "reversible"
	KindCompensable MigrationKind = "compensable"
	KindOneWay      MigrationKind = "one_way"
)

// 审批身份与角色。
const (
	ActorHuman = "human"

	RolePackApprover = "pack-approver"
)

var (
	ErrIncompatible        = errors.New("upgrade: package is not compatible with the host")
	ErrLicenseNotAllowed   = errors.New("upgrade: target license is not allowed by policy")
	ErrNoMigrationPath     = errors.New("upgrade: no migration path between versions")
	ErrTargetDeprecated    = errors.New("upgrade: target version is deprecated")
	ErrInvalidApproval     = errors.New("upgrade: approval requires human pack-approver bound to the exact plan")
	ErrAgentCannotApprove  = errors.New("upgrade: agent cannot approve pack upgrades")
	ErrMigratorRequired    = errors.New("upgrade: stateful migration requires a DataMigrator")
	ErrRollbackUnsupported = errors.New("upgrade: one-way or non-reversible migrations cannot be rolled back; restore from backup checkpoint")
	ErrUpgradeNotApplied   = errors.New("upgrade: no applied upgrade for plan")
	ErrAppliedNotFound     = errors.New("upgrade: applied upgrade record not found")
	ErrInvalidPlan         = errors.New("upgrade: invalid upgrade request")
)

// Migration 描述一次版本间的显式迁移。
type Migration struct {
	ID          string        `json:"id"`
	PackKey     string        `json:"pack_key"`
	FromVersion string        `json:"from_version"`
	ToVersion   string        `json:"to_version"`
	Kind        MigrationKind `json:"kind"`
	Description string        `json:"description"`
	Steps       []string      `json:"steps,omitempty"`
	Affects     []string      `json:"affects,omitempty"`
	Stateful    bool          `json:"stateful,omitempty"`
}

// Validate 校验迁移声明。
func (m Migration) Validate() error {
	if strings.TrimSpace(m.ID) == "" || strings.TrimSpace(m.PackKey) == "" || strings.TrimSpace(m.Description) == "" {
		return errors.New("upgrade: migration requires id, pack key and description")
	}
	switch m.Kind {
	case KindReversible, KindCompensable, KindOneWay:
	default:
		return fmt.Errorf("upgrade: migration %q has invalid kind %q", m.ID, m.Kind)
	}
	if _, err := manifest.ParseVersion(m.FromVersion); err != nil {
		return err
	}
	if _, err := manifest.ParseVersion(m.ToVersion); err != nil {
		return err
	}
	return nil
}

// LicensePolicy 是允许激活/升级的许可证白名单。
type LicensePolicy struct {
	Allowed []string `json:"allowed"`
}

// Allows 判断许可证是否被允许（大小写不敏感）。
func (p LicensePolicy) Allows(license string) bool {
	for _, allowed := range p.Allowed {
		if strings.EqualFold(strings.TrimSpace(allowed), strings.TrimSpace(license)) {
			return true
		}
	}
	return false
}

// Request 是升级规划请求。
type Request struct {
	PackKey       string
	FromVersion   string
	ToVersion     string
	Host          manifest.HostRequirements
	LicensePolicy LicensePolicy
	Migrations    []Migration
}

// CompatibilityReport 是目标版本与宿主/依赖的兼容性结论。
type CompatibilityReport struct {
	TargetKey       string                  `json:"target_key"`
	TargetVersion   string                  `json:"target_version"`
	Resolved        []registry.ResolvedPack `json:"resolved,omitempty"`
	Issues          []string                `json:"issues,omitempty"`
	Deprecated      bool                    `json:"deprecated,omitempty"`
	DeprecationNote string                  `json:"deprecation_note,omitempty"`
}

// Preview 是迁移的可审查预览。
type Preview struct {
	Steps          []string `json:"steps,omitempty"`
	Added          []string `json:"added,omitempty"`
	Removed        []string `json:"removed,omitempty"`
	DataAffected   []string `json:"data_affected,omitempty"`
	Reversible     bool     `json:"reversible"`
	BackupRequired bool     `json:"backup_required"`
	Notes          []string `json:"notes,omitempty"`
}

// Plan 是不可变升级计划，Digest 绑定兼容性、迁移链与预览。
type Plan struct {
	PackKey        string              `json:"pack_key"`
	FromVersion    string              `json:"from_version"`
	ToVersion      string              `json:"to_version"`
	Compatibility  CompatibilityReport `json:"compatibility"`
	Migrations     []Migration         `json:"migrations,omitempty"`
	Preview        Preview             `json:"preview"`
	BackupRequired bool                `json:"backup_required"`
	Digest         string              `json:"digest"`
}

// PlanUpgrade 计算升级计划；不兼容、许可证不允许、目标弃用或无迁移路径都会失败并给出诊断。
func PlanUpgrade(reg *registry.Registry, request Request) (Plan, error) {
	if reg == nil {
		return Plan{}, fmt.Errorf("%w: registry is required", ErrInvalidPlan)
	}
	if _, err := manifest.ParseVersion(request.FromVersion); err != nil {
		return Plan{}, fmt.Errorf("%w: %v", ErrInvalidPlan, err)
	}
	if _, err := manifest.ParseVersion(request.ToVersion); err != nil {
		return Plan{}, fmt.Errorf("%w: %v", ErrInvalidPlan, err)
	}
	if request.FromVersion == request.ToVersion {
		return Plan{}, fmt.Errorf("%w: from and to versions must differ", ErrInvalidPlan)
	}
	from, err := reg.Get(request.PackKey, request.FromVersion)
	if err != nil {
		return Plan{}, err
	}
	target, err := reg.Get(request.PackKey, request.ToVersion)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{
		PackKey: request.PackKey, FromVersion: request.FromVersion, ToVersion: request.ToVersion,
		Compatibility: CompatibilityReport{
			TargetKey: target.Key, TargetVersion: target.Version,
			Deprecated: target.Deprecated, DeprecationNote: target.DeprecationNote,
		},
	}
	if target.Deprecated {
		return plan, fmt.Errorf("%w: %s@%s %s", ErrTargetDeprecated, target.Key, target.Version, target.DeprecationNote)
	}
	activation, resolveErr := reg.Resolve(registry.ResolveRequest{
		RootKey: request.PackKey, RootVersion: request.ToVersion, Host: request.Host,
	})
	if resolveErr != nil {
		plan.Compatibility.Issues = []string{resolveErr.Error()}
		return plan, fmt.Errorf("%w: %v", ErrIncompatible, resolveErr)
	}
	plan.Compatibility.Resolved = activation.Packs
	if !request.LicensePolicy.Allows(target.License) {
		return plan, fmt.Errorf("%w: %s@%s license %q", ErrLicenseNotAllowed, target.Key, target.Version, target.License)
	}
	doomed := append([]Migration(nil), request.Migrations...)
	chain, err := findMigrationChain(doomed, request.PackKey, request.FromVersion, request.ToVersion)
	if err != nil {
		return plan, err
	}
	for _, m := range chain {
		if err := m.Validate(); err != nil {
			return plan, fmt.Errorf("%w: %v", ErrInvalidPlan, err)
		}
	}
	plan.Migrations = chain
	plan.Preview = buildPreview(from, target, chain)
	plan.BackupRequired = plan.Preview.BackupRequired
	raw, _ := json.Marshal(plan)
	sum := sha256.Sum256(raw)
	plan.Digest = hex.EncodeToString(sum[:])
	return plan, nil
}

func findMigrationChain(migrations []Migration, packKey, fromVersion, toVersion string) ([]Migration, error) {
	if len(migrations) == 0 {
		return nil, fmt.Errorf("%w: no migrations supplied", ErrNoMigrationPath)
	}
	var path []Migration
	var visit func(current string, used map[string]bool) bool
	visit = func(current string, used map[string]bool) bool {
		if current == toVersion {
			return true
		}
		candidates := make([]Migration, 0)
		for _, m := range migrations {
			if m.PackKey == packKey && m.FromVersion == current && !used[m.ID] {
				candidates = append(candidates, m)
			}
		}
		sort.Slice(candidates, func(i, j int) bool {
			if candidates[i].ToVersion != candidates[j].ToVersion {
				return candidates[i].ToVersion < candidates[j].ToVersion
			}
			return candidates[i].ID < candidates[j].ID
		})
		for _, candidate := range candidates {
			used[candidate.ID] = true
			path = append(path, candidate)
			if visit(candidate.ToVersion, used) {
				return true
			}
			path = path[:len(path)-1]
			delete(used, candidate.ID)
		}
		return false
	}
	if visit(fromVersion, map[string]bool{}) {
		return append([]Migration(nil), path...), nil
	}
	return nil, fmt.Errorf("%w: %s %s -> %s", ErrNoMigrationPath, packKey, fromVersion, toVersion)
}

func buildPreview(from, target manifest.Manifest, chain []Migration) Preview {
	preview := Preview{Reversible: true}
	fromCaps := capabilitySet(from.Provides)
	toCaps := capabilitySet(target.Provides)
	for capability := range toCaps {
		if !fromCaps[capability] {
			preview.Added = append(preview.Added, capability)
		}
	}
	for capability := range fromCaps {
		if !toCaps[capability] {
			preview.Removed = append(preview.Removed, capability)
		}
	}
	sort.Strings(preview.Added)
	sort.Strings(preview.Removed)
	affected := map[string]bool{}
	for _, migration := range chain {
		preview.Steps = append(preview.Steps, "["+migration.ID+"] "+migration.Description)
		for _, step := range migration.Steps {
			preview.Steps = append(preview.Steps, "  - "+step)
		}
		for _, item := range migration.Affects {
			affected[item] = true
		}
		if migration.Stateful || migration.Kind != KindReversible {
			preview.BackupRequired = true
		}
		if migration.Kind != KindReversible {
			preview.Reversible = false
		}
	}
	preview.DataAffected = sortedSet(affected)
	if preview.BackupRequired {
		preview.Notes = append(preview.Notes, "stateful or non-reversible migration requires backup checkpoint before apply")
	}
	if !preview.Reversible {
		preview.Notes = append(preview.Notes, "one-way/compensable migration: rollback via checkpoint restore, not automatic reverse migration")
	}
	if len(preview.Removed) > 0 {
		preview.Notes = append(preview.Notes, "removed capabilities: "+strings.Join(preview.Removed, ", "))
	}
	return preview
}

func capabilitySet(content manifest.Content) map[string]bool {
	out := map[string]bool{}
	add := func(prefix string, items []string) {
		for _, item := range items {
			out[prefix+":"+item] = true
		}
	}
	add("service", content.Services)
	add("tool", content.Tools)
	add("event", content.Events)
	add("route", content.Routes)
	add("schema", content.Schemas)
	add("migration", content.Migrations)
	add("component", content.Components)
	add("permission", content.Permissions)
	add("acceptance", content.AcceptanceSuites)
	return out
}

func sortedSet(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// Approval 是独立人类审批事实，必须绑定精确计划摘要。
type Approval struct {
	PlanDigest string    `json:"plan_digest"`
	Approver   string    `json:"approver"`
	Role       string    `json:"role"`
	ActorKind  string    `json:"actor_kind"`
	ApprovedAt time.Time `json:"approved_at"`
}

// ValidateApproval 校验审批身份、角色与计划摘要。
func ValidateApproval(plan Plan, approval Approval) error {
	if approval.ActorKind != ActorHuman {
		return ErrAgentCannotApprove
	}
	if strings.TrimSpace(approval.Approver) == "" || approval.Role != RolePackApprover || approval.ApprovedAt.IsZero() {
		return ErrInvalidApproval
	}
	if approval.PlanDigest != plan.Digest {
		return ErrInvalidApproval
	}
	return nil
}

// DataMigrator 负责有状态迁移前的备份/Checkpoint、迁移执行与恢复。
type DataMigrator interface {
	Backup(ctx context.Context, packKey, fromVersion, toVersion string) (checkpoint string, err error)
	Migrate(ctx context.Context, migration Migration) error
	Restore(ctx context.Context, checkpoint string) error
}

// Event 是只追加的升级审计事件。
type Event struct {
	Type        string    `json:"type"`
	PackKey     string    `json:"pack_key"`
	FromVersion string    `json:"from_version,omitempty"`
	ToVersion   string    `json:"to_version,omitempty"`
	PlanDigest  string    `json:"plan_digest,omitempty"`
	Actor       string    `json:"actor,omitempty"`
	Role        string    `json:"role,omitempty"`
	Detail      string    `json:"detail,omitempty"`
	At          time.Time `json:"at"`
}

// Applied 是一次已执行升级的记录。
type Applied struct {
	Plan         Plan       `json:"plan"`
	Approval     Approval   `json:"approval"`
	Checkpoint   string     `json:"checkpoint,omitempty"`
	Status       string     `json:"status"`
	AppliedAt    time.Time  `json:"applied_at"`
	RolledBackAt *time.Time `json:"rolled_back_at,omitempty"`
}

// Store 是已执行升级与只追加事件的可选持久化端口。
type Store interface {
	SaveApplied(ctx context.Context, applied Applied, event Event) error
	ListApplied(ctx context.Context) ([]Applied, error)
	ListEvents(ctx context.Context) ([]Event, error)
}

// Service 执行经审批的升级与可逆回滚。
type Service struct {
	Registry *registry.Registry
	Migrator DataMigrator
	Store    Store
	Now      func() time.Time

	mu      sync.Mutex
	applied map[string]Applied
	events  []Event
}

// NewService 创建升级服务。
func NewService(reg *registry.Registry, migrator DataMigrator) (*Service, error) {
	if reg == nil {
		return nil, errors.New("upgrade: registry is required")
	}
	return &Service{Registry: reg, Migrator: migrator, Now: time.Now, applied: map[string]Applied{}}, nil
}

// NewServiceWithStore 创建升级服务并从仓储恢复已执行升级与审计事件。
func NewServiceWithStore(ctx context.Context, reg *registry.Registry, migrator DataMigrator, store Store) (*Service, error) {
	service, err := NewService(reg, migrator)
	if err != nil {
		return nil, err
	}
	service.Store = store
	if store == nil {
		return service, nil
	}
	applied, err := store.ListApplied(ctx)
	if err != nil {
		return nil, fmt.Errorf("upgrade: load applied upgrades: %w", err)
	}
	events, err := store.ListEvents(ctx)
	if err != nil {
		return nil, fmt.Errorf("upgrade: load upgrade events: %w", err)
	}
	for _, item := range applied {
		if item.Plan.Digest == "" {
			continue
		}
		service.applied[item.Plan.Digest] = item
	}
	service.events = append(service.events, events...)
	return service, nil
}

// Apply 执行已审批的升级计划；有状态迁移先备份，失败时尝试恢复 Checkpoint。
func (s *Service) Apply(ctx context.Context, plan Plan, approval Approval) (Applied, error) {
	if err := ValidateApproval(plan, approval); err != nil {
		return Applied{}, err
	}
	if plan.BackupRequired && s.Migrator == nil {
		return Applied{}, ErrMigratorRequired
	}
	if len(plan.Migrations) > 0 && s.Migrator == nil {
		return Applied{}, ErrMigratorRequired
	}
	checkpoint := ""
	var err error
	now := s.now()
	if s.Migrator != nil {
		checkpoint, err = s.Migrator.Backup(ctx, plan.PackKey, plan.FromVersion, plan.ToVersion)
		if err != nil {
			event := Event{Type: "upgrade.failed", PackKey: plan.PackKey, FromVersion: plan.FromVersion, ToVersion: plan.ToVersion,
				PlanDigest: plan.Digest, Actor: approval.Approver, Role: approval.Role, Detail: "backup: " + err.Error(), At: now}
			failed := Applied{Plan: plan, Approval: approval, Status: "failed", AppliedAt: now}
			_ = s.persistApplied(ctx, failed, event)
			s.record(event)
			return Applied{}, fmt.Errorf("upgrade: backup before migration: %w", err)
		}
	}
	for _, migration := range plan.Migrations {
		if err := s.Migrator.Migrate(ctx, migration); err != nil {
			detail := "migrate " + migration.ID + ": " + err.Error()
			if checkpoint != "" && plan.Preview.Reversible {
				if restoreErr := s.Migrator.Restore(ctx, checkpoint); restoreErr != nil {
					detail += "; restore failed: " + restoreErr.Error()
				} else {
					detail += "; restored checkpoint"
				}
			}
			event := Event{Type: "upgrade.failed", PackKey: plan.PackKey, FromVersion: plan.FromVersion, ToVersion: plan.ToVersion,
				PlanDigest: plan.Digest, Actor: approval.Approver, Role: approval.Role, Detail: detail, At: now}
			failed := Applied{Plan: plan, Approval: approval, Checkpoint: checkpoint, Status: "failed", AppliedAt: now}
			if persistErr := s.persistApplied(ctx, failed, event); persistErr != nil {
				detail += "; persist failed: " + persistErr.Error()
			}
			s.record(event)
			return Applied{}, fmt.Errorf("upgrade: %s: %w", detail, err)
		}
	}
	applied := Applied{Plan: plan, Approval: approval, Checkpoint: checkpoint, Status: "applied", AppliedAt: now}
	event := Event{Type: "upgrade.applied", PackKey: plan.PackKey, FromVersion: plan.FromVersion, ToVersion: plan.ToVersion,
		PlanDigest: plan.Digest, Actor: approval.Approver, Role: approval.Role, Detail: "checkpoint=" + checkpoint, At: now}
	if err := s.persistApplied(ctx, applied, event); err != nil {
		return Applied{}, fmt.Errorf("upgrade: persist applied upgrade: %w", err)
	}
	s.remember(applied, event)
	return applied, nil
}

// Rollback 回滚到升级前状态；仅全部迁移可逆时允许自动回滚。
func (s *Service) Rollback(ctx context.Context, planDigest string, approval Approval) (Applied, error) {
	if approval.ActorKind != ActorHuman {
		return Applied{}, ErrAgentCannotApprove
	}
	if strings.TrimSpace(approval.Approver) == "" || approval.Role != RolePackApprover || approval.ApprovedAt.IsZero() {
		return Applied{}, ErrInvalidApproval
	}
	s.mu.Lock()
	applied, ok := s.applied[planDigest]
	s.mu.Unlock()
	if !ok || applied.Status != "applied" {
		return Applied{}, ErrUpgradeNotApplied
	}
	if approval.PlanDigest != planDigest {
		return Applied{}, ErrInvalidApproval
	}
	for _, migration := range applied.Plan.Migrations {
		if migration.Kind != KindReversible {
			return Applied{}, ErrRollbackUnsupported
		}
	}
	if s.Migrator != nil && applied.Checkpoint != "" {
		if err := s.Migrator.Restore(ctx, applied.Checkpoint); err != nil {
			return Applied{}, fmt.Errorf("upgrade: restore checkpoint: %w", err)
		}
	}
	now := s.now()
	applied.Status = "rolled_back"
	applied.RolledBackAt = &now
	event := Event{Type: "upgrade.rolled_back", PackKey: applied.Plan.PackKey, FromVersion: applied.Plan.FromVersion,
		ToVersion: applied.Plan.ToVersion, PlanDigest: planDigest, Actor: approval.Approver, Role: approval.Role, At: now}
	if err := s.persistApplied(ctx, applied, event); err != nil {
		return Applied{}, fmt.Errorf("upgrade: persist rolled back upgrade: %w", err)
	}
	s.remember(applied, event)
	return applied, nil
}

// Applied 返回单个升级记录（含失败、已应用和已回滚状态）。
func (s *Service) Applied(planDigest string) (Applied, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	applied, ok := s.applied[planDigest]
	if !ok {
		return Applied{}, fmt.Errorf("%w: %s", ErrAppliedNotFound, planDigest)
	}
	return applied, nil
}

// AppliedList 返回全部升级记录；可按 packKey 过滤，按执行时间与摘要确定性排序。
func (s *Service) AppliedList(packKey string) []Applied {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Applied, 0, len(s.applied))
	for _, applied := range s.applied {
		if packKey != "" && applied.Plan.PackKey != packKey {
			continue
		}
		out = append(out, applied)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].AppliedAt.Equal(out[j].AppliedAt) {
			return out[i].AppliedAt.Before(out[j].AppliedAt)
		}
		return out[i].Plan.Digest < out[j].Plan.Digest
	})
	return out
}

// Events 返回只追加审计事件副本。
func (s *Service) Events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Event(nil), s.events...)
}

// EventsFor 返回指定 Pack 的只追加升级事件副本。
func (s *Service) EventsFor(packKey string) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, 0, len(s.events))
	for _, event := range s.events {
		if packKey == "" || event.PackKey == packKey {
			out = append(out, event)
		}
	}
	return out
}

func (s *Service) persistApplied(ctx context.Context, applied Applied, event Event) error {
	if s.Store == nil {
		return nil
	}
	return s.Store.SaveApplied(ctx, applied, event)
}

func (s *Service) remember(applied Applied, event Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.applied[applied.Plan.Digest] = applied
	s.events = append(s.events, event)
}

func (s *Service) record(event Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now().UTC()
	}
	return s.Now().UTC()
}
