# STEP1 — Executor adapters and normalized lifecycle

Status: 实施中

## Goal

Extend the provider-neutral Executor contract with a deterministic adapter lifecycle. Local and third-party executors must be replaceable without leaking provider-specific process/session semantics into domain services.

## Change surface

- lib/agent/contracts.go
- lib/agent/executor_registry.go
- lib/agent/executor_registry_test.go
- lib/agent/registry.go

## Implementation actions

1. [x] Define ExecutorSpec with stable key, version, description, capabilities and maximum concurrent runs.
2. [x] Extend Executor contract to expose its manifest; platform-owned RunID/SessionID are part of ExecutionRequest.
3. [x] Add explicit concurrency-safe ExecutorRegistry with duplicate and metadata validation.
4. [x] Add context-aware executor leases that enforce MaxConcurrentRuns and release safely.
5. [x] Add tests for lookup, duplicate registration, invalid metadata, sorted/detached listing, concurrency limits and cancellation.
6. [ ] Add adapter start/stop/readiness lifecycle and normalized timeout/cancellation results.
7. [ ] Add contract tests for timeout, cancellation, process exit and provider failure.
8. [ ] Add a real executor adapter only after its process/API contract and permissions are verified.

## Verification

- cd lib/agent && go test ./...
- cd lib/agent && go vet ./...
- Root CI Go formatting and architecture checks.

## Completion criteria

- Fake and real adapters pass the same contract suite.
- Cancellation and timeout propagate.
- Provider raw events are normalized before application services see them.
- Registry rejects duplicate keys and incompatible versions.
- Executor concurrency limits are enforced and cancellable.
- Provider session ID is not required to reconstruct platform identity.

## Implementation notes

The current implementation covers versioned executor metadata, explicit registration, metadata validation, deterministic discovery and concurrency leases. Start/stop/readiness lifecycle, timeout normalization and a real adapter remain unimplemented; keep this step in progress until those checks pass.
