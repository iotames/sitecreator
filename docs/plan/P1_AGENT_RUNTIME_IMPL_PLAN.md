# P1 — Agent Runtime and Governance Implementation Plan

Status: planned. Steps are executed in dependency order.

## Scope

Implement the Agent execution substrate on top of P0 contracts and EasyAdmin public infrastructure. Keep the code in reusable lib/agent where provider-neutral; persistence, adapters, HTTP and MCP wiring remain in apps/factory or later platform modules.

## Ordered slices

| Step | Deliverable | Depends on | Verification |
|---|---|---|---|
| 1 | Executor adapters, cancellation and lifecycle | P0 | fake executor contract and cancellation tests |
| 2 | Durable sessions, normalized events and handoff | Step 1 | migration, ordering, restart recovery tests |
| 3 | Tool dispatcher, JSON Schema, scope, policy and idempotency | Steps 1-2 | dispatcher matrix, fuzzing and conflict tests |
| 4 | EasyAdmin Task Center link, progress and recovery | Steps 2-3 | task integration and crash-recovery tests |
| 5 | MCP adapter and unified end-to-end path | Steps 3-4 | protocol tests and HTTP/MCP policy parity |

## Implementation constraints

- Do not create a second task scheduler.
- Do not persist raw secrets or unrestricted provider transcripts.
- Keep provider-specific event payloads in adapters; application behavior uses normalized events.
- Run one executor per execution run; handoff is a persisted transition.
- Long-running calls use durable tasks, cancellation and bounded retries.
- A model response is a proposal until an authorized service commits its effect.

## Risks and rollback

- Event ordering races: enforce unique(session_id, sequence_no) and allocate sequence transactionally.
- Duplicate side effects: reserve idempotency before external execution and require adapters to honor downstream idempotency where possible.
- Provider failure: record a terminal or waiting state, retain the input context and allow explicit retry/handoff.
- Permission bypass: all transport adapters call one dispatcher; add parity tests.
- Data migration rollback: retain prior schema and checkpoint, avoid destructive cleanup in this phase.

## Completion evidence

Update each STEP with actual tests and migration results. P1 is complete only when a restart test proves that session/task/event state is reconstructable and all tool effects are governed by the dispatcher.
