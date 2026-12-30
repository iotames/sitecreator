package experience

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Actor 是治理动作的发起者。只有获授权的人类能批准 Blueprint。
type Actor struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Roles []string `json:"roles,omitempty"`
}

// Actor 类型。
const (
	ActorHuman  = "human"
	ActorAgent  = "agent"
	ActorSystem = "system"
)

// RoleBlueprintApprover 是批准 Blueprint 所需的人类角色。
const RoleBlueprintApprover = "blueprint-approver"

// 治理错误。
var (
	ErrApprovalDenied  = errors.New("experience: approval denied")
	ErrDigestMismatch  = errors.New("experience: digest does not match candidate version")
	ErrDecisionInvalid = errors.New("experience: unsupported review decision")
)

// ReviewDecision 是审查结果。
type ReviewDecision string

const (
	DecisionApprove        ReviewDecision = "approve"
	DecisionReject         ReviewDecision = "reject"
	DecisionRequestChanges ReviewDecision = "request_changes"
	DecisionComment        ReviewDecision = "comment"
)

// GovernanceRecord 是只追加的审查/审批记录。
type GovernanceRecord struct {
	ID            string         `json:"id"`
	ProjectKey    string         `json:"project_key"`
	ExperienceKey string         `json:"experience_key"`
	Version       int            `json:"version"`
	Digest        string         `json:"digest"`
	Decision      ReviewDecision `json:"decision"`
	Actor         Actor          `json:"actor"`
	Reason        string         `json:"reason,omitempty"`
	PolicyVersion string         `json:"policy_version"`
	CreatedAt     time.Time      `json:"created_at"`
}

// CanApproveBlueprint 判定 actor 是否可批准：必须是已授权的人类。
func CanApproveBlueprint(actor Actor) bool {
	if actor.Kind != ActorHuman || strings.TrimSpace(actor.ID) == "" {
		return false
	}
	for _, role := range actor.Roles {
		if role == RoleBlueprintApprover {
			return true
		}
	}
	return false
}

// GovernanceStore 是 Blueprint 治理记录的持久化端口（只追加）。
type GovernanceStore interface {
	NextGovernanceSequence(ctx context.Context) (int, error)
	AppendGovernance(ctx context.Context, record GovernanceRecord) error
	ListGovernance(ctx context.Context, projectKey, experienceKey string) ([]GovernanceRecord, error)
}

// BlueprintGovernance 记录只追加的审查与审批，并校验审批绑定精确版本与 Digest。
type BlueprintGovernance struct {
	mu      sync.Mutex
	repo    BlueprintRepository
	store   GovernanceStore
	records map[string][]GovernanceRecord
	now     func() time.Time
	seq     int
}

// NewBlueprintGovernance 创建治理服务（进程内历史）。
func NewBlueprintGovernance(repo BlueprintRepository) *BlueprintGovernance {
	return &BlueprintGovernance{repo: repo, records: make(map[string][]GovernanceRecord), now: time.Now}
}

// NewBlueprintGovernanceWithStore 使用持久化治理历史。
func NewBlueprintGovernanceWithStore(repo BlueprintRepository, store GovernanceStore) *BlueprintGovernance {
	service := NewBlueprintGovernance(repo)
	service.store = store
	return service
}

// Review 追加一条审查记录。approve 决定要求人类具备 blueprint-approver 角色。
func (g *BlueprintGovernance) Review(ctx context.Context, actor Actor, projectKey, experienceKey string, version int, digest string, decision ReviewDecision, reason, policyVersion string) (GovernanceRecord, error) {
	if err := ctx.Err(); err != nil {
		return GovernanceRecord{}, err
	}
	switch decision {
	case DecisionApprove, DecisionReject, DecisionRequestChanges, DecisionComment:
	default:
		return GovernanceRecord{}, fmt.Errorf("%w: %q", ErrDecisionInvalid, decision)
	}
	item, err := g.repo.Get(ctx, projectKey, experienceKey, version)
	if err != nil {
		return GovernanceRecord{}, err
	}
	if digest != item.Digest {
		return GovernanceRecord{}, fmt.Errorf("%w: version %d", ErrDigestMismatch, version)
	}
	if decision == DecisionApprove {
		if !CanApproveBlueprint(actor) {
			return GovernanceRecord{}, fmt.Errorf("%w: actor %q kind %q", ErrApprovalDenied, actor.ID, actor.Kind)
		}
	}
	if strings.TrimSpace(actor.ID) == "" {
		return GovernanceRecord{}, fmt.Errorf("%w: actor id is required", ErrApprovalDenied)
	}
	if strings.TrimSpace(policyVersion) == "" {
		policyVersion = "1"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return GovernanceRecord{}, err
	}
	var seq int
	if g.store != nil {
		next, err := g.store.NextGovernanceSequence(ctx)
		if err != nil {
			return GovernanceRecord{}, err
		}
		seq = next
	} else {
		g.seq++
		seq = g.seq
	}
	record := GovernanceRecord{
		ID:            fmt.Sprintf("bg-%d", seq),
		ProjectKey:    projectKey,
		ExperienceKey: experienceKey,
		Version:       version,
		Digest:        item.Digest,
		Decision:      decision,
		Actor:         actor,
		Reason:        reason,
		PolicyVersion: policyVersion,
		CreatedAt:     g.now().UTC(),
	}
	if g.store != nil {
		if err := g.store.AppendGovernance(ctx, record); err != nil {
			return GovernanceRecord{}, err
		}
		return record, nil
	}
	key := blueprintRepoKey(projectKey, experienceKey)
	g.records[key] = append(g.records[key], record)
	return record, nil
}

// Records 返回某个 Experience 的只追加治理历史。
func (g *BlueprintGovernance) Records(projectKey, experienceKey string) []GovernanceRecord {
	if g.store != nil {
		items, err := g.store.ListGovernance(context.Background(), projectKey, experienceKey)
		if err != nil {
			return nil
		}
		return items
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	items := g.records[blueprintRepoKey(projectKey, experienceKey)]
	out := make([]GovernanceRecord, len(items))
	copy(out, items)
	return out
}

// IsApproved 只有对精确版本与 Digest 存在 approve 记录才算已批准。
func (g *BlueprintGovernance) IsApproved(projectKey, experienceKey string, version int, digest string) bool {
	for _, record := range g.Records(projectKey, experienceKey) {
		if record.Version == version && record.Digest == digest && record.Decision == DecisionApprove {
			return true
		}
	}
	return false
}

// ReviewSummary 把未解决假设、缺失证据与已批准事实分开呈现。
type ReviewSummary struct {
	Version               BlueprintVersion   `json:"version"`
	Warnings              []Warning          `json:"warnings,omitempty"`
	UnresolvedAssumptions []Evidence         `json:"unresolved_assumptions,omitempty"`
	MissingEvidence       []string           `json:"missing_evidence,omitempty"`
	Approved              bool               `json:"approved"`
	History               []GovernanceRecord `json:"history,omitempty"`
}

// Summary 生成指定版本的审查摘要。
func (g *BlueprintGovernance) Summary(ctx context.Context, projectKey, experienceKey string, version int, catalog *Catalog) (ReviewSummary, error) {
	item, err := g.repo.Get(ctx, projectKey, experienceKey, version)
	if err != nil {
		return ReviewSummary{}, err
	}
	report := item.Blueprint.Report(catalog)
	summary := ReviewSummary{
		Version:               item,
		Warnings:              report.Warnings,
		UnresolvedAssumptions: item.Blueprint.Assumptions(),
		MissingEvidence:       missingEvidence(item.Blueprint),
		Approved:              g.IsApproved(projectKey, experienceKey, version, item.Digest),
		History:               g.Records(projectKey, experienceKey),
	}
	return summary, nil
}

func missingEvidence(b Blueprint) []string {
	var missing []string
	for _, audience := range b.Audiences {
		if len(audience.Evidence) == 0 {
			missing = append(missing, "audiences."+audience.Key)
		}
	}
	for _, journey := range b.Journeys {
		if len(journey.Evidence) == 0 {
			missing = append(missing, "journeys."+journey.Key)
		}
	}
	if b.DesignSystem != nil && len(b.DesignSystem.Evidence) == 0 {
		missing = append(missing, "design_system")
	}
	return missing
}
