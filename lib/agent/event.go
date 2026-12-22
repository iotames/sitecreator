package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	MaxAgentEventPayloadBytes = 256 * 1024
	MaxAgentCheckpointBytes   = 4 * 1024 * 1024
)

type EventActorKind string

const (
	EventActorHuman  EventActorKind = "human"
	EventActorAgent  EventActorKind = "agent"
	EventActorSystem EventActorKind = "system"
	EventActorTool   EventActorKind = "tool"
)

// AgentEventDraft is the caller-provided part of an event. Sequence is assigned by
// EventRepository inside the same transaction that inserts the event.
type AgentEventDraft struct {
	ID            string          `json:"id"`
	ProjectID     string          `json:"project_id"`
	SessionID     string          `json:"session_id"`
	EventType     string          `json:"event_type"`
	SchemaVersion int             `json:"schema_version"`
	ActorKind     EventActorKind  `json:"actor_kind"`
	ActorID       string          `json:"actor_id"`
	CorrelationID string          `json:"correlation_id,omitempty"`
	CausationID   string          `json:"causation_id,omitempty"`
	Payload       json.RawMessage `json:"payload"`
	OccurredAt    time.Time       `json:"occurred_at"`
}

// AgentEvent is an immutable normalized event with a store-assigned session sequence.
type AgentEvent struct {
	AgentEventDraft
	Sequence  int64     `json:"sequence"`
	CreatedAt time.Time `json:"created_at"`
}

func (e AgentEventDraft) Validate() error {
	if strings.TrimSpace(e.ID) == "" || strings.TrimSpace(e.ProjectID) == "" || strings.TrimSpace(e.SessionID) == "" {
		return fmt.Errorf("agent: event id, project id and session id are required")
	}
	if !validEventType(e.EventType) {
		return fmt.Errorf("agent: invalid event type %q", e.EventType)
	}
	if e.SchemaVersion < 1 {
		return fmt.Errorf("agent: event schema version must be positive")
	}
	switch e.ActorKind {
	case EventActorHuman, EventActorAgent, EventActorSystem, EventActorTool:
	default:
		return fmt.Errorf("agent: invalid event actor kind %q", e.ActorKind)
	}
	if strings.TrimSpace(e.ActorID) == "" {
		return fmt.Errorf("agent: event actor id is required")
	}
	if len(e.Payload) > MaxAgentEventPayloadBytes {
		return fmt.Errorf("agent: event payload exceeds %d bytes", MaxAgentEventPayloadBytes)
	}
	if len(e.Payload) > 0 && !json.Valid(e.Payload) {
		return fmt.Errorf("agent: event payload must be valid JSON")
	}
	return nil
}

func validEventType(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !validStableKey(part) || strings.Contains(part, ".") {
			return false
		}
	}
	return true
}

type AgentCheckpoint struct {
	ID            string          `json:"id"`
	ProjectID     string          `json:"project_id"`
	SessionID     string          `json:"session_id"`
	Sequence      int64           `json:"sequence"`
	SchemaVersion int             `json:"schema_version"`
	Summary       string          `json:"summary,omitempty"`
	State         json.RawMessage `json:"state"`
	CreatedAt     time.Time       `json:"created_at"`
}

func (c AgentCheckpoint) Validate() error {
	if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.ProjectID) == "" || strings.TrimSpace(c.SessionID) == "" {
		return fmt.Errorf("agent: checkpoint id, project id and session id are required")
	}
	if c.Sequence < 0 || c.SchemaVersion < 1 {
		return fmt.Errorf("agent: checkpoint sequence cannot be negative and schema version must be positive")
	}
	if len(c.State) == 0 || !json.Valid(c.State) {
		return fmt.Errorf("agent: checkpoint state must be valid JSON")
	}
	if len(c.State) > MaxAgentCheckpointBytes {
		return fmt.Errorf("agent: checkpoint state exceeds %d bytes", MaxAgentCheckpointBytes)
	}
	return nil
}
