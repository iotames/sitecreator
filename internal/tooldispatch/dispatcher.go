// Package tooldispatch is the single application-level path for executing Agent tools.
// It binds trusted run scope, validates schemas, applies policy/approval, reserves
// idempotency and persists an audit record before any capability is invoked.
package tooldispatch

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/iotames/sitecreator/internal/toolvalidation"
	"github.com/iotames/sitecreator/lib/agent"
)

const (
	defaultToolTimeout = 30 * time.Second
	maxAuditTextBytes  = 512
)

type Dispatcher struct {
	deps agent.ToolDispatcherDependencies
}

func New(deps agent.ToolDispatcherDependencies) (*Dispatcher, error) {
	if deps.Registry == nil || deps.Validator == nil || deps.Policy == nil ||
		deps.Executions == nil || deps.PolicyAudit == nil {
		return nil, fmt.Errorf("tooldispatch: registry, validator, policy and audit repositories are required")
	}
	// The registry is immutable for the lifetime of the runtime.
	deps.Registry.Freeze()
	return &Dispatcher{deps: deps}, nil
}

func (d *Dispatcher) Dispatch(ctx context.Context, scope agent.ToolScope, invocation agent.ToolInvocation) (agent.ToolResult, error) {
	if ctx == nil {
		return agent.ToolResult{}, fmt.Errorf("tooldispatch: context is required")
	}
	if err := ctx.Err(); err != nil {
		return agent.ToolResult{}, err
	}

	tool, ok := d.deps.Registry.Lookup(invocation.Name)
	if !ok {
		return agent.ToolResult{}, fmt.Errorf("tooldispatch: tool %q is not registered", invocation.Name)
	}
	spec, ok := d.deps.Registry.Spec(invocation.Name)
	if !ok {
		return agent.ToolResult{}, fmt.Errorf("tooldispatch: tool %q has no registered manifest", invocation.Name)
	}
	if err := validateScope(scope, spec.Scope); err != nil {
		return agent.ToolResult{}, err
	}
	if isMutating(spec.Effect) {
		if len(invocation.IdempotencyKey) < 8 || len(invocation.IdempotencyKey) > 128 {
			return agent.ToolResult{}, fmt.Errorf("tooldispatch: mutating tool requires an idempotency key between 8 and 128 characters")
		}
		if strings.TrimSpace(invocation.IdempotencyKey) != invocation.IdempotencyKey {
			return agent.ToolResult{}, fmt.Errorf("tooldispatch: idempotency key contains surrounding whitespace")
		}
	}

	canonicalInput, err := toolvalidation.CanonicalObjectJSON(invocation.Arguments)
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("tooldispatch: tool arguments are invalid JSON")
	}
	if err := d.deps.Validator.Validate(ctx, schemaKey(spec, "input"), spec.InputSchema, canonicalInput); err != nil {
		return agent.ToolResult{}, fmt.Errorf("tooldispatch: tool arguments do not match the registered schema")
	}
	inputHash := digest(canonicalInput)
	actionDigest := digest([]byte(strings.Join([]string{
		scope.ProjectID, scope.WorkspaceID, scope.ExperienceID, scope.ResourceType,
		scope.ResourceID, scope.Environment, scope.SessionID, scope.RunID,
		string(scope.ActorKind), scope.ActorID, spec.Name, spec.Version, string(spec.Effect),
		string(spec.Scope), spec.RequiredPermission, fmt.Sprint(spec.RequiresApproval),
		spec.AuditCategory, string(spec.InputSensitivity), string(spec.OutputSensitivity),
		digest(spec.InputSchema), digest(spec.OutputSchema), inputHash,
	}, "\x00")))

	executionID, err := newID("tool")
	if err != nil {
		return agent.ToolResult{}, err
	}
	now := time.Now().UTC()
	record := agent.ToolExecutionRecord{
		ID: executionID, ProjectID: scope.ProjectID, SessionID: scope.SessionID, RunID: scope.RunID,
		ActorKind: scope.ActorKind, ActorID: scope.ActorID,
		ToolName: spec.Name, ToolVersion: spec.Version, Effect: spec.Effect,
		IdempotencyKey: invocation.IdempotencyKey, InputHash: inputHash, ActionDigest: actionDigest,
		Status: agent.ToolExecutionPending, CreatedAt: now,
	}
	existing, reserved, err := d.deps.Executions.ReserveToolExecution(ctx, record)
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("tooldispatch: reserve tool execution: %w", err)
	}
	if !reserved {
		if !sameExecutionRequest(existing, record) {
			return agent.ToolResult{}, agent.ErrToolIdempotencyConflict
		}
		if existing.Status != agent.ToolExecutionApprovalRequired || invocation.ApprovalToken == "" {
			return replayExisting(existing, record)
		}
		resumed, err := d.deps.Executions.ResumeToolExecution(ctx, scope.ProjectID, existing.ID)
		if err != nil {
			return agent.ToolResult{}, fmt.Errorf("tooldispatch: resume approved execution: %w", err)
		}
		if !resumed {
			return agent.ToolResult{}, agent.ErrToolExecutionInProgress
		}
		record = existing
		record.Status = agent.ToolExecutionPending
		executionID = existing.ID
	}

	policyRequest := agent.ToolPolicyRequest{
		Scope: scope, Spec: spec, InputHash: inputHash, ActionDigest: actionDigest,
	}
	decision, policyErr := d.deps.Policy.Evaluate(ctx, policyRequest)
	if policyErr != nil {
		decision = agent.ToolPolicyDecision{
			Allowed: false, ReasonCode: "POLICY_UNAVAILABLE",
			Reason: "policy evaluation failed",
		}
	}
	decisionRecordID, idErr := newID("policy")
	if idErr != nil {
		return agent.ToolResult{}, d.finishFailure(ctx, scope, record, agent.ToolExecutionFailed, "AUDIT_ID_FAILED", "policy decision could not be recorded", idErr)
	}
	decisionRecord := agent.ToolPolicyDecisionRecord{
		ID: decisionRecordID, ExecutionID: record.ID, ProjectID: scope.ProjectID,
		SessionID: scope.SessionID, ActorKind: scope.ActorKind, ActorID: scope.ActorID,
		ToolName: spec.Name, ToolVersion: spec.Version, InputHash: inputHash,
		ActionDigest: actionDigest, Allowed: decision.Allowed,
		ApprovalRequired: decision.ApprovalRequired || spec.RequiresApproval,
		PolicyVersion:    truncate(decision.PolicyVersion, 128),
		ReasonCode:       truncate(decision.ReasonCode, 128),
		Reason:           truncate(decision.Reason, maxAuditTextBytes),
		CreatedAt:        time.Now().UTC(),
	}
	if err := d.deps.PolicyAudit.RecordToolPolicyDecision(ctx, decisionRecord); err != nil {
		return agent.ToolResult{}, d.finishFailure(ctx, scope, record, agent.ToolExecutionFailed, "AUDIT_PERSIST_FAILED", "policy audit could not be persisted", err)
	}
	if policyErr != nil || !decision.Allowed {
		return agent.ToolResult{}, d.finishFailure(ctx, scope, record, agent.ToolExecutionDenied, "POLICY_DENIED", "tool execution denied by policy", agent.ErrToolPolicyDenied)
	}

	approvalRequired := spec.RequiresApproval || decision.ApprovalRequired
	if approvalRequired {
		if d.deps.Approvals == nil || invocation.ApprovalToken == "" {
			return agent.ToolResult{}, d.finishFailure(ctx, scope, record, agent.ToolExecutionApprovalRequired,
				"APPROVAL_REQUIRED", "an approval token is required", agent.ErrToolApprovalRequired)
		}
		if err := d.deps.Approvals.Verify(ctx, scope, spec, actionDigest, invocation.ApprovalToken); err != nil {
			return agent.ToolResult{}, d.finishFailure(ctx, scope, record, agent.ToolExecutionDenied,
				"APPROVAL_INVALID", "approval token is invalid or expired", agent.ErrToolApprovalRequired)
		}
	}

	if err := d.emitEvent(ctx, agent.ToolEvent{
		EventType: "tool.call", Scope: scope, ExecutionID: executionID,
		ToolName: spec.Name, ToolVersion: spec.Version, Effect: spec.Effect,
		Status: agent.ToolExecutionPending, OccurredAt: time.Now().UTC(),
	}); err != nil {
		return agent.ToolResult{}, d.finishFailure(ctx, scope, record, agent.ToolExecutionFailed,
			"EVENT_PERSIST_FAILED", "tool call event could not be persisted", err)
	}

	timeout := defaultToolTimeout
	if spec.TimeoutMillis > 0 {
		timeout = time.Duration(spec.TimeoutMillis) * time.Millisecond
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	call := agent.ToolCall{
		CallID: executionID, ProjectID: scope.ProjectID,
		WorkspaceID: scope.WorkspaceID, ExperienceID: scope.ExperienceID,
		ResourceType: scope.ResourceType, ResourceID: scope.ResourceID,
		Environment: scope.Environment, SessionID: scope.SessionID, RunID: scope.RunID,
		ActorKind: scope.ActorKind, ActorID: scope.ActorID,
		IdempotencyKey: invocation.IdempotencyKey, Arguments: canonicalInput,
	}
	result, executeErr := tool.Execute(runCtx, call)
	if executeErr == nil && runCtx.Err() != nil {
		executeErr = runCtx.Err()
	}
	if executeErr != nil {
		status := agent.ToolExecutionFailed
		if isMutating(spec.Effect) {
			status = agent.ToolExecutionIndeterminate
		}
		return agent.ToolResult{}, d.finishFailure(ctx, scope, record, status, "TOOL_EXECUTION_FAILED",
			"tool execution did not complete successfully", executeErr)
	}

	resultJSON, err := toolvalidation.CanonicalObjectJSON(result.Data)
	if err != nil {
		status := agent.ToolExecutionFailed
		if isMutating(spec.Effect) {
			status = agent.ToolExecutionIndeterminate
		}
		return agent.ToolResult{}, d.finishFailure(ctx, scope, record, status, "TOOL_OUTPUT_INVALID",
			"tool returned invalid structured output", err)
	}
	if len(spec.OutputSchema) > 0 {
		if err := d.deps.Validator.Validate(ctx, schemaKey(spec, "output"), spec.OutputSchema, resultJSON); err != nil {
			status := agent.ToolExecutionFailed
			if isMutating(spec.Effect) {
				status = agent.ToolExecutionIndeterminate
			}
			return agent.ToolResult{}, d.finishFailure(ctx, scope, record, status, "TOOL_OUTPUT_SCHEMA_INVALID",
				"tool output did not match the registered schema", err)
		}
	}

	resultDigest := digest(resultJSON)
	var persistedResult []byte
	output := append([]byte(nil), resultJSON...)
	if spec.OutputSensitivity == agent.SensitivityPublic || spec.OutputSensitivity == agent.SensitivityInternal {
		persistedResult = resultJSON
	} else {
		// Confidential/secret results never return to the Agent model context.
		output, _ = json.Marshal(map[string]any{"redacted": true, "result_digest": resultDigest})
	}
	if err := d.deps.Executions.CompleteToolExecution(ctx, scope.ProjectID, executionID, persistedResult, resultDigest, time.Now().UTC()); err != nil {
		// The capability may already have changed external state. Mark indeterminate;
		// never return success or permit automatic re-execution.
		_ = d.deps.Executions.FinishToolExecution(ctx, scope.ProjectID, executionID,
			agent.ToolExecutionIndeterminate, "RESULT_PERSIST_FAILED", "tool result persistence failed", time.Now().UTC())
		return agent.ToolResult{}, fmt.Errorf("tooldispatch: result persistence failed; reconcile before retry: %w", agent.ErrToolExecutionFailed)
	}
	if err := d.emitEvent(ctx, agent.ToolEvent{
		EventType: "tool.result", Scope: scope, ExecutionID: executionID,
		ToolName: spec.Name, ToolVersion: spec.Version, Effect: spec.Effect,
		Status: agent.ToolExecutionSucceeded, ResultDigest: resultDigest, OccurredAt: time.Now().UTC(),
	}); err != nil {
		return agent.ToolResult{}, err
	}
	return agent.ToolResult{Data: output}, nil
}

func (d *Dispatcher) finishFailure(
	ctx context.Context,
	scope agent.ToolScope,
	record agent.ToolExecutionRecord,
	status agent.ToolExecutionStatus,
	code, summary string,
	_ error,
) error {
	err := d.deps.Executions.FinishToolExecution(ctx, record.ProjectID, record.ID, status, code, truncate(summary, maxAuditTextBytes), time.Now().UTC())
	if err != nil {
		return fmt.Errorf("tooldispatch: failed to persist the execution outcome: %w", agent.ErrToolExecutionFailed)
	}
	eventErr := d.emitEvent(ctx, agent.ToolEvent{
		EventType: "tool.failed", Scope: scope, ExecutionID: record.ID,
		ToolName: record.ToolName, ToolVersion: record.ToolVersion,
		Effect: record.Effect, Status: status, ErrorCode: code, OccurredAt: time.Now().UTC(),
	})
	sentinel := agent.ErrToolExecutionFailed
	switch code {
	case "POLICY_DENIED":
		sentinel = agent.ErrToolPolicyDenied
	case "APPROVAL_REQUIRED", "APPROVAL_INVALID":
		sentinel = agent.ErrToolApprovalRequired
	}
	return errors.Join(fmt.Errorf("tooldispatch: %s: %w", summary, sentinel), eventErr)
}

// emitEvent persists a normalized tool lifecycle event when an event sink is wired.
func (d *Dispatcher) emitEvent(ctx context.Context, event agent.ToolEvent) error {
	if d.deps.Events == nil {
		return nil
	}
	if err := d.deps.Events.EmitToolEvent(ctx, event); err != nil {
		return fmt.Errorf("tooldispatch: persist %s event: %w", event.EventType, err)
	}
	return nil
}

func sameExecutionRequest(existing, requested agent.ToolExecutionRecord) bool {
	return existing.InputHash == requested.InputHash &&
		existing.ToolVersion == requested.ToolVersion &&
		existing.ProjectID == requested.ProjectID &&
		existing.SessionID == requested.SessionID &&
		existing.RunID == requested.RunID &&
		existing.ActorKind == requested.ActorKind &&
		existing.ActorID == requested.ActorID &&
		existing.ToolName == requested.ToolName &&
		existing.Effect == requested.Effect &&
		existing.ActionDigest == requested.ActionDigest
}

func replayExisting(existing, requested agent.ToolExecutionRecord) (agent.ToolResult, error) {
	if !sameExecutionRequest(existing, requested) {
		return agent.ToolResult{}, agent.ErrToolIdempotencyConflict
	}
	switch existing.Status {
	case agent.ToolExecutionSucceeded:
		if len(existing.ResultJSON) == 0 {
			if existing.ResultDigest == "" {
				return agent.ToolResult{}, agent.ErrToolReplayUnavailable
			}
			redacted, _ := json.Marshal(map[string]any{"redacted": true, "result_digest": existing.ResultDigest})
			return agent.ToolResult{Data: redacted}, nil
		}
		return agent.ToolResult{Data: append([]byte(nil), existing.ResultJSON...)}, nil
	case agent.ToolExecutionPending:
		return agent.ToolResult{}, agent.ErrToolExecutionInProgress
	case agent.ToolExecutionFailed, agent.ToolExecutionIndeterminate:
		return agent.ToolResult{}, agent.ErrToolExecutionFailed
	case agent.ToolExecutionDenied:
		return agent.ToolResult{}, agent.ErrToolPolicyDenied
	case agent.ToolExecutionApprovalRequired:
		return agent.ToolResult{}, agent.ErrToolApprovalRequired
	default:
		return agent.ToolResult{}, fmt.Errorf("tooldispatch: unknown stored execution status %q", existing.Status)
	}
}

func validateScope(scope agent.ToolScope, kind agent.ToolScopeKind) error {
	required := []string{scope.ProjectID, scope.SessionID, scope.RunID, scope.ActorID}
	for _, value := range required {
		if !validScopeValue(value) {
			return fmt.Errorf("tooldispatch: trusted project, session, run and actor scope are required")
		}
	}
	for _, value := range []string{
		scope.WorkspaceID, scope.ExperienceID, scope.ResourceType,
		scope.ResourceID, scope.Environment,
	} {
		if value != "" && !validScopeValue(value) {
			return fmt.Errorf("tooldispatch: scope contains an invalid identifier")
		}
	}
	switch scope.ActorKind {
	case agent.EventActorHuman, agent.EventActorAgent:
	default:
		return fmt.Errorf("tooldispatch: invalid actor kind %q", scope.ActorKind)
	}
	switch kind {
	case agent.ToolScopeProject:
	case agent.ToolScopeWorkspace:
		if scope.WorkspaceID == "" {
			return fmt.Errorf("tooldispatch: workspace-scoped tool requires workspace context")
		}
	case agent.ToolScopeExperience:
		if scope.ExperienceID == "" {
			return fmt.Errorf("tooldispatch: experience-scoped tool requires experience context")
		}
	case agent.ToolScopeResource:
		if scope.ResourceType == "" || scope.ResourceID == "" {
			return fmt.Errorf("tooldispatch: resource-scoped tool requires resource type and id")
		}
	default:
		return fmt.Errorf("tooldispatch: unsupported tool scope %q", kind)
	}
	return nil
}

func validScopeValue(value string) bool {
	return value != "" && len(value) <= 512 &&
		strings.TrimSpace(value) == value && !strings.ContainsRune(value, 0)
}

func isMutating(effect agent.Effect) bool {
	return effect == agent.EffectWrite || effect == agent.EffectExternal || effect == agent.EffectDestructive
}

func schemaKey(spec agent.ToolSpec, direction string) string {
	return spec.Name + "@" + spec.Version + "/" + direction
}

func newID(prefix string) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("tooldispatch: generate id: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(raw[:]), nil
}

func digest(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func truncate(value string, maxBytes int) string {
	value = strings.TrimSpace(value)
	if len(value) <= maxBytes {
		return value
	}
	return value[:maxBytes]
}

// RunInvoker binds the dispatcher to one immutable, platform-owned execution scope.
type RunInvoker struct {
	dispatcher *Dispatcher
	scope      agent.ToolScope
}

func NewRunInvoker(dispatcher *Dispatcher, scope agent.ToolScope) (*RunInvoker, error) {
	if dispatcher == nil {
		return nil, fmt.Errorf("tooldispatch: dispatcher is required")
	}
	if err := validateScope(scope, agent.ToolScopeProject); err != nil {
		return nil, err
	}
	return &RunInvoker{dispatcher: dispatcher, scope: scope}, nil
}

func (i *RunInvoker) Invoke(ctx context.Context, invocation agent.ToolInvocation) (agent.ToolResult, error) {
	if i == nil || i.dispatcher == nil {
		return agent.ToolResult{}, fmt.Errorf("tooldispatch: run invoker is not initialized")
	}
	return i.dispatcher.Dispatch(ctx, i.scope, invocation)
}

var _ agent.ToolInvoker = (*RunInvoker)(nil)
var _ agent.ToolDispatcher = (*Dispatcher)(nil)
