package tooldispatch

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iotames/sitecreator/internal/toolvalidation"
	"github.com/iotames/sitecreator/lib/agent"
)

type memoryExecutions struct {
	mu      sync.Mutex
	records map[string]agent.ToolExecutionRecord
	keys    map[string]string
}

func newMemoryExecutions() *memoryExecutions {
	return &memoryExecutions{records: make(map[string]agent.ToolExecutionRecord), keys: make(map[string]string)}
}

func idempotencyIndex(r agent.ToolExecutionRecord) string {
	if r.IdempotencyKey == "" {
		return ""
	}
	return r.ProjectID + "\x00" + r.ActorID + "\x00" + r.ToolName + "\x00" + r.IdempotencyKey
}

func (m *memoryExecutions) ReserveToolExecution(_ context.Context, r agent.ToolExecutionRecord) (agent.ToolExecutionRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.records == nil {
		m.records = make(map[string]agent.ToolExecutionRecord)
	}
	if m.keys == nil {
		m.keys = make(map[string]string)
	}
	key := idempotencyIndex(r)
	if key != "" {
		if id := m.keys[key]; id != "" {
			return cloneExecution(m.records[id]), false, nil
		}
		m.keys[key] = r.ID
	}
	m.records[r.ID] = cloneExecution(r)
	return cloneExecution(r), true, nil
}

func cloneExecution(r agent.ToolExecutionRecord) agent.ToolExecutionRecord {
	r.ResultJSON = append([]byte(nil), r.ResultJSON...)
	if r.CompletedAt != nil {
		t := *r.CompletedAt
		r.CompletedAt = &t
	}
	return r
}

func (m *memoryExecutions) ResumeToolExecution(_ context.Context, projectID, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.records[id]
	if !ok || r.ProjectID != projectID || r.Status != agent.ToolExecutionApprovalRequired {
		return false, nil
	}
	r.Status, r.ErrorCode, r.ErrorSummary, r.CompletedAt = agent.ToolExecutionPending, "", "", nil
	m.records[id] = r
	return true, nil
}

func (m *memoryExecutions) CompleteToolExecution(_ context.Context, projectID, id string, result []byte, digest string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.records[id]
	if !ok || r.ProjectID != projectID || r.Status != agent.ToolExecutionPending {
		return agent.ErrConflict
	}
	r.Status, r.ResultJSON, r.ResultDigest, r.CompletedAt = agent.ToolExecutionSucceeded, append([]byte(nil), result...), digest, &at
	m.records[id] = r
	return nil
}

func (m *memoryExecutions) FinishToolExecution(_ context.Context, projectID, id string, status agent.ToolExecutionStatus, code, summary string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.records[id]
	if !ok || r.ProjectID != projectID || r.Status != agent.ToolExecutionPending {
		return agent.ErrConflict
	}
	r.Status, r.ErrorCode, r.ErrorSummary, r.CompletedAt = status, code, summary, &at
	m.records[id] = r
	return nil
}

func (m *memoryExecutions) snapshot() []agent.ToolExecutionRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]agent.ToolExecutionRecord, 0, len(m.records))
	for _, r := range m.records {
		out = append(out, cloneExecution(r))
	}
	return out
}

type memoryPolicyAudit struct {
	mu      sync.Mutex
	records []agent.ToolPolicyDecisionRecord
}

func (m *memoryPolicyAudit) RecordToolPolicyDecision(_ context.Context, r agent.ToolPolicyDecisionRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records = append(m.records, r)
	return nil
}

func (m *memoryPolicyAudit) snapshot() []agent.ToolPolicyDecisionRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]agent.ToolPolicyDecisionRecord(nil), m.records...)
}

type fixedPolicy struct {
	decision agent.ToolPolicyDecision
	err      error
	last     agent.ToolPolicyRequest
}

func (p *fixedPolicy) Evaluate(_ context.Context, request agent.ToolPolicyRequest) (agent.ToolPolicyDecision, error) {
	p.last = request
	return p.decision, p.err
}

type fixedApproval struct {
	digest string
	calls  int
	err    error
}

func (a *fixedApproval) Verify(_ context.Context, _ agent.ToolScope, _ agent.ToolSpec, digest, token string) error {
	a.calls++
	a.digest = digest
	if token != "approved-token" {
		return errors.New("wrong approval token")
	}
	return a.err
}

type countingTool struct {
	spec     agent.ToolSpec
	mu       sync.Mutex
	calls    int
	result   agent.ToolResult
	err      error
	lastCall agent.ToolCall
}

func (t *countingTool) Spec() agent.ToolSpec { return t.spec }
func (t *countingTool) Execute(_ context.Context, call agent.ToolCall) (agent.ToolResult, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.calls++
	t.lastCall = call
	return t.result, t.err
}
func (t *countingTool) count() int { t.mu.Lock(); defer t.mu.Unlock(); return t.calls }

func baseToolSpec() agent.ToolSpec {
	return agent.ToolSpec{
		Name: "site.project.update", Version: "1.0.0", Description: "Update project record",
		InputSchema:  json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"}},"required":["title"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`),
		Effect:       agent.EffectWrite, Scope: agent.ToolScopeProject,
		RequiredPermission: "sitecreator.project.update", Idempotent: true,
		TimeoutMillis: 1000, AuditCategory: "project",
		InputSensitivity: agent.SensitivityInternal, OutputSensitivity: agent.SensitivityInternal,
	}
}

func baseScope() agent.ToolScope {
	return agent.ToolScope{
		ProjectID: "project-1", SessionID: "session-1", RunID: "run-1",
		ActorKind: agent.EventActorAgent, ActorID: "agent-lead",
	}
}

func baseInvocation() agent.ToolInvocation {
	return agent.ToolInvocation{
		CallID: "call-1", Name: "site.project.update",
		IdempotencyKey: "project-update-0001",
		Arguments:      json.RawMessage(`{"title":"Jianye"}`),
	}
}

func newDispatcherForTest(t *testing.T, tool agent.Tool, policy *fixedPolicy, approval agent.ToolApprovalVerifier) (*Dispatcher, *memoryExecutions, *memoryPolicyAudit) {
	t.Helper()
	registry := agent.NewRegistry()
	if err := registry.Register(tool); err != nil {
		t.Fatal(err)
	}
	executions, audit := newMemoryExecutions(), &memoryPolicyAudit{}
	dispatcher, err := New(agent.ToolDispatcherDependencies{
		Registry: registry, Validator: toolvalidation.New(), Policy: policy, Approvals: approval,
		Executions: executions, PolicyAudit: audit,
	})
	if err != nil {
		t.Fatal(err)
	}
	return dispatcher, executions, audit
}

func TestDispatcherUsesTrustedScopeAndReplaysIdempotentResult(t *testing.T) {
	tool := &countingTool{spec: baseToolSpec(), result: agent.ToolResult{Data: json.RawMessage(`{"ok":true}`)}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true, PolicyVersion: "v1"}}
	dispatcher, executions, audit := newDispatcherForTest(t, tool, policy, nil)

	first, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation())
	if err != nil {
		t.Fatal(err)
	}
	second, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation())
	if err != nil {
		t.Fatal(err)
	}
	if tool.count() != 1 {
		t.Fatalf("tool executed %d times, want once", tool.count())
	}
	if string(first.Data) != string(second.Data) || string(second.Data) != `{"ok":true}` {
		t.Fatalf("unexpected results: %s / %s", first.Data, second.Data)
	}
	call := tool.lastCall
	if call.ProjectID != "project-1" || call.ActorID != "agent-lead" || call.SessionID != "session-1" || call.RunID != "run-1" {
		t.Fatalf("tool did not receive platform-bound scope: %+v", call)
	}
	if len(audit.snapshot()) != 1 {
		t.Fatalf("policy audit count = %d, want 1", len(audit.snapshot()))
	}
	if len(executions.snapshot()) != 1 {
		t.Fatalf("execution count = %d, want 1", len(executions.snapshot()))
	}
}

func TestDispatcherDeniesBeforeToolExecutionAndPersistsDecision(t *testing.T) {
	tool := &countingTool{spec: baseToolSpec(), result: agent.ToolResult{Data: json.RawMessage(`{"ok":true}`)}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: false, ReasonCode: "DENIED", Reason: "not authorized"}}
	dispatcher, executions, audit := newDispatcherForTest(t, tool, policy, nil)
	_, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation())
	if !errors.Is(err, agent.ErrToolPolicyDenied) {
		t.Fatalf("Dispatch error = %v, want policy denial", err)
	}
	if tool.count() != 0 {
		t.Fatalf("denied tool executed %d times", tool.count())
	}
	if len(audit.snapshot()) != 1 || audit.snapshot()[0].Allowed {
		t.Fatal("deny decision was not durably audited")
	}
	if records := executions.snapshot(); len(records) != 1 || records[0].Status != agent.ToolExecutionDenied {
		t.Fatalf("denied execution record = %+v", records)
	}
}

func TestDispatcherRequiresActionBoundApproval(t *testing.T) {
	spec := baseToolSpec()
	spec.Effect = agent.EffectDestructive
	spec.RequiredPermission = "sitecreator.project.delete"
	spec.RequiresApproval = true
	tool := &countingTool{spec: spec, result: agent.ToolResult{Data: json.RawMessage(`{"ok":true}`)}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true, PolicyVersion: "v1"}}
	approval := &fixedApproval{}
	dispatcher, _, _ := newDispatcherForTest(t, tool, policy, approval)
	invocation := baseInvocation()
	invocation.ApprovalToken = "approved-token"
	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), invocation); err != nil {
		t.Fatal(err)
	}
	if approval.calls != 1 || approval.digest == "" {
		t.Fatalf("approval was not checked against action digest: %+v", approval)
	}
}

func TestDispatcherRejectsMissingIdempotencyAndInvalidSchema(t *testing.T) {
	tool := &countingTool{spec: baseToolSpec(), result: agent.ToolResult{Data: json.RawMessage(`{"ok":true}`)}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true}}
	dispatcher, executions, _ := newDispatcherForTest(t, tool, policy, nil)
	invocation := baseInvocation()
	invocation.IdempotencyKey = ""
	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), invocation); err == nil {
		t.Fatal("missing idempotency key accepted")
	}
	invocation = baseInvocation()
	invocation.Arguments = json.RawMessage(`{"title":1}`)
	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), invocation); err == nil {
		t.Fatal("schema-invalid arguments accepted")
	}
	if tool.count() != 0 || len(executions.snapshot()) != 0 {
		t.Fatal("invalid invocation reached execution reservation or tool")
	}
}

func TestDispatcherRedactsSensitiveOutputAndReplaysRedaction(t *testing.T) {
	spec := baseToolSpec()
	spec.OutputSensitivity = agent.SensitivitySecret
	tool := &countingTool{spec: spec, result: agent.ToolResult{Data: json.RawMessage(`{"ok":true}`)}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true}}
	dispatcher, _, _ := newDispatcherForTest(t, tool, policy, nil)
	first, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation())
	if err != nil {
		t.Fatal(err)
	}
	second, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation())
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range [][]byte{first.Data, second.Data} {
		var payload map[string]any
		if err := json.Unmarshal(result, &payload); err != nil {
			t.Fatal(err)
		}
		if payload["redacted"] != true || payload["result_digest"] == "" {
			t.Fatalf("sensitive output was not safely redacted: %s", result)
		}
		if payload["ok"] != nil {
			t.Fatalf("sensitive output leaked raw fields: %s", result)
		}
	}
	if tool.count() != 1 {
		t.Fatalf("sensitive result caused %d executions, want one", tool.count())
	}
}

func TestDispatcherMarksMutatingFailureIndeterminate(t *testing.T) {
	tool := &countingTool{spec: baseToolSpec(), err: errors.New("provider timeout")}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true}}
	dispatcher, executions, _ := newDispatcherForTest(t, tool, policy, nil)
	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation()); err == nil {
		t.Fatal("expected tool execution failure")
	}
	records := executions.snapshot()
	if len(records) != 1 || records[0].Status != agent.ToolExecutionIndeterminate {
		t.Fatalf("mutating failure record = %+v", records)
	}
	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation()); !errors.Is(err, agent.ErrToolExecutionFailed) {
		t.Fatalf("duplicate after indeterminate result = %v", err)
	}
	if tool.count() != 1 {
		t.Fatalf("indeterminate side effect was retried %d times", tool.count())
	}
}

func TestDispatcherRequiresWorkspaceAndResourceContext(t *testing.T) {
	spec := baseToolSpec()
	spec.Scope = agent.ToolScopeResource
	tool := &countingTool{spec: spec}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true}}
	dispatcher, _, _ := newDispatcherForTest(t, tool, policy, nil)
	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation()); err == nil {
		t.Fatal("resource-scoped tool without resource context was allowed")
	}
}

func TestDispatcherRejectsPolicyBackendFailure(t *testing.T) {
	tool := &countingTool{spec: baseToolSpec()}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true}, err: errors.New("policy unavailable")}
	dispatcher, _, audit := newDispatcherForTest(t, tool, policy, nil)
	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation()); !errors.Is(err, agent.ErrToolPolicyDenied) {
		t.Fatalf("policy backend failure was not denied: %v", err)
	}
	if tool.count() != 0 || len(audit.snapshot()) != 1 {
		t.Fatal("policy backend failure must be audited and fail closed")
	}
}

func TestDispatcherCanResumeAfterApprovalRequired(t *testing.T) {
	spec := baseToolSpec()
	spec.Effect = agent.EffectDestructive
	spec.RequiredPermission = "sitecreator.project.delete"
	spec.RequiresApproval = true
	tool := &countingTool{spec: spec, result: agent.ToolResult{Data: json.RawMessage(`{"ok":true}`)}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true, ApprovalRequired: true, PolicyVersion: "v1"}}
	approval := &fixedApproval{}
	dispatcher, executions, audit := newDispatcherForTest(t, tool, policy, approval)
	invocation := baseInvocation()

	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), invocation); !errors.Is(err, agent.ErrToolApprovalRequired) {
		t.Fatalf("first dispatch error = %v, want approval required", err)
	}
	records := executions.snapshot()
	if len(records) != 1 || records[0].Status != agent.ToolExecutionApprovalRequired {
		t.Fatalf("approval-required record = %+v", records)
	}
	originalExecutionID := records[0].ID

	invocation.ApprovalToken = "approved-token"
	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), invocation); err != nil {
		t.Fatalf("approved retry failed: %v", err)
	}
	if tool.count() != 1 || approval.calls != 1 {
		t.Fatalf("tool calls=%d approval calls=%d", tool.count(), approval.calls)
	}
	if tool.lastCall.CallID != originalExecutionID {
		t.Fatalf("approved retry used execution id %q, want original %q", tool.lastCall.CallID, originalExecutionID)
	}
	records = executions.snapshot()
	if len(records) != 1 || records[0].Status != agent.ToolExecutionSucceeded {
		t.Fatalf("resumed execution record = %+v", records)
	}
	if len(audit.snapshot()) != 2 {
		t.Fatalf("policy decisions = %d, want first attempt plus approved retry", len(audit.snapshot()))
	}
}

type contextAwareTool struct {
	countingTool
}

func (t *contextAwareTool) Execute(ctx context.Context, call agent.ToolCall) (agent.ToolResult, error) {
	t.mu.Lock()
	t.calls++
	t.lastCall = call
	t.mu.Unlock()
	<-ctx.Done()
	return agent.ToolResult{}, nil
}

func TestDispatcherTimeoutMarksMutationIndeterminate(t *testing.T) {
	spec := baseToolSpec()
	spec.TimeoutMillis = 5
	tool := &contextAwareTool{countingTool: countingTool{spec: spec}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true}}
	dispatcher, executions, _ := newDispatcherForTest(t, tool, policy, nil)
	_, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation())
	if !errors.Is(err, agent.ErrToolExecutionFailed) {
		t.Fatalf("timeout error = %v, want normalized execution failure", err)
	}
	records := executions.snapshot()
	if len(records) != 1 || records[0].Status != agent.ToolExecutionIndeterminate {
		t.Fatalf("timeout record = %+v", records)
	}
	if tool.count() != 1 {
		t.Fatalf("timed out tool executed %d times", tool.count())
	}
}

func TestDispatcherDoesNotExposeRawAdapterError(t *testing.T) {
	tool := &countingTool{spec: baseToolSpec(), err: errors.New("API_KEY=do-not-leak")}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true}}
	dispatcher, _, _ := newDispatcherForTest(t, tool, policy, nil)
	_, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation())
	if err == nil {
		t.Fatal("expected normalized tool failure")
	}
	if strings.Contains(err.Error(), "do-not-leak") || strings.Contains(err.Error(), "API_KEY") {
		t.Fatalf("raw adapter error leaked to Agent: %v", err)
	}
}

type memoryToolEvents struct {
	mu     sync.Mutex
	events []agent.ToolEvent
	err    error
}

func (m *memoryToolEvents) EmitToolEvent(_ context.Context, event agent.ToolEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.events = append(m.events, event)
	return nil
}

func (m *memoryToolEvents) snapshot() []agent.ToolEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]agent.ToolEvent(nil), m.events...)
}

func newDispatcherWithEvents(t *testing.T, tool agent.Tool, policy *fixedPolicy, events *memoryToolEvents) (*Dispatcher, *memoryExecutions) {
	t.Helper()
	registry := agent.NewRegistry()
	if err := registry.Register(tool); err != nil {
		t.Fatal(err)
	}
	executions := newMemoryExecutions()
	dispatcher, err := New(agent.ToolDispatcherDependencies{
		Registry: registry, Validator: toolvalidation.New(), Policy: policy, Approvals: nil,
		Executions: executions, PolicyAudit: &memoryPolicyAudit{}, Events: events,
	})
	if err != nil {
		t.Fatal(err)
	}
	return dispatcher, executions
}

func TestDispatcherEmitsNormalizedToolEvents(t *testing.T) {
	tool := &countingTool{spec: baseToolSpec(), result: agent.ToolResult{Data: json.RawMessage(`{"ok":true}`)}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true, PolicyVersion: "v1"}}
	events := &memoryToolEvents{}
	dispatcher, _ := newDispatcherWithEvents(t, tool, policy, events)

	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation()); err != nil {
		t.Fatal(err)
	}
	got := events.snapshot()
	if len(got) != 2 || got[0].EventType != "tool.call" || got[1].EventType != "tool.result" {
		t.Fatalf("tool events = %+v", got)
	}
	if got[0].ExecutionID == "" || got[0].ExecutionID != got[1].ExecutionID {
		t.Fatalf("tool events must share one execution id: %+v", got)
	}
	if got[1].Status != agent.ToolExecutionSucceeded || got[1].ResultDigest == "" {
		t.Fatalf("result event = %+v", got[1])
	}
}

func TestDispatcherEmitsFailureEventOnPolicyDenial(t *testing.T) {
	tool := &countingTool{spec: baseToolSpec(), result: agent.ToolResult{Data: json.RawMessage(`{"ok":true}`)}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: false, ReasonCode: "DENIED"}}
	events := &memoryToolEvents{}
	dispatcher, _ := newDispatcherWithEvents(t, tool, policy, events)

	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation()); !errors.Is(err, agent.ErrToolPolicyDenied) {
		t.Fatalf("dispatch error = %v", err)
	}
	got := events.snapshot()
	if len(got) != 1 || got[0].EventType != "tool.failed" || got[0].ErrorCode != "POLICY_DENIED" {
		t.Fatalf("tool events = %+v", got)
	}
	if tool.count() != 0 {
		t.Fatal("denied tool must not execute")
	}
}

func TestDispatcherStopsBeforeExecutionWhenCallEventCannotPersist(t *testing.T) {
	tool := &countingTool{spec: baseToolSpec(), result: agent.ToolResult{Data: json.RawMessage(`{"ok":true}`)}}
	policy := &fixedPolicy{decision: agent.ToolPolicyDecision{Allowed: true, PolicyVersion: "v1"}}
	events := &memoryToolEvents{err: errors.New("event store offline")}
	dispatcher, executions := newDispatcherWithEvents(t, tool, policy, events)

	if _, err := dispatcher.Dispatch(context.Background(), baseScope(), baseInvocation()); err == nil {
		t.Fatal("dispatch must fail when the call event cannot be persisted")
	}
	if tool.count() != 0 {
		t.Fatal("tool must not execute before its call event is durable")
	}
	records := executions.snapshot()
	if len(records) != 1 || records[0].Status != agent.ToolExecutionFailed || records[0].ErrorCode != "EVENT_PERSIST_FAILED" {
		t.Fatalf("execution records = %+v", records)
	}
}
