# STEP1 — Executor adapters and normalized lifecycle

Status: 已实现，待 CI 复验

## Goal

Extend the provider-neutral Executor contract with deterministic lifecycle, bounded execution and normalized failures. Local and third-party executors are replaceable without leaking provider-specific process/session semantics into domain services.

## Change surface

- lib/agent/contracts.go
- lib/agent/executor_registry.go
- lib/agent/executor_registry_test.go
- lib/agent/executor_runtime_test.go
- lib/agent/executor_supervisor.go
- lib/agent/executor_supervisor_test.go
- cmd/sitecreator/main.go
- apps/factory/module.go

## Implementation evidence

1. [x] Define stable ExecutorSpec including capability manifest, concurrency ceiling, default timeout and hard timeout ceiling.
2. [x] Keep RunID/SessionID platform-owned and inject run-scoped ToolInvoker and normalized ExecutionEventSink ports.
3. [x] Add explicit concurrency-safe ExecutorRegistry; reject duplicates and malformed metadata.
4. [x] Freeze registration before adapter startup so runtime discovery cannot mutate the executor set.
5. [x] Add cancellable executor leases and guaranteed permit release.
6. [x] Enforce request timeout no longer than adapter maximum; normalize timeout/cancellation/provider failures.
7. [x] Add optional Start/Ready/Stop lifecycle with sorted startup, reverse shutdown and rollback.
8. [x] Retry failed Stop operations while retaining degraded state.
9. [ ] Add a real executor adapter only after its process/API contract and permissions are verified. This is deliberately not guessed or enabled by default.

## Verification

- cd lib/agent && go test ./...
- cd lib/agent && go test -race ./...
- cd lib/agent && go vet ./...
- Root CI Go formatting and architecture checks.

## Completion criteria

- Stateless and stateful adapters share one Executor contract.
- Cancellation and timeout are propagated and classified.
- Provider raw events are normalized before application services see them.
- Registry rejects duplicate keys and incompatible metadata.
- Executor concurrency limits are enforced and cancellable.
- Provider session ID is not required to reconstruct platform identity.
- Startup rollback and reverse-order shutdown are covered by tests.

The STEP remains pending final CI evidence. A concrete provider adapter is a separately gated adapter implementation, not a reason to register an unverified provider contract in the default binary.
