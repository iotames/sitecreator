// Package release 构建可重现的不可变 Release Manifest、确定性 Bundle、人类审批与只追加审计。
package release

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/iotames/sitecreator/lib/quality/profile"
)

// SchemaVersion 是 Release Manifest 契约版本。
const SchemaVersion = "1.0.0"

// 审批身份与角色。
const (
	ActorHuman = "human"
	ActorAgent = "agent"

	RoleReleaseApprover = "release-approver"
)

var (
	ErrAgentCannotApprove     = errors.New("release: agent cannot approve a release")
	ErrQualityGateBlocked     = errors.New("release: quality gate is blocked")
	ErrQualityDigestMismatch  = errors.New("release: quality report digest does not match manifest")
	ErrReleaseDigestMismatch  = errors.New("release: release digest does not match manifest")
	ErrEnvironmentNotDeclared = errors.New("release: environment is not declared by manifest")
	ErrInvalidApproval        = errors.New("release: approval requires approver, role, actor kind and policy")
	ErrArtifactMismatch       = errors.New("release: artifact content does not match manifest")
	ErrPackageMismatch        = errors.New("release: bundle content does not match manifest")
	ErrReleaseNotFound        = errors.New("release: release not found")
	ErrApprovalNotFound       = errors.New("release: approval not found")
)

var validPath = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

// Artifact 是 Release 中的一个不可变文件。
type Artifact struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
	Size   int    `json:"size"`
}

// Manifest 是规范化 Release 描述，不含时间戳，因此同一输入可重现同一 Digest。
type Manifest struct {
	SchemaVersion       string            `json:"schema_version"`
	SourceCommit        string            `json:"source_commit"`
	PackSetDigest       string            `json:"pack_set_digest"`
	RuntimeVersion      string            `json:"runtime_version"`
	ComponentVersions   map[string]string `json:"component_versions,omitempty"`
	ContentDigest       string            `json:"content_digest"`
	ConfigDigest        string            `json:"config_digest"`
	QualityReportDigest string            `json:"quality_report_digest"`
	Environments        []string          `json:"environments"`
	Artifacts           []Artifact        `json:"artifacts"`
}

// Digest 返回 Manifest 的规范化 SHA-256。
func (m Manifest) Digest() string {
	clone := m
	clone.Artifacts = append([]Artifact(nil), m.Artifacts...)
	sort.Slice(clone.Artifacts, func(i, j int) bool { return clone.Artifacts[i].Path < clone.Artifacts[j].Path })
	clone.Environments = append([]string(nil), m.Environments...)
	sort.Strings(clone.Environments)
	raw, _ := json.Marshal(clone)
	return hashBytes(raw)
}

// Validate 校验清单完整性、路径安全与摘要格式。
func (m Manifest) Validate() error {
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("release: unsupported schema version %q", m.SchemaVersion)
	}
	required := map[string]string{
		"source_commit": m.SourceCommit, "pack_set_digest": m.PackSetDigest, "runtime_version": m.RuntimeVersion,
		"content_digest": m.ContentDigest, "config_digest": m.ConfigDigest, "quality_report_digest": m.QualityReportDigest,
	}
	for name, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("release: manifest requires %s", name)
		}
	}
	if len(m.Environments) == 0 {
		return errors.New("release: manifest requires at least one environment")
	}
	seenEnv := map[string]bool{}
	for _, env := range m.Environments {
		if strings.TrimSpace(env) == "" {
			return errors.New("release: environment name is empty")
		}
		if seenEnv[env] {
			return fmt.Errorf("release: duplicate environment %q", env)
		}
		seenEnv[env] = true
	}
	seenPath := map[string]bool{}
	for _, artifact := range m.Artifacts {
		if err := validateArtifactPath(artifact.Path); err != nil {
			return err
		}
		if seenPath[artifact.Path] {
			return fmt.Errorf("release: duplicate artifact path %q", artifact.Path)
		}
		seenPath[artifact.Path] = true
		if len(artifact.Digest) != 64 || artifact.Size < 0 {
			return fmt.Errorf("release: artifact %s has invalid digest or size", artifact.Path)
		}
	}
	return nil
}

func validateArtifactPath(path string) error {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") || !validPath.MatchString(path) {
		return fmt.Errorf("release: unsafe artifact path %q", path)
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("release: unsafe artifact path %q", path)
		}
	}
	return nil
}

// ManifestInput 是构建 Manifest 的输入。
type ManifestInput struct {
	SourceCommit        string
	PackSetDigest       string
	RuntimeVersion      string
	ComponentVersions   map[string]string
	ContentDigest       string
	ConfigDigest        string
	QualityReportDigest string
	Environments        []string
	Files               map[string][]byte
}

// BuildManifest 从输入文件生成规范化 Manifest；Artifacts 按路径排序。
func BuildManifest(in ManifestInput) (Manifest, error) {
	if len(in.Files) == 0 {
		return Manifest{}, errors.New("release: at least one artifact file is required")
	}
	paths := make([]string, 0, len(in.Files))
	for path := range in.Files {
		if err := validateArtifactPath(path); err != nil {
			return Manifest{}, err
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	artifacts := make([]Artifact, 0, len(paths))
	for _, path := range paths {
		content := in.Files[path]
		artifacts = append(artifacts, Artifact{Path: path, Digest: hashBytes(content), Size: len(content)})
	}
	manifest := Manifest{
		SchemaVersion: SchemaVersion, SourceCommit: in.SourceCommit, PackSetDigest: in.PackSetDigest,
		RuntimeVersion: in.RuntimeVersion, ComponentVersions: cloneStringMap(in.ComponentVersions),
		ContentDigest: in.ContentDigest, ConfigDigest: in.ConfigDigest,
		QualityReportDigest: in.QualityReportDigest, Environments: append([]string(nil), in.Environments...),
		Artifacts: artifacts,
	}
	sort.Strings(manifest.Environments)
	if err := manifest.Validate(); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// VerifyArtifacts 校验文件集合与 Manifest 完全一致。
func VerifyArtifacts(manifest Manifest, files map[string][]byte) error {
	if len(files) != len(manifest.Artifacts) {
		return ErrArtifactMismatch
	}
	for _, artifact := range manifest.Artifacts {
		content, ok := files[artifact.Path]
		if !ok {
			return fmt.Errorf("%w: missing %s", ErrArtifactMismatch, artifact.Path)
		}
		if len(content) != artifact.Size || hashBytes(content) != artifact.Digest {
			return fmt.Errorf("%w: %s", ErrArtifactMismatch, artifact.Path)
		}
	}
	return nil
}

// Package 生成确定性 zip Bundle（固定顺序与时间戳），并返回 Bundle Digest。
func Package(manifest Manifest, files map[string][]byte) ([]byte, string, error) {
	if err := manifest.Validate(); err != nil {
		return nil, "", err
	}
	if err := VerifyArtifacts(manifest, files); err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	fixedTime := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		return nil, "", err
	}
	entries := make([]struct {
		path string
		data []byte
	}, 0, len(files)+1)
	entries = append(entries, struct {
		path string
		data []byte
	}{path: "manifest.json", data: manifestJSON})
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		entries = append(entries, struct {
			path string
			data []byte
		}{path: path, data: files[path]})
	}
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.path, Method: zip.Deflate, Modified: fixedTime}
		target, err := writer.CreateHeader(header)
		if err != nil {
			return nil, "", err
		}
		if _, err := target.Write(entry.data); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), hashBytes(buf.Bytes()), nil
}

// VerifyPackage 在激活前校验 Bundle 内 manifest 与全部文件校验和。
func VerifyPackage(manifest Manifest, bundle []byte) error {
	reader, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		return fmt.Errorf("release: open bundle: %w", err)
	}
	files := map[string][]byte{}
	var packageManifest *Manifest
	for _, file := range reader.File {
		if file.Name == "manifest.json" {
			rc, err := file.Open()
			if err != nil {
				return err
			}
			raw, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				return err
			}
			var parsed Manifest
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return fmt.Errorf("release: decode bundled manifest: %w", err)
			}
			packageManifest = &parsed
			continue
		}
		if err := validateArtifactPath(file.Name); err != nil {
			return err
		}
		rc, err := file.Open()
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return err
		}
		files[file.Name] = raw
	}
	if packageManifest == nil || packageManifest.Digest() != manifest.Digest() {
		return ErrPackageMismatch
	}
	if err := VerifyArtifacts(manifest, files); err != nil {
		return err
	}
	return nil
}

// ApprovalRequest 是人工 Release 审批请求，必须携带完整质量报告。
type ApprovalRequest struct {
	ReleaseDigest string
	Environment   string
	Approver      string
	Role          string
	ActorKind     string
	Policy        string
	QualityReport profile.Report
	ApprovedAt    time.Time
}

// Approval 绑定精确 Release Digest、环境、质量报告与审批人。
type Approval struct {
	ReleaseDigest       string    `json:"release_digest"`
	Environment         string    `json:"environment"`
	Approver            string    `json:"approver"`
	Role                string    `json:"role"`
	ActorKind           string    `json:"actor_kind"`
	Policy              string    `json:"policy"`
	QualityReportDigest string    `json:"quality_report_digest"`
	ApprovedAt          time.Time `json:"approved_at"`
}

// Digest 返回审批记录摘要。
func (a Approval) Digest() string {
	raw, _ := json.Marshal(a)
	return hashBytes(raw)
}

// Event 是只追加的 Release 审计事件。
type Event struct {
	Type          string    `json:"type"`
	ReleaseDigest string    `json:"release_digest"`
	Environment   string    `json:"environment,omitempty"`
	Actor         string    `json:"actor,omitempty"`
	Role          string    `json:"role,omitempty"`
	Detail        string    `json:"detail,omitempty"`
	At            time.Time `json:"at"`
}

// Store 是 Release Manifest、人工审批与只追加审计事件的持久化端口。
// 设置后 Registry 写穿到 Store，并在构造时从 Store 恢复既有事实。
type Store interface {
	SaveManifest(ctx context.Context, manifest Manifest, at time.Time) error
	SaveApproval(ctx context.Context, approval Approval) error
	AppendReleaseEvent(ctx context.Context, event Event) error
	LoadManifests(ctx context.Context) ([]Manifest, error)
	LoadApprovals(ctx context.Context) ([]Approval, error)
	LoadEvents(ctx context.Context) ([]Event, error)
}

// BundleStore 存取不可变 Release Bundle（按内容寻址摘要）。
type BundleStore interface {
	SaveBundle(ctx context.Context, digest string, bundle []byte) error
	LoadBundle(ctx context.Context, digest string) ([]byte, error)
}

// Registry 是进程内 Release 与审批注册表（含只追加审计事件）。
type Registry struct {
	mu        sync.Mutex
	store     Store
	manifests map[string]Manifest
	approvals map[string]Approval
	events    []Event
	now       func() time.Time
}

// NewRegistry 创建进程内 Release 注册表。
func NewRegistry() *Registry {
	return &Registry{manifests: map[string]Manifest{}, approvals: map[string]Approval{}, now: time.Now}
}

// NewRegistryWithStore 创建以 Store 为持久化后端的注册表，并恢复既有 Manifest、审批与事件。
func NewRegistryWithStore(ctx context.Context, store Store) (*Registry, error) {
	if store == nil {
		return nil, errors.New("release: registry store is required")
	}
	manifests, err := store.LoadManifests(ctx)
	if err != nil {
		return nil, err
	}
	approvals, err := store.LoadApprovals(ctx)
	if err != nil {
		return nil, err
	}
	events, err := store.LoadEvents(ctx)
	if err != nil {
		return nil, err
	}
	registry := NewRegistry()
	registry.store = store
	for _, manifest := range manifests {
		registry.manifests[manifest.Digest()] = manifest
	}
	for _, approval := range approvals {
		registry.approvals[approvalKey(approval.ReleaseDigest, approval.Environment)] = approval
	}
	registry.events = append([]Event(nil), events...)
	return registry, nil
}

// Register 登记 Manifest；同一 Digest 重复登记幂等。
func (r *Registry) Register(manifest Manifest) (string, error) {
	if err := manifest.Validate(); err != nil {
		return "", err
	}
	digest := manifest.Digest()
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.manifests[digest]; ok {
		if existing.Digest() != digest {
			return "", errors.New("release: digest collision")
		}
		return digest, nil
	}
	now := r.now().UTC()
	event := Event{Type: "release.registered", ReleaseDigest: digest, At: now}
	if r.store != nil {
		if err := r.store.SaveManifest(context.Background(), manifest, now); err != nil {
			return "", err
		}
		if err := r.store.AppendReleaseEvent(context.Background(), event); err != nil {
			return "", err
		}
	}
	r.manifests[digest] = manifest
	r.events = append(r.events, event)
	return digest, nil
}

// Manifest 读取 Manifest。
func (r *Registry) Manifest(digest string) (Manifest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	manifest, ok := r.manifests[digest]
	if !ok {
		return Manifest{}, fmt.Errorf("%w: %s", ErrReleaseNotFound, digest)
	}
	return manifest, nil
}

// Approve 记录人工审批。Agent、质量门禁未通过、摘要不匹配或未声明环境都被拒绝。
func (r *Registry) Approve(request ApprovalRequest) (Approval, error) {
	if request.ActorKind != ActorHuman {
		return Approval{}, ErrAgentCannotApprove
	}
	if strings.TrimSpace(request.Approver) == "" || request.Role != RoleReleaseApprover || strings.TrimSpace(request.Policy) == "" {
		return Approval{}, ErrInvalidApproval
	}
	manifest, err := r.Manifest(request.ReleaseDigest)
	if err != nil {
		return Approval{}, err
	}
	if request.ReleaseDigest != manifest.Digest() {
		return Approval{}, ErrReleaseDigestMismatch
	}
	if !request.QualityReport.Gate.Passed {
		return Approval{}, ErrQualityGateBlocked
	}
	if request.QualityReport.Digest() != manifest.QualityReportDigest {
		return Approval{}, ErrQualityDigestMismatch
	}
	if !containsString(manifest.Environments, request.Environment) {
		return Approval{}, ErrEnvironmentNotDeclared
	}
	approvedAt := request.ApprovedAt
	if approvedAt.IsZero() {
		approvedAt = r.now()
	}
	approval := Approval{
		ReleaseDigest: request.ReleaseDigest, Environment: request.Environment, Approver: request.Approver,
		Role: request.Role, ActorKind: request.ActorKind, Policy: request.Policy,
		QualityReportDigest: request.QualityReport.Digest(), ApprovedAt: approvedAt.UTC(),
	}
	key := approvalKey(request.ReleaseDigest, request.Environment)
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.approvals[key]; ok && existing.Digest() == approval.Digest() {
		return existing, nil
	}
	event := Event{
		Type: "release.approved", ReleaseDigest: request.ReleaseDigest, Environment: request.Environment,
		Actor: request.Approver, Role: request.Role, Detail: "approval=" + approval.Digest(), At: approvedAt.UTC(),
	}
	if r.store != nil {
		if err := r.store.SaveApproval(context.Background(), approval); err != nil {
			return Approval{}, err
		}
		if err := r.store.AppendReleaseEvent(context.Background(), event); err != nil {
			return Approval{}, err
		}
	}
	r.approvals[key] = approval
	r.events = append(r.events, event)
	return approval, nil
}

// Approval 读取指定 Release 与环境的审批。
func (r *Registry) Approval(releaseDigest, environment string) (Approval, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	approval, ok := r.approvals[approvalKey(releaseDigest, environment)]
	if !ok {
		return Approval{}, fmt.Errorf("%w: %s in %s", ErrApprovalNotFound, releaseDigest, environment)
	}
	return approval, nil
}

// Events 返回只追加审计事件的副本。
func (r *Registry) Events() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event(nil), r.events...)
}

// Manifests 返回已登记的全部 Manifest（按 Digest 排序）。
func (r *Registry) Manifests() []Manifest {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Manifest, 0, len(r.manifests))
	for _, manifest := range r.manifests {
		out = append(out, manifest)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Digest() < out[j].Digest() })
	return out
}

// Approvals 返回指定 Release 的全部环境审批（按环境排序）。
func (r *Registry) Approvals(releaseDigest string) []Approval {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Approval, 0)
	for _, approval := range r.approvals {
		if approval.ReleaseDigest == releaseDigest {
			out = append(out, approval)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Environment < out[j].Environment })
	return out
}

// EventsFor 返回指定 Release 的只追加审计事件（按发生顺序）。
func (r *Registry) EventsFor(releaseDigest string) []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Event, 0)
	for _, event := range r.events {
		if event.ReleaseDigest == releaseDigest {
			out = append(out, event)
		}
	}
	return out
}

func approvalKey(releaseDigest, environment string) string {
	return releaseDigest + "|" + environment
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func cloneStringMap(source map[string]string) map[string]string {
	if len(source) == 0 {
		return nil
	}
	out := make(map[string]string, len(source))
	for key, value := range source {
		out[key] = value
	}
	return out
}

func hashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
