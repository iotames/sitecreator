package agentstore

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/iotames/sitecreator/lib/agent"
)

// ToolEventSink appends normalized tool lifecycle events to the same durable Agent
// event stream that carries session, run and executor events.
type ToolEventSink struct {
	repository agent.EventRepository
}

func NewToolEventSink(repository agent.EventRepository) (*ToolEventSink, error) {
	if repository == nil {
		return nil, fmt.Errorf("agentstore: tool event sink requires an event repository")
	}
	return &ToolEventSink{repository: repository}, nil
}

// EmitToolEvent binds the event to the trusted scope carried by the ToolEvent. The
// caller cannot choose a different project, session or actor per event.
func (s *ToolEventSink) EmitToolEvent(ctx context.Context, event agent.ToolEvent) error {
	if s == nil || s.repository == nil {
		return fmt.Errorf("agentstore: tool event sink is not initialized")
	}
	if ctx == nil {
		return fmt.Errorf("agentstore: tool event sink requires context")
	}
	if event.EventType == "" || event.ExecutionID == "" || event.ToolName == "" || event.ToolVersion == "" {
		return fmt.Errorf("agentstore: tool event type, execution, tool and version are required")
	}
	if event.Scope.ProjectID == "" || event.Scope.SessionID == "" || event.Scope.RunID == "" {
		return fmt.Errorf("agentstore: tool event requires trusted project, session and run scope")
	}
	payload, err := json.Marshal(map[string]string{
		"execution_id":  event.ExecutionID,
		"tool_name":     event.ToolName,
		"tool_version":  event.ToolVersion,
		"effect":        string(event.Effect),
		"status":        string(event.Status),
		"result_digest": event.ResultDigest,
		"error_code":    event.ErrorCode,
	})
	if err != nil {
		return fmt.Errorf("agentstore: encode tool event: %w", err)
	}
	id, err := newID("evt")
	if err != nil {
		return err
	}
	occurredAt := event.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	_, err = s.repository.AppendEvent(ctx, agent.AgentEventDraft{
		ID: id, ProjectID: event.Scope.ProjectID, SessionID: event.Scope.SessionID,
		EventType: event.EventType, SchemaVersion: 1,
		ActorKind: agent.EventActorTool, ActorID: event.ToolName,
		CorrelationID: event.Scope.RunID, CausationID: event.ExecutionID,
		Payload: payload, OccurredAt: occurredAt,
	})
	if err != nil {
		return fmt.Errorf("agentstore: persist tool event: %w", err)
	}
	return nil
}

var _ agent.ToolEventSink = (*ToolEventSink)(nil)
