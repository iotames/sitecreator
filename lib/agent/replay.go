package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SessionProjection is the rebuildable session state derived from lifecycle events.
// A checkpoint may persist this structure alongside any additional context snapshot.
type SessionProjection struct {
	ProjectID      string        `json:"project_id"`
	SessionID      string        `json:"session_id"`
	ProfileID      string        `json:"profile_id"`
	ExecutorKey    string        `json:"executor_key"`
	Status         SessionStatus `json:"status"`
	ContextVersion int64         `json:"context_version"`
	Summary        string        `json:"summary,omitempty"`
	LastSequence   int64         `json:"last_sequence"`
}

// ReplaySession rebuilds the session projection from a complete event stream or from
// a checkpoint plus the contiguous events following that checkpoint. It rejects gaps,
// wrong scopes and invalid lifecycle transitions instead of silently skipping history.
func ReplaySession(checkpoint *AgentCheckpoint, events []AgentEvent) (SessionProjection, error) {
	var projection SessionProjection
	expectedSequence := int64(0)

	if checkpoint != nil {
		if err := checkpoint.Validate(); err != nil {
			return projection, fmt.Errorf("agent: invalid session checkpoint: %w", err)
		}
		if err := json.Unmarshal(checkpoint.State, &projection); err != nil {
			return projection, fmt.Errorf("agent: decode session checkpoint: %w", err)
		}
		if projection.ProjectID != checkpoint.ProjectID || projection.SessionID != checkpoint.SessionID ||
			projection.LastSequence != checkpoint.Sequence || projection.LastSequence < 0 ||
			projection.ContextVersion < 1 || projection.ExecutorKey == "" ||
			!validSessionStatus(projection.Status) {
			return SessionProjection{}, fmt.Errorf("agent: checkpoint projection does not match checkpoint identity or sequence")
		}
		expectedSequence = checkpoint.Sequence
	}

	for _, event := range events {
		if err := event.AgentEventDraft.Validate(); err != nil {
			return SessionProjection{}, fmt.Errorf("agent: invalid event at sequence %d: %w", event.Sequence, err)
		}
		if event.Sequence != expectedSequence+1 {
			return SessionProjection{}, fmt.Errorf("agent: event sequence gap: got %d, want %d", event.Sequence, expectedSequence+1)
		}
		if projection.SessionID == "" {
			if event.EventType != "session.started" || event.Sequence != 1 {
				return SessionProjection{}, fmt.Errorf("agent: event stream must begin with session.started at sequence 1")
			}
			projection.ProjectID = event.ProjectID
			projection.SessionID = event.SessionID
		} else if event.ProjectID != projection.ProjectID || event.SessionID != projection.SessionID {
			return SessionProjection{}, fmt.Errorf("agent: event stream contains a different project or session")
		}

		switch event.EventType {
		case "session.started":
			if event.Sequence != 1 || projection.ProfileID != "" {
				return SessionProjection{}, fmt.Errorf("agent: duplicate or misplaced session.started event")
			}
			var payload struct {
				ProfileID      string        `json:"profile_id"`
				ExecutorKey    string        `json:"executor_key"`
				Status         SessionStatus `json:"status"`
				ContextVersion int64         `json:"context_version"`
				Summary        string        `json:"summary"`
			}
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				return SessionProjection{}, fmt.Errorf("agent: decode session.started payload: %w", err)
			}
			if payload.ProfileID == "" || payload.ExecutorKey == "" || payload.Status != SessionActive || payload.ContextVersion < 1 {
				return SessionProjection{}, fmt.Errorf("agent: session.started payload is incomplete")
			}
			projection.ProfileID = payload.ProfileID
			projection.ExecutorKey = payload.ExecutorKey
			projection.Status = payload.Status
			projection.ContextVersion = payload.ContextVersion
			projection.Summary = payload.Summary
		case "handoff.requested":
			if projection.Status != SessionActive {
				return SessionProjection{}, fmt.Errorf("agent: handoff requested while session is not active")
			}
			var payload struct {
				FromExecutor string `json:"from_executor"`
			}
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				return SessionProjection{}, fmt.Errorf("agent: decode handoff.requested payload: %w", err)
			}
			if payload.FromExecutor == "" || payload.FromExecutor != projection.ExecutorKey {
				return SessionProjection{}, fmt.Errorf("agent: handoff source does not match session executor")
			}
			projection.Status = SessionWaiting
		case "handoff.completed":
			if projection.Status != SessionWaiting {
				return SessionProjection{}, fmt.Errorf("agent: handoff completed while session is not waiting")
			}
			var payload struct {
				FromExecutor string `json:"from_executor"`
				ToExecutor   string `json:"to_executor"`
			}
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				return SessionProjection{}, fmt.Errorf("agent: decode handoff.completed payload: %w", err)
			}
			if payload.FromExecutor != projection.ExecutorKey || payload.ToExecutor == "" || payload.ToExecutor == payload.FromExecutor {
				return SessionProjection{}, fmt.Errorf("agent: handoff executor transition is invalid")
			}
			projection.ExecutorKey = payload.ToExecutor
			projection.Status = SessionActive
			projection.ContextVersion++
		default:
			if strings.HasPrefix(event.EventType, "session.") {
				next := SessionStatus(strings.TrimPrefix(event.EventType, "session."))
				if !validReplaySessionStatus(projection.Status, next) {
					return SessionProjection{}, fmt.Errorf("agent: invalid replayed session transition %q -> %q", projection.Status, next)
				}
				var payload struct {
					Summary string `json:"summary"`
				}
				if len(event.Payload) > 0 {
					if err := json.Unmarshal(event.Payload, &payload); err != nil {
						return SessionProjection{}, fmt.Errorf("agent: decode session lifecycle payload: %w", err)
					}
				}
				projection.Status = next
				if payload.Summary != "" {
					projection.Summary = payload.Summary
				}
			}
		}
		expectedSequence = event.Sequence
		projection.LastSequence = event.Sequence
	}
	if projection.SessionID == "" || projection.ProfileID == "" {
		return SessionProjection{}, fmt.Errorf("agent: no complete session identity in checkpoint or event stream")
	}
	return projection, nil
}

func validSessionStatus(status SessionStatus) bool {
	switch status {
	case SessionActive, SessionWaiting, SessionCompleted, SessionFailed, SessionCancelled:
		return true
	default:
		return false
	}
}

func validReplaySessionStatus(from, to SessionStatus) bool {
	switch from {
	case SessionActive:
		return to == SessionWaiting || to == SessionCompleted || to == SessionFailed || to == SessionCancelled
	case SessionWaiting:
		return to == SessionActive || to == SessionFailed || to == SessionCancelled
	default:
		return false
	}
}

// Projection returns the session-owned fields suitable for checkpoint serialization.
func (s AgentSession) Projection() SessionProjection {
	return SessionProjection{
		ProjectID: s.ProjectID, SessionID: s.ID, ProfileID: s.ProfileID,
		ExecutorKey: s.ExecutorKey, Status: s.Status, ContextVersion: s.ContextVersion,
		Summary: s.Summary, LastSequence: s.LastSequence,
	}
}
