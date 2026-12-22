package agent

import (
	"context"
	"errors"
	"time"
)

var (
	ErrToolPolicyDenied        = errors.New("agent: tool execution denied by policy")
	ErrToolApprovalRequired    = errors.New("agent: tool requires an approved action token")
	ErrToolExecutionInProgress = errors.New("agent: tool execution with this idempotency key is already in progress")
	ErrToolExecutionFailed     = errors.New("agent: a prior execution with this idempotency key failed")
	ErrToolReplayUnavailable   = errors.New("agent: prior result is not available for replay")
	ErrToolIdempotencyConflict = errors.New("agent: idempotency key was reused with different input")
)

type ToolExecutionStatus string

const (
	ToolExecutionPending          ToolExecutionStatus = "pending"
	ToolExecutionSucceeded        ToolExecutionStatus = "succeeded"
	ToolExecutionFailed           ToolExecutionStatus = "failed"
	ToolExecutionDenied           ToolExecutionStatus = "denied"
	ToolExecutionApprovalRequired ToolExecutionStatus = "approval_required"
	ToolExecutionIndeterminate    ToolExecutionStatus = "indeterminate"
)

// ToolExecutionRecord is a bounded audit record. Raw input is never stored here;
// only its digest is persisted. ResultJSON may be omitted for confidential/secret output.
type ToolExecutionRecord struct {
	ID             string
	ProjectID      string
	SessionID      string
	RunID          string
	ActorKind      EventActorKind
	ActorID        string
	ToolName       string
	ToolVersion    string
	Effect         Effect
	IdempotencyKey string
	InputHash      string
	ActionDigest   string
	Status         ToolExecutionStatus
	ResultJSON     []byte
	ResultDigest   string
	ErrorCode      string
	ErrorSummary   string
	CreatedAt      time.Time
	CompletedAt    *time.Time
}

// ToolPolicyRequest gives policy only trusted run scope, immutable tool metadata and
// a digest of the proposed arguments. The policy layer may resolve resource bindings.
type ToolPolicyRequest struct {
	Scope        ToolScope
	Spec         ToolSpec
	InputHash    string
	ActionDigest string
}

// ToolPolicyDecision is a policy result, not a permission token.
type ToolPolicyDecision struct {
	Allowed          bool
	ApprovalRequired bool
	PolicyVersion    string
	ReasonCode       string
	Reason           string
}

// ToolPolicy evaluates one proposed invocation against the current project policy.
// It must fail closed: errors are not implicit grants.
type ToolPolicy interface {
	Evaluate(context.Context, ToolPolicyRequest) (ToolPolicyDecision, error)
}

// ToolApprovalVerifier verifies a single-use approval bound to the exact action digest.
// A token for another project, actor, tool, input or expired request must be rejected.
type ToolApprovalVerifier interface {
	Verify(context.Context, ToolScope, ToolSpec, string, string) error
}

type ToolPolicyDecisionRecord struct {
	ID               string
	ExecutionID      string
	ProjectID        string
	SessionID        string
	ActorKind        EventActorKind
	ActorID          string
	ToolName         string
	ToolVersion      string
	InputHash        string
	ActionDigest     string
	Allowed          bool
	ApprovalRequired bool
	PolicyVersion    string
	ReasonCode       string
	Reason           string
	CreatedAt        time.Time
}

// ToolExecutionRepository reserves idempotency before executing a side effect.
// reserved=false returns the existing record for the same project/actor/tool/key.
type ToolExecutionRepository interface {
	ReserveToolExecution(context.Context, ToolExecutionRecord) (existing ToolExecutionRecord, reserved bool, err error)
	ResumeToolExecution(ctx context.Context, projectID, executionID string) (resumed bool, err error)
	CompleteToolExecution(ctx context.Context, projectID, executionID string, resultJSON []byte, resultDigest string, completedAt time.Time) error
	FinishToolExecution(ctx context.Context, projectID, executionID string, status ToolExecutionStatus, errorCode, errorSummary string, completedAt time.Time) error
}

// ToolPolicyAuditRepository records allow/deny decisions independently from tool output.
type ToolPolicyAuditRepository interface {
	RecordToolPolicyDecision(context.Context, ToolPolicyDecisionRecord) error
}

// JSONSchemaValidator compiles and validates untrusted JSON against a registered,
// bounded schema. The implementation must not load external files or URLs.
type JSONSchemaValidator interface {
	Validate(ctx context.Context, schemaKey string, schema, instance []byte) error
}

// ToolDispatcherDependencies are ports required by the application-level dispatcher.
type ToolDispatcherDependencies struct {
	Registry    *Registry
	Validator   JSONSchemaValidator
	Policy      ToolPolicy
	Approvals   ToolApprovalVerifier
	Executions  ToolExecutionRepository
	PolicyAudit ToolPolicyAuditRepository
}

// ToolDispatcher constructs the single authorization and audit path for every tool.
type ToolDispatcher interface {
	Dispatch(context.Context, ToolScope, ToolInvocation) (ToolResult, error)
}
