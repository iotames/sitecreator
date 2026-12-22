# STEP5 — Immutable release, approval, deployment and rollback

Status: 待实施

## Goal
Bind every production deployment to a reproducible immutable release and provide an auditable rollback path.

## Change surface
- lib/delivery/release/
- lib/delivery/deploy/
- apps/delivery/
- db/migrations/
- docs/DATA_MODEL.md
- docs/API.md

## Implementation
1. Build canonical release manifest binding source commit, pack set, runtime, components, content, config and artifact digests.
2. Validate required quality reports and human-review evidence.
3. Bind approval to release digest, target environment and policy.
4. Package immutable assets and verify checksums before activation.
5. Perform environment switch through an explicit deployment adapter.
6. Run post-switch health checks and record result.
7. Roll back by selecting a previously approved release; preserve deployment/rollback event history.
8. Correlate operations with OpenTelemetry but keep audit records separate.

## Verification
- go test ./...
- Reproducible artifact, approval-denial, deployment failure and rollback integration tests.

## Completion criteria
A release is attributable, quality-gated, approved, immutable and recoverable to a prior known-good version.
