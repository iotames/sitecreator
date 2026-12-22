# STEP2 — Durable sessions, events and handoff

Status: 待实施

## Goal
Persist Agent session identity, normalized event history, checkpoints and explicit executor handoff so process restart or provider replacement does not lose project state.

## Change surface
- lib/agent/session.go
- lib/agent/event.go
- lib/agent/handoff.go
- apps/factory/agentstore/
- db/migrations/
- docs/DATA_MODEL.md

## Implementation
1. Define repository ports in lib/agent; keep SQL and EasyAdmin imports out of reusable contracts.
2. Add AgentProfile, AgentSession, AgentEvent and AgentHandoff schema with project/workspace ownership.
3. Enforce unique session sequence and append-only event history.
4. Store event schema version, actor, correlation, causation, timestamps and redacted payload.
5. Add checkpoint/summary projections rebuildable from events.
6. Handoff records include source/target executor, goal, completed/remaining work, files/commit, decisions, blockers and last verified result.
7. Implement restart recovery and consistency checks.

## Verification
- go test ./...
- Database integration tests for concurrent event append, duplicate sequence, rollback and restart recovery.

## Completion criteria
- Event order is deterministic per session.
- Session state can be rebuilt after restart.
- Handoff is durable, not a prompt-only summary.
- Event and session records remain project-scoped.
