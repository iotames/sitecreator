# STEP5 — Blueprint diff, review and approval

Status: 待实施

## Goal
Provide human review and immutable approval for a specific Blueprint candidate.

## Change surface
- apps/factory/blueprints/review/
- apps/factory/policy/
- db/migrations/
- docs/API.md
- docs/DATA_MODEL.md

## Implementation
1. Generate structured diff across goals, audiences, journeys, routes, schemas, tokens, integrations, quality and acceptance.
2. Display unresolved assumptions and missing evidence separately from approved facts.
3. Support reviewer comments and approve/reject/request-changes outcomes.
4. Bind approval to Blueprint version and canonical digest.
5. Any edit creates a new candidate and invalidates the former approval for the changed content.
6. Record actor, timestamp, decision, reason and policy version as append-only approval history.

## Verification
- go test ./...
- Approval permission, digest mismatch, concurrency and audit tests.

## Completion criteria
No Agent can mark a Blueprint approved; only an authorized human can approve the exact immutable version.
