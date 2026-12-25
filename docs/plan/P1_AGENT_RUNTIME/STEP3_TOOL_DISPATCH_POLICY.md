# STEP3 — Central Tool Dispatcher, Schema Validation and Policy

状态：实施中

当前进展：核心路径与持久化适配器已实现；真实 Permission Policy/Approval 集成待接入。

## Goal

Provide one secure execution path for every Agent-visible capability. Executors submit only a registered tool name and untrusted arguments. Project/resource/session/run/actor identity is bound by the platform, and a proposal cannot execute until schema, policy, approval and idempotency checks pass.

## Change surface

- `lib/agent/contracts.go`
- `lib/agent/registry.go`
- `lib/agent/tool_security.go`
- `lib/agent/repository.go`
- `internal/toolvalidation/validator.go`
- `internal/toolvalidation/validator_test.go`
- `internal/tooldispatch/dispatcher.go`
- `internal/tooldispatch/dispatcher_test.go`
- `internal/agentstore/store.go`
- `internal/agentstore/schema.go`
- `internal/agentstore/sqlite/sitecreator/tool_execution*.sql`
- `internal/agentstore/sqlite/sitecreator/tool_policy_decision*.sql`
- `internal/agentstore/store_test.go`
- `cmd/sitecreator/main.go`

## Implemented

1. [x] Extend ToolSpec with input/output schema, effect, resource scope, required permission, idempotency, timeout, approval, audit and data-sensitivity metadata.
2. [x] Store immutable ToolSpec snapshots in the registry and freeze registration before runtime starts.
3. [x] Validate strict JSON input: reject duplicate keys, trailing documents, non-object roots and oversized values.
4. [x] Add JSON Schema 2020-12 validation with internal fragment references only; external URL/file references are denied.
5. [x] Bind trusted Project/Workspace/Experience/Resource, Session, Run and Actor scope outside executor arguments.
6. [x] Evaluate policy fail-closed; policy backend errors and explicit denials never invoke the Tool.
7. [x] Bind action approval to a digest containing trusted scope, input digest and security-relevant tool manifest fields.
8. [x] Reserve idempotency before execution; reject mismatched request reuse and never automatically retry an indeterminate mutating effect.
9. [x] Allow an approval-required reservation to resume once after a token is supplied; concurrent approval retries cannot both resume.
10. [x] Persist ToolExecution and PolicyDecision records; raw arguments are not persisted and confidential/secret outputs store digest only.
11. [x] Bound execution timeout and classify mutating execution or result-persistence failures as indeterminate.
12. [x] Add tests for allow/deny, scope, schema, approval, idempotent replay, approval retry, sensitive outputs, policy backend failure and indeterminate side effects.
13. [x] Verify current exact HEAD on full root CI, including race detector and module metadata.
14. [ ] Implement and connect a real project permission/policy adapter and durable approval verifier; current dispatcher correctly requires injected ports and denies on policy backend error.
15. [ ] Add fuzz/property tests for strict JSON canonicalization and schema boundary parsing.
16. [ ] Add ToolExecution event emission through the normalized Agent event stream.

## Execution order

1. Register immutable tools at the composition root before runtime start.
2. Resolve trusted run scope from authenticated platform/task state.
3. Strictly canonicalize arguments and validate the registered schema.
4. Create the idempotency reservation.
5. Evaluate project/resource policy and persist the decision.
6. Verify approval against exact action digest when required.
7. Invoke the narrow Tool adapter under a bounded context.
8. Validate output, persist result digest/redacted result and normalized events.
9. Return only after the durable result boundary; indeterminate side effects are reconciled, never blindly replayed.

## Verification

- `go test ./...` at repository root.
- `go test -race ./...` for the root and nested Go modules.
- Table-driven tests for scope/effect/policy/approval/timeout/replay.
- Schema tests for JSON Schema 2020-12, duplicate keys, trailing data, nested refs, forbidden external refs and payload limits.
- Database integration tests for unique idempotency reservations, legal state transitions, policy audit foreign keys and sensitive result retention.

## Completion criteria

- All Agent tool transports call the same dispatcher.
- No tool can select its own Project/Workspace/Resource/Actor identity.
- No policy error defaults to allow.
- A write/external/destructive action has permission metadata and idempotency; destructive actions require approval.
- A failed/unknown mutating result cannot be automatically executed again.
- Policy and tool execution outcomes remain auditable after process restart.
- A concrete policy adapter and approval verifier are connected before any mutating tool is exposed.
