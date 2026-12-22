# STEP4 — EasyAdmin Task Center integration and recovery

Status: 待实施

## Goal
Connect Agent work to EasyAdmin's durable task center without creating a second scheduler or losing domain-level task identity.

## Change surface
- apps/factory/tasks/
- apps/factory/agent/
- lib/agent/handoff.go
- docs/DATA_MODEL.md
- docs/API.md

## Implementation
1. Introduce TaskLink mapping SiteCreator aggregate/session/tool execution to EasyAdmin task ID.
2. Register task handlers explicitly at the application composition boundary.
3. Submit long-running executor and tool operations through the persisted task facility.
4. Normalize progress, waiting, cancellation, retry, timeout and terminal states.
5. Recover interrupted tasks after process restart according to retry policy.
6. Ensure task cancellation reaches executor process/context.
7. Write Agent events and audit transitions before reporting terminal completion.

## Verification
- go test ./...
- Integration tests for process restart, task cancellation, handler registration and terminal-state recovery.

## Completion criteria
- Long-running Agent work is visible in EasyAdmin Task Center.
- SiteCreator reconstructs task context from TaskLink/events.
- No unowned goroutines or parallel general task scheduler exist.
