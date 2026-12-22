// Package agent defines provider-neutral contracts for agent execution and tools.
//
// This package contains contracts only. Provider SDKs, process management, persistence,
// permissions, auditing, and task scheduling belong to adapters and application services.
package agent

import (
	"context"
	"encoding/json"
)

type Effect string

const (
	EffectRead     Effect = "read"
	EffectWrite    Effect = "write"
	EffectExternal Effect = "external"
)

// ToolSpec is the public, versioned contract exposed to an agent.
type ToolSpec struct {
	Name               string          `json:"name"`
	Version            string          `json:"version"`
	Description        string          `json:"description"`
	InputSchema        json.RawMessage `json:"input_schema"`
	Effect             Effect          `json:"effect"`
	RequiredPermission string          `json:"required_permission,omitempty"`
	Idempotent         bool            `json:"idempotent"`
}

// ToolCall is a request to execute one registered capability.
type ToolCall struct {
	CallID         string          `json:"call_id"`
	ProjectID      string          `json:"project_id"`
	ActorID        string          `json:"actor_id"`
	IdempotencyKey string          `json:"idempotency_key,omitempty"`
	Arguments      json.RawMessage `json:"arguments"`
}

// ToolResult is the structured result of a tool invocation.
type ToolResult struct {
	Data json.RawMessage `json:"data,omitempty"`
}

// Tool is implemented by a capability adapter. Implementations must not bypass
// application authorization, task tracking, or audit boundaries.
type Tool interface {
	Spec() ToolSpec
	Execute(context.Context, ToolCall) (ToolResult, error)
}

// ExecutorSpec declares provider-neutral identity and the operational capabilities
// of an executor adapter. Provider-specific configuration stays inside the adapter.
type ExecutorSpec struct {
	Key               string   `json:"key"`
	Version           string   `json:"version"`
	Description       string   `json:"description"`
	Capabilities      []string `json:"capabilities"`
	MaxConcurrentRuns int      `json:"max_concurrent_runs"`
}

// ExecutionRequest is a provider-neutral unit of work for one executor.
// RunID and SessionID are platform-owned; provider session identifiers are not.
type ExecutionRequest struct {
	RunID     string
	ProjectID string
	SessionID string
	TaskID    string
	Input     string
	WorkDir   string
}

// ExecutionResult contains the executor's final response. Intermediate progress
// and tool calls are delivered through the normalized orchestration event stream.
type ExecutionResult struct {
	Output string
}

// Executor is the adapter boundary for built-in and third-party agents.
// A run is pinned to one executor; changing executors requires a persisted handoff.
type Executor interface {
	Spec() ExecutorSpec
	Execute(context.Context, ExecutionRequest) (ExecutionResult, error)
}
