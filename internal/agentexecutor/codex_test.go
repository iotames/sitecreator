package agentexecutor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/codexcli"
)

type fakeCodexRunner struct {
	req    codexcli.Request
	result codexcli.Result
	err    error
	run    func(codexcli.Request) (codexcli.Result, error)
}

func (r *fakeCodexRunner) Run(ctx context.Context, req codexcli.Request) (codexcli.Result, error) {
	r.req = req
	if r.run != nil {
		return r.run(req)
	}
	return r.result, r.err
}

type recordingEventSink struct {
	events []agent.ExecutionEvent
	err    error
}

func (s *recordingEventSink) Emit(_ context.Context, event agent.ExecutionEvent) error {
	if s.err != nil {
		return s.err
	}
	s.events = append(s.events, event)
	return nil
}

func TestCodexExecutorSpecIsValidAndBounded(t *testing.T) {
	executor := NewCodex(CodexOptions{WorkDir: "/tmp/work"})
	spec := executor.Spec()
	r := agent.NewExecutorRegistry()
	if err := r.Register(executor); err != nil {
		t.Fatalf("codex executor spec must satisfy the registry contract: %v", err)
	}
	if spec.Key != CodexExecutorKey || spec.DefaultTimeoutMillis <= 0 || spec.MaxTimeoutMillis < spec.DefaultTimeoutMillis {
		t.Fatalf("unexpected codex executor spec: %+v", spec)
	}
}

func TestCodexExecutorRunsWithWorkspaceSandboxAndNormalizesEvents(t *testing.T) {
	runner := &fakeCodexRunner{run: func(req codexcli.Request) (codexcli.Result, error) {
		if req.WorkDir != "/tmp/sitecreator-work" {
			t.Fatalf("workdir = %q", req.WorkDir)
		}
		if req.Prompt != "build the site" {
			t.Fatalf("prompt = %q", req.Prompt)
		}
		if req.Sandbox != codexcli.DefaultSandbox || req.Sandbox == "danger-full-access" {
			t.Fatalf("sandbox = %q", req.Sandbox)
		}
		req.OnEvent(codexcli.Event{Type: "thread.started", ThreadID: "thread-1"})
		req.OnEvent(codexcli.Event{
			Type: "item.completed", ItemID: "item-1", ItemType: "agent_message",
			Text: "opened /tmp/sitecreator-work/index.html",
		})
		return codexcli.Result{ThreadID: "thread-1", FinalMessage: "done"}, nil
	}}
	executor := NewCodex(CodexOptions{WorkDir: "/tmp/sitecreator-work", Runner: runner})
	sink := &recordingEventSink{}
	result, err := executor.Execute(context.Background(), agent.ExecutionRequest{
		RunID: "run-1", Input: "build the site", EventSink: sink,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "done" {
		t.Fatalf("output = %q, want done", result.Output)
	}
	if len(sink.events) != 2 {
		t.Fatalf("events = %d, want 2", len(sink.events))
	}
	if sink.events[0].Type != "codex.thread.started" || sink.events[1].Type != "codex.item.completed" {
		t.Fatalf("unexpected event types: %+v", sink.events)
	}
	if strings.Contains(string(sink.events[1].Payload), "/tmp/sitecreator-work") {
		t.Fatalf("event payload leaked the workspace path: %s", sink.events[1].Payload)
	}
	var payload map[string]any
	if err := json.Unmarshal(sink.events[1].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["text"] != "opened [workspace]/index.html" || payload["item_type"] != "agent_message" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

func TestCodexExecutorPropagatesEventSinkFailure(t *testing.T) {
	runner := &fakeCodexRunner{run: func(req codexcli.Request) (codexcli.Result, error) {
		req.OnEvent(codexcli.Event{Type: "turn.completed"})
		return codexcli.Result{FinalMessage: "done"}, nil
	}}
	executor := NewCodex(CodexOptions{WorkDir: "/tmp/work", Runner: runner})
	_, err := executor.Execute(context.Background(), agent.ExecutionRequest{
		Input: "hello", EventSink: &recordingEventSink{err: errors.New("sink down")},
	})
	if err == nil || !strings.Contains(err.Error(), "sink down") {
		t.Fatalf("err = %v, want sink failure", err)
	}
}

func TestCodexExecutorFailsExplicitlyWhenProbeFoundNoExecutable(t *testing.T) {
	runner := &fakeCodexRunner{}
	executor := NewCodex(CodexOptions{
		WorkDir: "/tmp/work",
		Runner:  runner,
		Probe: func(context.Context) codexcli.Availability {
			return codexcli.Availability{Available: false, Reason: "not installed"}
		},
	})
	if err := executor.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, err := executor.Execute(context.Background(), agent.ExecutionRequest{Input: "hello"})
	if err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("err = %v, want unavailable error", err)
	}
	if runner.req.WorkDir != "" {
		t.Fatalf("runner must not be invoked when probe found no executable")
	}
	availability := executor.Availability(context.Background())
	if availability.Available || availability.Reason != "not installed" {
		t.Fatalf("availability = %+v", availability)
	}
}
