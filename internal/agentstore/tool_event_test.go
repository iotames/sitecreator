package agentstore

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/agent"
)

func TestToolEventSinkAppendsNormalizedEventToSessionStream(t *testing.T) {
	_, store, _ := openTestStore(t)
	createProfileAndSession(t, store, "provider.test")
	sink, err := NewToolEventSink(store)
	if err != nil {
		t.Fatal(err)
	}
	scope := agent.ToolScope{
		ProjectID: "project-1", SessionID: "session-1", RunID: "run-1",
		ActorKind: agent.EventActorHuman, ActorID: "editor",
	}
	err = sink.EmitToolEvent(context.Background(), agent.ToolEvent{
		EventType: "tool.call", Scope: scope, ExecutionID: "exec-1",
		ToolName: "cms.page.read", ToolVersion: "1.0.0", Effect: agent.EffectRead,
		Status: agent.ToolExecutionPending, OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	events, err := store.ListEvents(context.Background(), "project-1", "session-1", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("event count = %d, want session.started plus tool.call", len(events))
	}
	last := events[len(events)-1]
	if last.EventType != "tool.call" || last.ActorKind != agent.EventActorTool || last.ActorID != "cms.page.read" {
		t.Fatalf("unexpected tool event: %+v", last)
	}
	if last.CorrelationID != "run-1" || last.CausationID != "exec-1" {
		t.Fatalf("tool event is not bound to run/execution: %+v", last)
	}
	var payload map[string]string
	if err := json.Unmarshal(last.Payload, &payload); err != nil {
		t.Fatalf("payload is not structured JSON: %v", err)
	}
	if payload["execution_id"] != "exec-1" || payload["tool_name"] != "cms.page.read" {
		t.Fatalf("unexpected payload: %v", payload)
	}
}

func TestToolEventSinkRejectsMissingScope(t *testing.T) {
	_, store, _ := openTestStore(t)
	sink, err := NewToolEventSink(store)
	if err != nil {
		t.Fatal(err)
	}
	err = sink.EmitToolEvent(context.Background(), agent.ToolEvent{
		EventType: "tool.call", ExecutionID: "exec-1",
		ToolName: "cms.page.read", ToolVersion: "1.0.0",
	})
	if err == nil {
		t.Fatal("missing trusted scope must be rejected")
	}
}
