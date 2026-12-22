# STEP2 — Durable synchronization and webhook delivery

Status: 待实施

## Goal
Implement replayable, observable integration flows with idempotency and reconciliation.

## Change surface
- lib/integration/sync/
- lib/integration/webhook/
- db/migrations/
- docs/DATA_MODEL.md

## Implementation
1. Verify inbound webhook signature, timestamp and replay window.
2. Persist delivery/sync intent before network dispatch.
3. Apply field mappings through validated schemas.
4. Track cursor/checkpoint, attempt, response class, retry time and reconciliation report.
5. Use idempotency at the local application service and propagate downstream idempotency where supported.
6. Support dead-letter/manual review states.
7. Emit CloudEvents-compatible envelopes where interoperability is required.

## Verification
- go test ./...
- Duplicate, replay, out-of-order, timeout, retry and process restart tests.

## Completion criteria
At-least-once delivery is safe through idempotent handling; no false exactly-once guarantee.
