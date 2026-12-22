# STEP1 — Executor adapters and normalized lifecycle

Status: 待实施

## Goal
Extend the provider-neutral Executor contract with a deterministic adapter lifecycle. Local and third-party executors must be replaceable without leaking provider-specific process/session semantics into domain services.

## Change surface
- lib/agent/executor.go
- lib/agent/adapter.go
- lib/agent/registry.go
- lib/agent/executor_test.go

## Implementation
1. Define executor manifest: key, version, capabilities, supported modalities, limits and health state.
2. Define execution request/result with context, task/session identity, workspace root and cancellation.
3. Normalize started, output delta, tool request, progress, waiting, completed, failed and cancelled events.
4. Implement explicit registry and constructor injection; no init or reflection.
5. Implement a deterministic fake executor for tests.
6. Add a real adapter only after verifying its public process/API contract.
7. Pin one executor to one run; changing executor requires a later persisted handoff.

## Verification
- cd lib/agent && go test ./...
- cd lib/agent && go vet ./...

## Completion criteria
- Fake and real adapters pass the same contract suite.
- Cancellation and timeout propagate.
- Provider raw events are normalized before application services see them.
- Registry rejects duplicate keys and incompatible versions.
- Provider session ID is not required to reconstruct platform identity.
