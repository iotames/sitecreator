# P1 — Agent Runtime and Governance Implementation Plan

Status: 实施中

## Scope

Implement the Agent execution substrate on top of P0 contracts and EasyAdmin public infrastructure. Keep provider-neutral contracts in `lib/agent`; persistence, SQL adapters, HTTP and MCP wiring remain in `apps/factory` or later platform modules.

## Ordered slices

| Step | Deliverable | Depends on | Status | Verification |
|---|---|---|---|---|
| 1 | Executor adapters, cancellation, timeout and lifecycle | P0 | Implemented and accepted (STEP doc deleted) | fake executor, lifecycle rollback and timeout tests |
| 2 | Durable sessions, normalized events, checkpoints and handoff | Step 1 | Implemented and accepted (STEP doc deleted) | concurrency, transactional rollback, restart and replay tests |
| 3 | Tool dispatcher, JSON Schema, project/resource scope, policy and idempotency | Steps 1-2 | Partial; core path, persistence and tests implemented; real policy adapter and approval verifier pending | allow/deny/approval/replay/scope and database integration tests |
| 4 | EasyAdmin Task Center link, progress and recovery | Steps 2-3 | Partial; adapter in `internal/agenttask` with architecture tests; durable integration verification pending | real PersistedCenter, restart/cancel/failure-injection and TaskLink/task convergence tests |
| 5 | MCP adapter and unified end-to-end path | Steps 3-4 | Planned | protocol tests and HTTP/MCP policy parity |

## Implementation constraints

- Do not create a second task scheduler.
- Do not persist raw secrets or unrestricted provider transcripts.
- Keep provider-specific event payloads in adapters; application behavior uses normalized events.
- Run one executor per execution run; handoff is a persisted transition.
- Long-running calls use EasyAdmin's persisted Task Center, cancellation and bounded retries.
- A model response is a proposal until an authorized service commits its effect.
- Session state and corresponding lifecycle event must commit or roll back together.
- Event sequence allocation belongs to the persistent repository transaction.

## Risks and rollback

- Event ordering races: allocate sequence transactionally and enforce unique(session_id, sequence_no).
- Duplicate side effects: reserve idempotency before external execution and require adapters to honor downstream idempotency where possible.
- Provider failure: record a terminal or waiting state, retain input context and allow explicit retry/handoff.
- Permission bypass: all transport adapters call one dispatcher; add parity tests.
- Data migration rollback: keep additive DDL and non-destructive schema evolution.

## Completion evidence

Update each remaining STEP with actual CI/test evidence. The Task Center adapter is source-committed and architecture-tested but not yet durable-integration-verified. P1 is complete only when restart/replay is proven, tool effects are governed by one dispatcher, and task/event state is durably recoverable.
