# STEP2 — Durable sessions, events and handoff

Status: 实施中，等待完整 CI 与最终一致性复核

## Goal

Persist Agent profile/session identity, normalized append-only event history, checkpoints and explicit executor handoff. Process restart and provider replacement must not lose platform-owned project state.

## Change surface

- `lib/agent/session.go`
- `lib/agent/event.go`
- `lib/agent/handoff.go`
- `lib/agent/repository.go`
- `lib/agent/replay.go`
- `apps/factory/agentstore/schema.go`
- `apps/factory/agentstore/store.go`
- `apps/factory/agentstore/event_sink.go`
- `apps/factory/agentstore/store_test.go`
- `apps/factory/agentstore/sqlite/sitecreator/*.sql`
- `apps/factory/module.go`
- `cmd/sitecreator/main.go`
- `go.mod / go.sum`
- EasyAdmin dependency: `infra/db.DB.RegisterSQLSource`, Context-aware SQL and `WithTx` (pinned submodule commit; see PR #4).

## Implementation record

1. [x] Define project-scoped AgentProfile, AgentSession, AgentEventDraft/AgentEvent, AgentCheckpoint and AgentHandoff domain records.
2. [x] Keep SQL, SQLite driver and EasyAdmin imports out of `lib/agent`; expose repository ports only.
3. [x] Add SQLite DDL for profile, session, append-only event, checkpoint and handoff, with project-scoped indexes and session sequence uniqueness.
4. [x] Register module-owned, namespaced SQL through EasyAdmin's shared DB; fail startup on schema setup error.
5. [x] Persist session creation and `session.started` event in one transaction.
6. [x] Persist session lifecycle transition and matching lifecycle event in one transaction.
7. [x] Allocate event sequence transactionally and persist before the EventSink returns success.
8. [x] Persist checkpoints against existing session sequence; require monotonic checkpoint sequence.
9. [x] Persist handoff request, session waiting state and `handoff.requested` event atomically.
10. [x] Complete handoff, switch executor, increment context version, resume session and append `handoff.completed` atomically.
11. [x] Add replay projection from a checkpoint plus contiguous event tail, and full event stream replay.
12. [x] Add integration tests for concurrent appends, restart recovery, checkpoint replay, project scope, handoff replay and rollback of a failed lifecycle transaction.
13. [ ] Verify current HEAD on full CI including race detector; fix all failures before marking complete.
14. [ ] Add service-level authorization/target-executor validation before exposing lifecycle operations to HTTP/MCP.

## Data invariants

- Event order is assigned by the store, never accepted from an executor.
- `UNIQUE(session_id, sequence_no)` is a second-line concurrency guard.
- A session starts at sequence zero and its first committed event is `session.started`.
- Profile and session lookups require project ID in the predicate.
- A new session's executor must match its active profile.
- Checkpoint state must identify the same project/session and sequence.
- Handoff source must match the active session executor; one pending handoff per session.
- Terminal/lifecycle transitions use expected-state predicates and event writes in the same transaction.
- Provider session identifiers remain adapter metadata, not platform primary keys.

## Verification

- Root CI: module metadata/tidy, per-module tests, vet, gofmt, build, architecture checks.
- Agent store integration: concurrent sequence allocation, database close/reopen, replay from checkpoint and full stream, transaction rollback, cross-project isolation.
- Run the race detector for all root and nested Go modules.

## Completion criteria

- Session state can be reconstructed after process restart from durable event history and checkpoint.
- A failed lifecycle event insert rolls back its accompanying session state update.
- Executor handoff is durable and contains goal, completed/remaining work, artifacts, decisions, blockers and last verified tests.
- All tests and race checks pass on the exact PR HEAD.
