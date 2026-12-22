package agentstore

import (
	"context"
	"fmt"

	"github.com/iotames/sitecreator/lib/agent"
)

// EventSinkScope binds executor output to the platform-owned project/session/actor.
// Executors receive only the Emit capability; they cannot choose another session,
// project or actor in each event.
type EventSinkScope struct {
	ProjectID     string
	SessionID     string
	ActorKind     agent.EventActorKind
	ActorID       string
	CorrelationID string
	CausationID   string
}

// RunEventSink adapts the provider-neutral execution event port to durable Agent events.
type RunEventSink struct {
	repository agent.EventRepository
	scope      EventSinkScope
}

func NewRunEventSink(repository agent.EventRepository, scope EventSinkScope) (*RunEventSink, error) {
	if repository == nil {
		return nil, fmt.Errorf("agentstore: event repository is required")
	}
	if scope.ProjectID == "" || scope.SessionID == "" || scope.ActorID == "" {
		return nil, fmt.Errorf("agentstore: event sink project, session and actor ids are required")
	}
	switch scope.ActorKind {
	case agent.EventActorHuman, agent.EventActorAgent, agent.EventActorSystem, agent.EventActorTool:
	default:
		return nil, fmt.Errorf("agentstore: invalid event sink actor kind %q", scope.ActorKind)
	}
	return &RunEventSink{repository: repository, scope: scope}, nil
}

// Emit returns only after the repository has committed the normalized event.
func (s *RunEventSink) Emit(ctx context.Context, event agent.ExecutionEvent) error {
	if s == nil || s.repository == nil {
		return fmt.Errorf("agentstore: event sink is not initialized")
	}
	id, err := newID("evt")
	if err != nil {
		return err
	}
	_, err = s.repository.AppendEvent(ctx, agent.AgentEventDraft{
		ID: id, ProjectID: s.scope.ProjectID, SessionID: s.scope.SessionID,
		EventType: event.Type, SchemaVersion: 1,
		ActorKind: s.scope.ActorKind, ActorID: s.scope.ActorID,
		CorrelationID: s.scope.CorrelationID, CausationID: s.scope.CausationID,
		Payload: append([]byte(nil), event.Payload...),
	})
	if err != nil {
		return fmt.Errorf("agentstore: persist executor event: %w", err)
	}
	return nil
}

var _ agent.ExecutionEventSink = (*RunEventSink)(nil)
