// Package registry 提供显式注册的 Pack Registry 与确定性的依赖/冲突/兼容性解析。
package registry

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
)

var (
	// ErrPackNotFound 表示指定 Pack/版本尚未注册。
	ErrPackNotFound = errors.New("registry: pack is not registered")
	// ErrPackConflict 表示同一 pack_key + version 已存在不同内容。
	ErrPackConflict = errors.New("registry: pack version already registered with different content")
	// ErrActivationNotFound 表示激活计划尚未持久化。
	ErrActivationNotFound = errors.New("registry: activation plan is not stored")
	// ErrActivationConflict 表示同一 plan_digest 对应了不一致的激活内容。
	ErrActivationConflict = errors.New("registry: activation plan already stored with different content")
)

// ResolveRequest 描述一次 Pack 激活解析请求。
type ResolveRequest struct {
	RootKey     string
	RootVersion string
	Host        manifest.HostRequirements
}

// ResolvedPack 是解析结果中的不可变 Pack 版本。
type ResolvedPack struct {
	Key     string        `json:"key"`
	Version string        `json:"version"`
	Digest  string        `json:"digest"`
	Kind    manifest.Kind `json:"kind"`
}

// ActivationPlan 是可审查的激活计划；Packs 按依赖优先排序。
type ActivationPlan struct {
	RootKey string         `json:"root_key"`
	Packs   []ResolvedPack `json:"packs"`
	Digest  string         `json:"digest"`
}

// ActivationRecord 是一次已解析并持久化的激活事实。
type ActivationRecord struct {
	Plan      ActivationPlan            `json:"plan"`
	Host      manifest.HostRequirements `json:"host"`
	CreatedAt time.Time                 `json:"created_at"`
}

// Repository 是 Registry/Activation 的可选持久化端口；领域层不依赖具体数据库。
type Repository interface {
	SavePack(ctx context.Context, m manifest.Manifest) error
	ListPacks(ctx context.Context) ([]manifest.Manifest, error)
	SaveActivation(ctx context.Context, record ActivationRecord) error
	GetActivation(ctx context.Context, digest string) (ActivationRecord, error)
	ListActivations(ctx context.Context) ([]ActivationRecord, error)
}

// ResolutionError 携带可操作的诊断信息。
type ResolutionError struct {
	Issues []string
}

func (e *ResolutionError) Error() string {
	return "registry: pack resolution failed: " + strings.Join(e.Issues, "; ")
}

// Registry 保存不可变 Pack 版本；同一 key+version 内容必须一致。
type Registry struct {
	mu    sync.RWMutex
	packs map[string]map[string]manifest.Manifest
	repo  Repository
	now   func() time.Time
}

// New 创建空 Registry。
func New() *Registry {
	return &Registry{packs: map[string]map[string]manifest.Manifest{}, now: time.Now}
}

// NewWithRepository 从持久化仓储恢复不可变 Pack 版本，并将后续注册/激活写穿到仓储。
func NewWithRepository(ctx context.Context, repo Repository) (*Registry, error) {
	if repo == nil {
		return nil, errors.New("registry: repository is required")
	}
	packs, err := repo.ListPacks(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: load packs: %w", err)
	}
	r := New()
	r.repo = repo
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range packs {
		if err := m.Validate(); err != nil {
			return nil, fmt.Errorf("registry: stored pack %s@%s is invalid: %w", m.Key, m.Version, err)
		}
		versions, ok := r.packs[m.Key]
		if !ok {
			versions = map[string]manifest.Manifest{}
			r.packs[m.Key] = versions
		}
		if existing, ok := versions[m.Version]; ok && existing.Digest() != m.Digest() {
			return nil, fmt.Errorf("%w: %s@%s", ErrPackConflict, m.Key, m.Version)
		}
		versions[m.Version] = m
	}
	return r, nil
}

// Register 显式注册 Manifest；重复注册同一 Digest 幂等，冲突内容被拒绝。
func (r *Registry) Register(m manifest.Manifest) error {
	return r.RegisterContext(context.Background(), m)
}

// RegisterContext 显式注册 Manifest 并在配置仓储时写穿持久化。
func (r *Registry) RegisterContext(ctx context.Context, m manifest.Manifest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	versions, ok := r.packs[m.Key]
	if !ok {
		versions = map[string]manifest.Manifest{}
		r.packs[m.Key] = versions
	}
	if existing, ok := versions[m.Version]; ok {
		if existing.Digest() != m.Digest() {
			return fmt.Errorf("%w: %s@%s", ErrPackConflict, m.Key, m.Version)
		}
		return nil
	}
	if r.repo != nil {
		if err := r.repo.SavePack(ctx, m); err != nil {
			return err
		}
	}
	versions[m.Version] = m
	return nil
}

// Get 返回精确版本 Manifest。
func (r *Registry) Get(key, version string) (manifest.Manifest, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	versions, ok := r.packs[key]
	if !ok {
		return manifest.Manifest{}, fmt.Errorf("%w: pack %q", ErrPackNotFound, key)
	}
	m, ok := versions[version]
	if !ok {
		return manifest.Manifest{}, fmt.Errorf("%w: pack %s@%s", ErrPackNotFound, key, version)
	}
	return m, nil
}

// Manifests 返回全部不可变 Pack 版本，按 key 升序、版本降序排列。
func (r *Registry) Manifests() []manifest.Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	keys := make([]string, 0, len(r.packs))
	for key := range r.packs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]manifest.Manifest, 0)
	for _, key := range keys {
		versions := r.versionsLocked(key)
		for _, version := range versions {
			out = append(out, r.packs[key][version])
		}
	}
	return out
}

// ManifestsFor 返回指定 Pack 的全部版本，按语义版本降序排列。
func (r *Registry) ManifestsFor(key string) []manifest.Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	versions := r.versionsLocked(key)
	out := make([]manifest.Manifest, 0, len(versions))
	for _, version := range versions {
		out = append(out, r.packs[key][version])
	}
	return out
}

// Versions 返回按语义版本降序排列的已注册版本。
func (r *Registry) Versions(key string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.versionsLocked(key)
}

func (r *Registry) versionsLocked(key string) []string {
	versions := make([]string, 0, len(r.packs[key]))
	for version := range r.packs[key] {
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool { return compareVersionStrings(versions[i], versions[j]) > 0 })
	return versions
}

// Activate 解析依赖图并持久化激活计划；同一 plan_digest 幂等复用既有激活记录。
func (r *Registry) Activate(ctx context.Context, request ResolveRequest) (ActivationRecord, error) {
	if err := ctx.Err(); err != nil {
		return ActivationRecord{}, err
	}
	plan, err := r.Resolve(request)
	if err != nil {
		return ActivationRecord{}, err
	}
	record := ActivationRecord{Plan: plan, Host: request.Host, CreatedAt: r.currentTime()}
	if r.repo == nil {
		return record, nil
	}
	existing, err := r.repo.GetActivation(ctx, plan.Digest)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, ErrActivationNotFound) {
		return ActivationRecord{}, err
	}
	if err := r.repo.SaveActivation(ctx, record); err != nil {
		return ActivationRecord{}, err
	}
	stored, err := r.repo.GetActivation(ctx, plan.Digest)
	if err != nil {
		return ActivationRecord{}, err
	}
	return stored, nil
}

// Activation 查询单个已持久化激活计划。
func (r *Registry) Activation(ctx context.Context, digest string) (ActivationRecord, error) {
	if r.repo == nil {
		return ActivationRecord{}, ErrActivationNotFound
	}
	return r.repo.GetActivation(ctx, digest)
}

// Activations 返回全部已持久化激活计划。
func (r *Registry) Activations(ctx context.Context) ([]ActivationRecord, error) {
	if r.repo == nil {
		return []ActivationRecord{}, nil
	}
	return r.repo.ListActivations(ctx)
}

func (r *Registry) currentTime() time.Time {
	if r.now == nil {
		return time.Now().UTC()
	}
	return r.now().UTC()
}

type constraint struct {
	key       string
	rng       manifest.Range
	requester string
}

func (c constraint) describe() string {
	return fmt.Sprintf("%s requires %s %s", c.requester, c.key, c.rng.String())
}

// Resolve 解析 RootKey 的依赖图并返回确定性激活计划。任何缺失、不兼容、冲突或循环都会返回 ResolutionError。
func (r *Registry) Resolve(request ResolveRequest) (ActivationPlan, error) {
	if strings.TrimSpace(request.RootKey) == "" {
		return ActivationPlan{}, &ResolutionError{Issues: []string{"root pack key is required"}}
	}
	hostAPI, err := manifest.ParseVersion(request.Host.SiteCreatorAPI)
	if err != nil {
		return ActivationPlan{}, &ResolutionError{Issues: []string{"host sitecreator_api version is required: " + err.Error()}}
	}
	hostRuntime, err := manifest.ParseVersion(request.Host.Runtime)
	if err != nil {
		return ActivationPlan{}, &ResolutionError{Issues: []string{"host runtime version is required: " + err.Error()}}
	}
	rootRange := manifest.Range{}
	if strings.TrimSpace(request.RootVersion) != "" {
		rootRange, err = manifest.ParseRange("=" + request.RootVersion)
		if err != nil {
			return ActivationPlan{}, &ResolutionError{Issues: []string{err.Error()}}
		}
	}
	base := []constraint{{key: request.RootKey, rng: rootRange, requester: "host"}}
	constraints := append([]constraint(nil), base...)
	var selected map[string]manifest.Manifest
	var issues []string
	for iteration := 0; iteration < 32; iteration++ {
		selected, issues = r.selectVersions(constraints, request.Host, hostAPI, hostRuntime)
		if len(issues) > 0 {
			break
		}
		next := append([]constraint(nil), base...)
		keys := sortedKeys(selected)
		for _, key := range keys {
			for _, dep := range selected[key].Requires {
				next = append(next, constraint{key: dep.Key, rng: mustRange(dep.Range), requester: key + "@" + selected[key].Version})
			}
		}
		for _, key := range keys {
			for _, dep := range selected[key].Optional {
				if dep.Key == "" {
					continue
				}
				if version, ok := r.pick(dep.Key, []constraint{{key: dep.Key, rng: mustRange(dep.Range), requester: key + " (optional)"}}, request.Host, hostAPI, hostRuntime); ok {
					next = append(next, constraint{key: dep.Key, rng: mustRange(dep.Range), requester: key + "@" + selected[key].Version + " (optional)"})
					if _, exists := selected[dep.Key]; !exists {
						selected[dep.Key] = version
					}
				}
			}
		}
		sortConstraints(next)
		if sameConstraints(constraints, next) {
			break
		}
		constraints = next
	}
	if len(issues) == 0 {
		issues = r.checkConflicts(selected, request.Host)
	}
	if len(issues) == 0 {
		issues = detectCycles(selected)
	}
	if len(issues) > 0 {
		sort.Strings(issues)
		return ActivationPlan{}, &ResolutionError{Issues: uniqueStrings(issues)}
	}
	ordered := topoOrder(selected)
	plan := ActivationPlan{RootKey: request.RootKey}
	for _, key := range ordered {
		m := selected[key]
		plan.Packs = append(plan.Packs, ResolvedPack{Key: m.Key, Version: m.Version, Digest: m.Digest(), Kind: m.Kind})
	}
	raw, _ := json.Marshal(plan)
	sum := sha256.Sum256(raw)
	plan.Digest = hex.EncodeToString(sum[:])
	return plan, nil
}

func (r *Registry) selectVersions(constraints []constraint, host manifest.HostRequirements, hostAPI, hostRuntime manifest.Version) (map[string]manifest.Manifest, []string) {
	byKey := map[string][]constraint{}
	for _, c := range constraints {
		byKey[c.key] = append(byKey[c.key], c)
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	selected := map[string]manifest.Manifest{}
	var issues []string
	for _, key := range keys {
		version, ok := r.pick(key, byKey[key], host, hostAPI, hostRuntime)
		if !ok {
			issues = append(issues, describeFailure(r, key, byKey[key], host, hostAPI, hostRuntime))
			continue
		}
		selected[key] = version
	}
	return selected, issues
}

func (r *Registry) pick(key string, constraints []constraint, host manifest.HostRequirements, hostAPI, hostRuntime manifest.Version) (manifest.Manifest, bool) {
	candidates := r.Versions(key)
	for _, version := range candidates {
		m, err := r.Get(key, version)
		if err != nil {
			continue
		}
		parsed, err := manifest.ParseVersion(version)
		if err != nil {
			continue
		}
		ok := true
		for _, c := range constraints {
			if !c.rng.Match(parsed) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		if reason := hostIncompatibility(m, host, hostAPI, hostRuntime); reason != "" {
			continue
		}
		return m, true
	}
	return manifest.Manifest{}, false
}

func hostIncompatibility(m manifest.Manifest, host manifest.HostRequirements, hostAPI, hostRuntime manifest.Version) string {
	apiRange, _ := manifest.ParseRange(m.Compatibility.SiteCreatorAPI)
	if !apiRange.Match(hostAPI) {
		return fmt.Sprintf("pack %s@%s requires sitecreator_api %s, host is %s", m.Key, m.Version, apiRange.String(), hostAPI.String())
	}
	runtimeRange, _ := manifest.ParseRange(m.Compatibility.Runtime)
	if !runtimeRange.Match(hostRuntime) {
		return fmt.Sprintf("pack %s@%s requires runtime %s, host is %s", m.Key, m.Version, runtimeRange.String(), hostRuntime.String())
	}
	if !m.SupportsExperience(host.ExperienceKind) {
		return fmt.Sprintf("pack %s@%s does not support experience kind %q", m.Key, m.Version, host.ExperienceKind)
	}
	if !m.SupportsChannel(host.Channel) {
		return fmt.Sprintf("pack %s@%s does not support channel %q", m.Key, m.Version, host.Channel)
	}
	return ""
}

func describeFailure(r *Registry, key string, constraints []constraint, host manifest.HostRequirements, hostAPI, hostRuntime manifest.Version) string {
	versions := r.Versions(key)
	if len(versions) == 0 {
		return fmt.Sprintf("pack %q is not registered (required by %s)", key, requesters(constraints))
	}
	parts := make([]string, 0, len(constraints))
	for _, c := range constraints {
		parts = append(parts, c.describe())
	}
	reasons := []string{}
	for _, version := range versions {
		m, err := r.Get(key, version)
		if err != nil {
			continue
		}
		parsed, _ := manifest.ParseVersion(version)
		rangeOK := true
		for _, c := range constraints {
			if !c.rng.Match(parsed) {
				rangeOK = false
				break
			}
		}
		if rangeOK {
			if reason := hostIncompatibility(m, host, hostAPI, hostRuntime); reason != "" {
				reasons = append(reasons, reason)
			}
		}
	}
	sort.Strings(reasons)
	if len(reasons) > 0 {
		return fmt.Sprintf("no compatible version of %q (available %v; %s; %s)", key, versions, strings.Join(parts, ", "), strings.Join(uniqueStrings(reasons), "; "))
	}
	return fmt.Sprintf("no version of %q satisfies constraints (%s; available %v)", key, strings.Join(parts, ", "), versions)
}

func requesters(constraints []constraint) string {
	out := make([]string, 0, len(constraints))
	for _, c := range constraints {
		out = append(out, c.requester)
	}
	return strings.Join(out, ", ")
}

func (r *Registry) checkConflicts(selected map[string]manifest.Manifest, host manifest.HostRequirements) []string {
	var issues []string
	for _, key := range sortedKeys(selected) {
		m := selected[key]
		for _, conflict := range m.Conflicts {
			rng := mustRange(conflict.Range)
			if target, ok := selected[conflict.Key]; ok {
				parsed, _ := manifest.ParseVersion(target.Version)
				if rng.Match(parsed) {
					issues = append(issues, fmt.Sprintf("pack %s@%s conflicts with %s %s (selected %s)", m.Key, m.Version, conflict.Key, rng.String(), target.Version))
				}
			}
			if activeVersion, ok := host.Active[conflict.Key]; ok {
				parsed, err := manifest.ParseVersion(activeVersion)
				if err == nil && rng.Match(parsed) {
					issues = append(issues, fmt.Sprintf("pack %s@%s conflicts with active %s@%s", m.Key, m.Version, conflict.Key, activeVersion))
				}
			}
		}
	}
	return issues
}

func detectCycles(selected map[string]manifest.Manifest) []string {
	state := map[string]int{}
	var issues []string
	var visit func(key string, path []string)
	visit = func(key string, path []string) {
		if state[key] == 1 {
			issues = append(issues, "dependency cycle: "+strings.Join(append(append([]string(nil), path...), key), " -> "))
			return
		}
		if state[key] == 2 {
			return
		}
		state[key] = 1
		m := selected[key]
		deps := make([]string, 0, len(m.Requires)+len(m.Optional))
		for _, dep := range m.Requires {
			deps = append(deps, dep.Key)
		}
		for _, dep := range m.Optional {
			if _, ok := selected[dep.Key]; ok {
				deps = append(deps, dep.Key)
			}
		}
		sort.Strings(deps)
		for _, dep := range deps {
			if _, ok := selected[dep]; ok {
				visit(dep, append(path, key))
			}
		}
		state[key] = 2
	}
	for _, key := range sortedKeys(selected) {
		visit(key, nil)
	}
	return issues
}

func topoOrder(selected map[string]manifest.Manifest) []string {
	visited := map[string]bool{}
	var order []string
	var visit func(key string)
	visit = func(key string) {
		if visited[key] {
			return
		}
		visited[key] = true
		m := selected[key]
		deps := make([]string, 0, len(m.Requires)+len(m.Optional))
		for _, dep := range m.Requires {
			deps = append(deps, dep.Key)
		}
		for _, dep := range m.Optional {
			deps = append(deps, dep.Key)
		}
		sort.Strings(deps)
		for _, dep := range deps {
			if _, ok := selected[dep]; ok {
				visit(dep)
			}
		}
		order = append(order, key)
	}
	for _, key := range sortedKeys(selected) {
		visit(key)
	}
	return order
}

func mustRange(raw string) manifest.Range {
	rng, _ := manifest.ParseRange(raw)
	return rng
}

func sortedKeys(selected map[string]manifest.Manifest) []string {
	keys := make([]string, 0, len(selected))
	for key := range selected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func compareVersionStrings(a, b string) int {
	va, _ := manifest.ParseVersion(a)
	vb, _ := manifest.ParseVersion(b)
	return manifest.CompareVersions(va, vb)
}

func sortConstraints(constraints []constraint) {
	sort.Slice(constraints, func(i, j int) bool {
		if constraints[i].key != constraints[j].key {
			return constraints[i].key < constraints[j].key
		}
		if constraints[i].requester != constraints[j].requester {
			return constraints[i].requester < constraints[j].requester
		}
		return constraints[i].rng.String() < constraints[j].rng.String()
	})
}

func sameConstraints(a, b []constraint) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].key != b[i].key || a[i].requester != b[i].requester || a[i].rng.String() != b[i].rng.String() {
			return false
		}
	}
	return true
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}
