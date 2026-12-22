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

// ExecutionRequest is a provider-neutral unit of work for one executor.
type ExecutionRequest struct {
	ProjectID string
	SessionID string
	TaskID    string
	Input     string
	WorkDir   string
}

// ExecutionResult contains the executor's final response. Intermediate progress
// and tool calls are delivered through the orchestration event stream in a later layer.
type ExecutionResult struct {
	Output string
}

// Executor is the adapter boundary for built-in and third-party agents.
// Session identity and durable state are owned by SiteCreator, not by a vendor session ID.
type Executor interface {
	ID() string
	Execute(context.Context, ExecutionRequest) (ExecutionResult, error)
}
