# STEP1 — Connector registry and credential boundary

Status: 待实施

## Goal
Define secure, versioned connectors for external systems with declared operations, credentials, scopes and failure behavior.

## Change surface
- lib/integration/connector/
- apps/factory/connections/
- docs/DATA_MODEL.md
- docs/API.md

## Implementation
1. Define connector manifest: key/version, capabilities, auth schema, scopes, rate limits, timeout and idempotency behavior.
2. Store project connection separately from connector implementation and reference credentials by opaque key.
3. Test credentials without exposing their values in API, logs, Agent context or frontend assets.
4. Enforce per-project/per-environment permissions.
5. Expose health and redacted config only.
6. Keep vendor SDKs in adapters, not domain contracts.

## Verification
- go test ./...
- Secret-leak, scope, connector-version and permission tests.

## Completion criteria
A connector is explicit, least-privilege, auditable and testable without leaking credential material.
