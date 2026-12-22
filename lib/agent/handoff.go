package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type HandoffStatus string

const (
	HandoffPending   HandoffStatus = "pending"
	HandoffCompleted HandoffStatus = "completed"
	HandoffFailed    HandoffStatus = "failed"
	HandoffCancelled HandoffStatus = "cancelled"
)

type HandoffArtifact struct {
	Path   string `json:"path"`
	Commit string `json:"commit,omitempty"`
	Ref    string `json:"ref,omitempty"`
}

// HandoffContext is a durable work-transfer record, not merely a prompt summary.
type HandoffContext struct {
	Goal              string            `json:"goal"`
	CurrentStatus     string            `json:"current_status"`
	CompletedWork     []string          `json:"completed_work,omitempty"`
	RemainingWork     []string          `json:"remaining_work,omitempty"`
	Artifacts         []HandoffArtifact `json:"artifacts,omitempty"`
	Decisions         []string          `json:"decisions,omitempty"`
	Blockers          []string          `json:"blockers,omitempty"`
	LastVerifiedTests []string          `json:"last_verified_tests,omitempty"`
	ContextSnapshot   string            `json:"context_snapshot,omitempty"`
}

func (c HandoffContext) Validate() error {
	if strings.TrimSpace(c.Goal) == "" {
		return fmt.Errorf("agent: handoff goal is required")
	}
	for i, artifact := range c.Artifacts {
		if strings.TrimSpace(artifact.Path) == "" && strings.TrimSpace(artifact.Ref) == "" {
			return fmt.Errorf("agent: handoff artifact %d requires a path or reference", i)
		}
	}
	return nil
}

type AgentHandoff struct {
	ID             string         `json:"id"`
	ProjectID      string         `json:"project_id"`
	SessionID      string         `json:"session_id"`
	FromExecutor   string         `json:"from_executor"`
	ToExecutor     string         `json:"to_executor"`
	Reason         string         `json:"reason"`
	ActorKind      EventActorKind `json:"actor_kind"`
	ActorID        string         `json:"actor_id"`
	Status         HandoffStatus  `json:"status"`
	Context        HandoffContext `json:"context"`
	CreatedAt      time.Time      `json:"created_at"`
	CompletedAt    *time.Time     `json:"completed_at,omitempty"`
}

func (h AgentHandoff) Validate() error {
	if strings.TrimSpace(h.ID) == "" || strings.TrimSpace(h.ProjectID) == "" || strings.TrimSpace(h.SessionID) == "" {
		return fmt.Errorf("agent: handoff id, project id and session id are required")
	}
	if strings.TrimSpace(h.FromExecutor) == "" || strings.TrimSpace(h.ToExecutor) == "" {
		return fmt.Errorf("agent: handoff source and target executors are required")
	}
	if h.FromExecutor == h.ToExecutor {
		return fmt.Errorf("agent: handoff source and target executors must differ")
	}
	if strings.TrimSpace(h.Reason) == "" {
		return fmt.Errorf("agent: handoff reason is required")
	}
	switch h.ActorKind {
	case EventActorHuman, EventActorAgent, EventActorSystem:
	default:
		return fmt.Errorf("agent: invalid handoff actor kind %q", h.ActorKind)
	}
	if strings.TrimSpace(h.ActorID) == "" {
		return fmt.Errorf("agent: handoff actor id is required")
	}
	if h.Status != "" && h.Status != HandoffPending {
		return fmt.Errorf("agent: a new handoff must be pending")
	}
	if err := h.Context.Validate(); err != nil {
		return err
	}
	return nil
}

const MaxAgentHandoffContextBytes = 256 * 1024

func (h AgentHandoff) ContextJSON() (json.RawMessage, error) {
	data, err := json.Marshal(h.Context)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxAgentHandoffContextBytes {
		return nil, fmt.Errorf("agent: handoff context exceeds %d bytes", MaxAgentHandoffContextBytes)
	}
	return json.RawMessage(data), nil
}
