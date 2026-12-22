# STEP3 — Tool dispatcher, schema validation and policy

Status: 待实施

## Goal
Provide one secure execution path for all Agent-visible capabilities.

## Change surface
- lib/agent/tool.go
- lib/agent/dispatcher.go
- apps/factory/tools/
- apps/factory/policy/
- docs/AGENT_ENGINEERING.md
- docs/API.md

## Implementation
1. Extend ToolSpec with output schema, effect, required permission, scope, idempotency, timeout, audit category and sensitivity.
2. Canonicalize input and validate against JSON Schema 2020-12.
3. Resolve actor, organization, workspace, project, experience, environment and target resource.
4. Evaluate policy with deny-by-default semantics.
5. Reserve idempotency key before execution; input hash mismatch is a conflict.
6. Require approval token for configured high-risk actions; token binds to exact action digest and expiry.
7. Call a narrow application-service interface; never directly mutate another domain repository.
8. Persist ToolExecution, PolicyDecision and redacted result/error.

## Verification
- go test ./...
- Table-driven permission, scope, schema, approval, replay and idempotency-conflict tests.
- Fuzz canonicalization and schema-boundary inputs.

## Completion criteria
- Every mutating Agent action passes dispatcher authorization.
- No raw SQL, unrestricted shell, filesystem-wide access or arbitrary fetch tool is exposed.
- Denied and failed actions leave auditable reason records.
