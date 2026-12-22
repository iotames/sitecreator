// Package agent defines provider-neutral contracts for agent execution and tools.
//
// This package contains contracts only. Provider SDKs, process management, persistence,
// permissions, auditing, and task scheduling belong to adapters and application services.
package agent

import (
	"context"
	"encoding/json"
	"errors"
)

type Effect string

const (
	EffectRead        Effect = "read"
	EffectWrite       Effect = "write"
	EffectExternal    Effect = "external"
	EffectDestructive Effect = "destructive"
)

type ToolScopeKind string

const (
	ToolScopeProject    ToolScopeKind = "project"
	ToolScopeWorkspace  ToolScopeKind = "workspace"
	ToolScopeExperience ToolScopeKind = "experience"
	ToolScopeResource   ToolScopeKind = "resource"
)

type DataSensitivity string

const (
	SensitivityPublic       DataSensitivity = "public"
	SensitivityInternal     DataSensitivity = "internal"
	SensitivityConfidential DataSensitivity = "confidential"
	SensitivitySecret       DataSensitivity = "secret"
)

// ToolSpec is the public, versioned contract exposed to an agent.
type ToolSpec struct {
	Name               string          `json:"name"`
	Version            string          `json:"version"`
	Description        string          `json:"description"`
	InputSchema        json.RawMessage `json:"input_schema"`
	OutputSchema       json.RawMessage `json:"output_schema,omitempty"`
	Effect             Effect          `json:"effect"`
	Scope              ToolScopeKind   `json:"scope"`
	RequiredPermission string          `json:"required_permission,omitempty"`
	Idempotent         bool            `json:"idempotent"`
	RequiresApproval   bool            `json:"requires_approval"`
	TimeoutMillis      int64           `json:"timeout_ms"`
	AuditCategory      string          `json:"audit_category"`
	InputSensitivity   DataSensitivity `json:"input_sensitivity"`
	OutputSensitivity  DataSensitivity `json:"output_sensitivity"`
}

// ToolCall is the platform-authorized request to execute one registered capability.
// ActorID and ProjectID are resolved by the application dispatcher, never supplied
// by an executor as authority.
type ToolCall struct {
	CallID         string          `json:"call_id"`
	ProjectID      string          `json:"project_id"`
	WorkspaceID    string          `json:"workspace_id,omitempty"`
	ExperienceID   string          `json:"experience_id,omitempty"`
	ResourceType   string          `json:"resource_type,omitempty"`
	ResourceID     string          `json:"resource_id,omitempty"`
	Environment    string          `json:"environment,omitempty"`
	SessionID      string          `json:"session_id"`
	RunID          string          `json:"run_id"`
	ActorKind      EventActorKind  `json:"actor_kind"`
	ActorID        string          `json:"actor_id"`
	IdempotencyKey string          `json:"idempotency_key,omitempty"`
	Arguments      json.RawMessage `json:"arguments"`
}

// ToolInvocation is the untrusted, executor-originated part of a tool request.
type ToolInvocation struct {
	CallID         string          `json:"call_id"`
	Name           string          `json:"name"`
	IdempotencyKey string          `json:"idempotency_key,omitempty"`
	Arguments      json.RawMessage `json:"arguments"`
	ApprovalToken  string          `json:"approval_token,omitempty"`
}

// ToolScope is trusted application context bound to one Agent execution run.
// It must be created from authenticated platform state, not decoded from tool arguments.
type ToolScope struct {
	ProjectID     string
	WorkspaceID   string
	ExperienceID  string
	ResourceType  string
	ResourceID    string
	Environment   string
	SessionID     string
	RunID         string
	ActorKind     EventActorKind
	ActorID       string
}

// ToolResult is the structured result of a tool invocation.
type ToolResult struct {
	Data json.RawMessage `json:"data,omitempty"`
}

// ToolInvoker is scoped by the application to one run, actor and project. Implementations
// must resolve authority from that scope rather than trusting executor-provided identity.
type ToolInvoker interface {
	Invoke(context.Context, ToolInvocation) (ToolResult, error)
}

// ExecutionEvent is a normalized, provider-neutral event emitted during one run.
// Run/session identity and sequencing are assigned by the platform-scoped sink.
type ExecutionEvent struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// ExecutionEventSink persists or forwards normalized execution events. A successful
// return means the event has crossed the sink's durability boundary.
type ExecutionEventSink interface {
	Emit(context.Context, ExecutionEvent) error
}

// Tool is implemented by a capability adapter. Implementations must not bypass
// application authorization, task tracking, or audit boundaries.
type Tool interface {
	Spec() ToolSpec
	Execute(context.Context, ToolCall) (ToolResult, error)
}

// ExecutorSpec declares provider-neutral identity and operational limits.
type ExecutorSpec struct {
	Key                  string   `json:"key"`
	Version              string   `json:"version"`
	Description          string   `json:"description"`
	Capabilities         []string `json:"capabilities"`
	MaxConcurrentRuns    int      `json:"max_concurrent_runs"`
	DefaultTimeoutMillis int64    `json:"default_timeout_ms"`
	MaxTimeoutMillis     int64    `json:"max_timeout_ms"`
}

// ExecutionRequest is a provider-neutral unit of work for one executor.
// RunID and SessionID are platform-owned; provider session identifiers are not.
type ExecutionRequest struct {
	RunID         string
	ProjectID     string
	SessionID     string
	TaskID        string
	Input         string
	WorkDir       string
	TimeoutMillis int64
	ToolInvoker   ToolInvoker
	EventSink     ExecutionEventSink
}

// ExecutionResult contains the executor's final response.
type ExecutionResult struct {
	Output string
}

// Executor is the adapter boundary for built-in and third-party agents.
// A run is pinned to one executor; changing executors requires a persisted handoff.
type Executor interface {
	Spec() ExecutorSpec
	Execute(context.Context, ExecutionRequest) (ExecutionResult, error)
}

// ExecutorLifecycle is optional. Stateless adapters need not implement it.
// Start must clean up any partial resources before returning an error. Stop must be
// safe to retry and must not call back into the supervisor that owns the adapter.
type ExecutorLifecycle interface {
	Start(context.Context) error
	Ready(context.Context) error
	Stop(context.Context) error
}

type ExecutionFailureKind string

const (
	ExecutionFailureFailed      ExecutionFailureKind = "failed"
	ExecutionFailureTimedOut    ExecutionFailureKind = "timed_out"
	ExecutionFailureCancelled   ExecutionFailureKind = "cancelled"
	ExecutionFailureUnavailable ExecutionFailureKind = "unavailable"
	ExecutionFailureProtocol    ExecutionFailureKind = "protocol"
	ExecutionFailureProcessExit ExecutionFailureKind = "process_exit"
)

// ExecutionFailure classifies a normalized executor failure without exposing provider
// specific error types to orchestration code.
type ExecutionFailure struct {
	ExecutorKey string
	RunID       string
	Kind        ExecutionFailureKind
	Retryable   bool
	Cause       error
}

func (f *ExecutionFailure) Error() string {
	if f == nil {
		return "<nil>"
	}
	if f.Cause != nil {
		return "agent: executor " + f.ExecutorKey + " run " + f.RunID + " " + string(f.Kind) + ": " + f.Cause.Error()
	}
	return "agent: executor " + f.ExecutorKey + " run " + f.RunID + " " + string(f.Kind)
}

func (f *ExecutionFailure) Unwrap() error {
	if f == nil {
		return nil
	}
	return f.Cause
}

func classifyExecutionFailure(executorKey, runID string, err error) error {
	if err == nil {
		return nil
	}
	kind := ExecutionFailureFailed
	retryable := true
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		kind = ExecutionFailureTimedOut
	case errors.Is(err, context.Canceled):
		kind = ExecutionFailureCancelled
		retryable = false
	}
	return &ExecutionFailure{
		ExecutorKey: executorKey,
		RunID:       runID,
		Kind:        kind,
		Retryable:   retryable,
		Cause:       err,
	}
}
