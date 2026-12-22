# STEP4 — Pack upgrade, migration and rollback governance

Status: 待实施

## Goal
Make pack lifecycle safe across versions, data schema changes, deprecation and rollback.

## Change surface
- lib/solutionpacks/upgrade/
- db/migrations/
- docs/API.md
- tests/solutionpacks/upgrade/

## Implementation
1. Generate compatibility report for target pack version.
2. Preview schema/data migrations and affected capabilities.
3. Classify migration reversible, compensatable or one-way.
4. Require backup/checkpoint before stateful migrations.
5. Apply migrations with explicit approval and audit.
6. Preserve old pack/runtime versions for existing releases.
7. Provide rollback or documented recovery for each supported upgrade path.
8. Validate licenses and dependency compatibility before activation.

## Verification
- go test ./...
- Upgrade/compatibility/migration preview/rollback integration tests.

## Completion criteria
Pack upgrades do not mutate released experiences silently and all supported paths have verified rollback/recovery.
