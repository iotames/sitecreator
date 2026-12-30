package agent

import (
	"context"
	"errors"
)

var (
	ErrNotFound = errors.New("agent: record not found")
	ErrConflict = errors.New("agent: state conflict")
)

// ProfileRepository persists project-scoped Agent role and executor configuration.
type ProfileRepository interface {
	CreateProfile(context.Context, AgentProfile) error
	GetProfile(ctx context.Context, projectID, profileID string) (AgentProfile, error)
	ListProfiles(ctx context.Context, projectID string) ([]AgentProfile, error)
}

// SessionRepository persists platform-owned session identity and lifecycle.
type SessionRepository interface {
	CreateSession(context.Context, AgentSession, AgentEventDraft) (AgentEvent, error)
	GetSession(ctx context.Context, projectID, sessionID string) (AgentSession, error)
	ListSessions(ctx context.Context, projectID string) ([]AgentSession, error)
	TransitionSession(ctx context.Context, projectID, sessionID string, expected, next SessionStatus, summary string, event AgentEventDraft) (AgentEvent, error)
}

// EventRepository appends immutable events. Sequence allocation is owned by the store.
type EventRepository interface {
	AppendEvent(context.Context, AgentEventDraft) (AgentEvent, error)
	ListEvents(ctx context.Context, projectID, sessionID string, afterSequence int64, limit int) ([]AgentEvent, error)
	ListEventsByCorrelationID(ctx context.Context, projectID, sessionID, correlationID string, limit int) ([]AgentEvent, error)
}

// CheckpointRepository stores versioned state projections tied to an exact event sequence.
type CheckpointRepository interface {
	SaveCheckpoint(context.Context, AgentCheckpoint) error
	GetLatestCheckpoint(ctx context.Context, projectID, sessionID string, atOrBeforeSequence int64) (AgentCheckpoint, error)
}

// HandoffRepository persists explicit executor transfer and its completion event atomically.
type HandoffRepository interface {
	CreateHandoff(context.Context, AgentHandoff) (AgentHandoff, AgentEvent, error)
	GetHandoff(ctx context.Context, projectID, handoffID string) (AgentHandoff, error)
	ListHandoffs(ctx context.Context, projectID, sessionID string) ([]AgentHandoff, error)
	CompleteHandoff(ctx context.Context, projectID, handoffID string) (AgentHandoff, AgentEvent, error)
}

// TaskLinkRepository connects EasyAdmin's durable task to the owning Agent session.
// It enforces one active task per session and records every task-link transition as an event.
type TaskLinkRepository interface {
	CreateTaskLink(context.Context, AgentTaskLink) error
	GetTaskLinkByTaskNo(ctx context.Context, taskNo string) (AgentTaskLink, error)
	ListTaskLinks(ctx context.Context, projectID, sessionID string, limit int) ([]AgentTaskLink, error)
	TransitionTaskLink(ctx context.Context, projectID, taskNo string, expected, next AgentTaskLinkStatus) error
	RecoverInterruptedTaskLinks(context.Context) ([]AgentTaskLink, error)
}

// AgentRepository is the aggregate persistence port used by SiteCreator application services.
type AgentRepository interface {
	ProfileRepository
	SessionRepository
	EventRepository
	CheckpointRepository
	HandoffRepository
	TaskLinkRepository
	ToolExecutionRepository
	ToolPolicyAuditRepository
	ToolApprovalRepository
}
