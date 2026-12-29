package experience

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

// VersionStatus 是 Blueprint 候选版本的状态；候选不可变，状态由独立审批事实推导。
type VersionStatus string

const (
	VersionCandidate  VersionStatus = "candidate"
	VersionApproved   VersionStatus = "approved"
	VersionRejected   VersionStatus = "rejected"
	VersionSuperseded VersionStatus = "superseded"
)

// 仓储错误。
var (
	ErrBlueprintNotFound  = errors.New("experience: blueprint version not found")
	ErrBlueprintDuplicate = errors.New("experience: blueprint candidate is identical to latest version")
)

// BlueprintVersion 是不可变的 Blueprint 候选版本。
type BlueprintVersion struct {
	ProjectKey    string        `json:"project_key"`
	ExperienceKey string        `json:"experience_key"`
	Version       int           `json:"version"`
	Digest        string        `json:"digest"`
	Status        VersionStatus `json:"status"`
	Blueprint     Blueprint     `json:"blueprint"`
	CreatedAt     time.Time     `json:"created_at"`
	CreatedBy     string        `json:"created_by"`
	FromVersion   int           `json:"from_version,omitempty"`
	Note          string        `json:"note,omitempty"`
}

// CandidateInput 是创建候选版本的输入。
type CandidateInput struct {
	Blueprint   Blueprint
	CreatedBy   string
	FromVersion int
	Note        string
}

// BlueprintRepository 是 Blueprint 版本的仓储端口。
type BlueprintRepository interface {
	CreateCandidate(ctx context.Context, input CandidateInput) (BlueprintVersion, error)
	Get(ctx context.Context, projectKey, experienceKey string, version int) (BlueprintVersion, error)
	Latest(ctx context.Context, projectKey, experienceKey string) (BlueprintVersion, error)
	List(ctx context.Context, projectKey, experienceKey string) ([]BlueprintVersion, error)
}

// MemoryRepository 是进程内 Blueprint 版本仓储，用于测试和本地候选管理。
type MemoryRepository struct {
	mu      sync.Mutex
	catalog *Catalog
	items   map[string][]BlueprintVersion
	now     func() time.Time
}

// NewMemoryRepository 创建内存仓储；catalog 为空时使用内置目录。
func NewMemoryRepository(catalog *Catalog) *MemoryRepository {
	if catalog == nil {
		catalog = BuiltinCatalog()
	}
	return &MemoryRepository{catalog: catalog, items: make(map[string][]BlueprintVersion), now: time.Now}
}

func blueprintRepoKey(projectKey, experienceKey string) string {
	return projectKey + "/" + experienceKey
}

// CreateCandidate 校验 Schema 与业务完整性后追加一个新的不可变版本。
func (r *MemoryRepository) CreateCandidate(ctx context.Context, input CandidateInput) (BlueprintVersion, error) {
	if err := ctx.Err(); err != nil {
		return BlueprintVersion{}, err
	}
	if err := input.Blueprint.ValidateSchema(); err != nil {
		return BlueprintVersion{}, err
	}
	if err := input.Blueprint.Validate(r.catalog); err != nil {
		return BlueprintVersion{}, err
	}
	digest, err := input.Blueprint.Digest()
	if err != nil {
		return BlueprintVersion{}, err
	}
	key := blueprintRepoKey(input.Blueprint.ProjectKey, input.Blueprint.ExperienceKey)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return BlueprintVersion{}, err
	}
	versions := r.items[key]
	if len(versions) > 0 && versions[len(versions)-1].Digest == digest {
		return BlueprintVersion{}, ErrBlueprintDuplicate
	}
	version := BlueprintVersion{
		ProjectKey:    input.Blueprint.ProjectKey,
		ExperienceKey: input.Blueprint.ExperienceKey,
		Version:       len(versions) + 1,
		Digest:        digest,
		Status:        VersionCandidate,
		Blueprint:     cloneBlueprint(input.Blueprint),
		CreatedAt:     r.now().UTC(),
		CreatedBy:     input.CreatedBy,
		FromVersion:   input.FromVersion,
		Note:          input.Note,
	}
	r.items[key] = append(versions, version)
	return cloneVersion(version), nil
}

// Get 返回指定版本。
func (r *MemoryRepository) Get(ctx context.Context, projectKey, experienceKey string, version int) (BlueprintVersion, error) {
	if err := ctx.Err(); err != nil {
		return BlueprintVersion{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	versions := r.items[blueprintRepoKey(projectKey, experienceKey)]
	for _, item := range versions {
		if item.Version == version {
			return cloneVersion(item), nil
		}
	}
	return BlueprintVersion{}, fmt.Errorf("%w: %s/%s v%d", ErrBlueprintNotFound, projectKey, experienceKey, version)
}

// Latest 返回最新候选版本。
func (r *MemoryRepository) Latest(ctx context.Context, projectKey, experienceKey string) (BlueprintVersion, error) {
	if err := ctx.Err(); err != nil {
		return BlueprintVersion{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	versions := r.items[blueprintRepoKey(projectKey, experienceKey)]
	if len(versions) == 0 {
		return BlueprintVersion{}, fmt.Errorf("%w: %s/%s", ErrBlueprintNotFound, projectKey, experienceKey)
	}
	return cloneVersion(versions[len(versions)-1]), nil
}

// List 按版本号升序返回所有版本。
func (r *MemoryRepository) List(ctx context.Context, projectKey, experienceKey string) ([]BlueprintVersion, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	versions := r.items[blueprintRepoKey(projectKey, experienceKey)]
	out := make([]BlueprintVersion, 0, len(versions))
	for _, item := range versions {
		out = append(out, cloneVersion(item))
	}
	return out, nil
}

func cloneBlueprint(b Blueprint) Blueprint {
	raw, err := json.Marshal(b)
	if err != nil {
		return b
	}
	var out Blueprint
	if err := json.Unmarshal(raw, &out); err != nil {
		return b
	}
	return out
}

func cloneVersion(v BlueprintVersion) BlueprintVersion {
	v.Blueprint = cloneBlueprint(v.Blueprint)
	return v
}
