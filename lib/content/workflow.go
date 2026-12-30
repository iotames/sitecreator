package content

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// WorkflowState 是 Editorial 状态。
type WorkflowState string

const (
	StateDraft            WorkflowState = "draft"
	StateInReview         WorkflowState = "in_review"
	StateChangesRequested WorkflowState = "changes_requested"
	StateApproved         WorkflowState = "approved"
	StateScheduled        WorkflowState = "scheduled"
	StatePublished        WorkflowState = "published"
	StateArchived         WorkflowState = "archived"
)

// Role 是 Editorial 权限角色。
type Role string

const (
	RoleAuthor    Role = "author"
	RoleReviewer  Role = "reviewer"
	RoleApprover  Role = "approver"
	RolePublisher Role = "publisher"
)

// TransitionDef 是一条允许的状态迁移及可执行角色。
type TransitionDef struct {
	From  WorkflowState
	To    WorkflowState
	Roles []Role
}

// Workflow 是 Editorial 状态迁移 Manifest。
type Workflow struct {
	Transitions []TransitionDef
}

// DefaultWorkflow 返回默认 Editorial 状态机。
func DefaultWorkflow() Workflow {
	return Workflow{Transitions: []TransitionDef{
		{StateDraft, StateInReview, []Role{RoleAuthor}},
		{StateInReview, StateChangesRequested, []Role{RoleReviewer}},
		{StateInReview, StateApproved, []Role{RoleReviewer, RoleApprover}},
		{StateChangesRequested, StateInReview, []Role{RoleAuthor}},
		{StateApproved, StateScheduled, []Role{RolePublisher}},
		{StateApproved, StatePublished, []Role{RolePublisher}},
		{StateScheduled, StatePublished, []Role{RolePublisher}},
		{StateScheduled, StateApproved, []Role{RolePublisher}},
		{StatePublished, StateArchived, []Role{RolePublisher}},
		{StateApproved, StateChangesRequested, []Role{RoleReviewer}},
	}}
}

// Allowed 判定角色能否执行迁移。
func (w Workflow) Allowed(from, to WorkflowState, role Role) bool {
	for _, transition := range w.Transitions {
		if transition.From != from || transition.To != to {
			continue
		}
		for _, allowed := range transition.Roles {
			if allowed == role {
				return true
			}
		}
	}
	return false
}

// TransitionRecord 是不可变的状态迁移历史记录。
type TransitionRecord struct {
	EntryKey     string        `json:"entry_key"`
	From         WorkflowState `json:"from"`
	To           WorkflowState `json:"to"`
	Actor        string        `json:"actor"`
	Role         Role          `json:"role"`
	Reason       string        `json:"reason,omitempty"`
	ScheduledFor *time.Time    `json:"scheduled_for,omitempty"`
	At           time.Time     `json:"at"`
}

// ContentStore 是服务层需要的最小仓储契约（MemoryRepository 与 SQLite 仓储都满足）。
type ContentStore interface {
	GetEntry(ctx context.Context, scope Scope, key string) (Entry, error)
	GetRevision(ctx context.Context, scope Scope, key string, number int) (Revision, error)
	SetStatus(ctx context.Context, scope Scope, key string, expectedRevision int, status string, actor string) (Entry, error)
	ListEntries(ctx context.Context, scope Scope, filter ListFilter) ([]Entry, error)
}

// TransitionStore 是 Editorial 迁移历史的持久化端口。
type TransitionStore interface {
	AppendTransition(ctx context.Context, scope Scope, record TransitionRecord) error
	ListTransitions(ctx context.Context, scope Scope, entryKey string) ([]TransitionRecord, error)
}

// WorkflowService 执行并记录 Editorial 状态迁移；与 Build/Release 审批和 Deploy 分离。
type WorkflowService struct {
	mu       sync.Mutex
	repo     ContentStore
	workflow Workflow
	history  map[string][]TransitionRecord
	store    TransitionStore
	now      func() time.Time
}

// NewWorkflowService 创建工作流服务（进程内迁移历史）。
func NewWorkflowService(repo ContentStore, workflow Workflow) *WorkflowService {
	return &WorkflowService{repo: repo, workflow: workflow, history: make(map[string][]TransitionRecord), now: time.Now}
}

// NewWorkflowServiceWithStore 使用持久化迁移历史。
func NewWorkflowServiceWithStore(repo ContentStore, workflow Workflow, store TransitionStore) *WorkflowService {
	service := NewWorkflowService(repo, workflow)
	service.store = store
	return service
}

// Transition 校验角色与迁移合法性后追加迁移历史。
func (s *WorkflowService) Transition(ctx context.Context, scope Scope, entryKey string, to WorkflowState, actor string, role Role, reason string) (TransitionRecord, error) {
	return s.transition(ctx, scope, entryKey, to, actor, role, reason, nil)
}

func (s *WorkflowService) transition(ctx context.Context, scope Scope, entryKey string, to WorkflowState, actor string, role Role, reason string, scheduledFor *time.Time) (TransitionRecord, error) {
	if err := ctx.Err(); err != nil {
		return TransitionRecord{}, err
	}
	if actor == "" {
		return TransitionRecord{}, fmt.Errorf("%w: actor is required", ErrInvalid)
	}
	entry, err := s.repo.GetEntry(ctx, scope, entryKey)
	if err != nil {
		return TransitionRecord{}, err
	}
	from := WorkflowState(entry.Status)
	if !s.workflow.Allowed(from, to, role) {
		return TransitionRecord{}, fmt.Errorf("%w: role %q cannot move %q from %s to %s", ErrTransitionDenied, role, entryKey, from, to)
	}
	if to == StateScheduled && scheduledFor == nil {
		return TransitionRecord{}, fmt.Errorf("%w: scheduled transition requires a time", ErrInvalid)
	}
	if _, err := s.repo.SetStatus(ctx, scope, entryKey, entry.CurrentRevision, string(to), actor); err != nil {
		return TransitionRecord{}, err
	}
	record := TransitionRecord{EntryKey: entryKey, From: from, To: to, Actor: actor, Role: role, Reason: reason, ScheduledFor: scheduledFor, At: s.now().UTC()}
	if s.store != nil {
		if err := s.store.AppendTransition(ctx, scope, record); err != nil {
			return TransitionRecord{}, err
		}
		return record, nil
	}
	key := scope.key() + "|" + entryKey
	s.mu.Lock()
	s.history[key] = append(s.history[key], record)
	s.mu.Unlock()
	return record, nil
}

// Schedule 设定定时发布；到点前内容状态为 scheduled，不等于已发布。
func (s *WorkflowService) Schedule(ctx context.Context, scope Scope, entryKey, actor string, role Role, at time.Time, reason string) (TransitionRecord, error) {
	if at.IsZero() {
		return TransitionRecord{}, fmt.Errorf("%w: schedule time is required", ErrInvalid)
	}
	return s.transition(ctx, scope, entryKey, StateScheduled, actor, role, reason, &at)
}

// PublishDue 把到期的 scheduled 内容发布，并写入不可变历史。
func (s *WorkflowService) PublishDue(ctx context.Context, scope Scope, now time.Time) ([]TransitionRecord, error) {
	entries, err := s.repo.ListEntries(ctx, scope, ListFilter{Status: string(StateScheduled)})
	if err != nil {
		return nil, err
	}
	var published []TransitionRecord
	for _, entry := range entries {
		history := s.History(scope, entry.Key)
		var due *time.Time
		if len(history) > 0 {
			last := history[len(history)-1]
			if last.To == StateScheduled {
				due = last.ScheduledFor
			}
		}
		if due == nil || now.Before(*due) {
			continue
		}
		record, err := s.Transition(ctx, scope, entry.Key, StatePublished, "scheduler", RolePublisher, "scheduled publish")
		if err != nil {
			return published, err
		}
		published = append(published, record)
	}
	return published, nil
}

// History 返回 Entry 的只追加迁移历史。
func (s *WorkflowService) History(scope Scope, entryKey string) []TransitionRecord {
	if s.store != nil {
		items, err := s.store.ListTransitions(context.Background(), scope, entryKey)
		if err != nil {
			return nil
		}
		return items
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.history[scope.key()+"|"+entryKey]
	out := make([]TransitionRecord, len(items))
	copy(out, items)
	return out
}
