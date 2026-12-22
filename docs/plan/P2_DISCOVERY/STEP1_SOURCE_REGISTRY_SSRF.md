# STEP1 — Source registry and safe locator policy

Status: 待实施

## Goal
Define source types and a safe registry. Web sources must be protected against SSRF, DNS rebinding and unsafe redirects.

## Change surface
- lib/discovery/source.go
- lib/discovery/policy.go
- apps/factory/discovery/
- lib/discovery/*_test.go

## Implementation
1. Model source key, source type, original/normalized locator, project scope, rights/authorization state and inspection policy.
2. Allow only explicit schemes and bounded content types.
3. Resolve and validate every A/AAAA answer; reject loopback, private, link-local, multicast, reserved and metadata ranges.
4. Revalidate redirect targets and actual connection destinations.
5. Enforce redirect, response-byte, duration, page-count, depth, concurrency and per-host rate limits.
6. Record rejected/visited/skipped locators with reason.
7. Keep credentials as references, never URL-embedded values.

## Verification
- go test ./...
- SSRF, DNS rebinding, alternate IP notation, redirect-to-private, oversized response and timeout test matrix.

## Completion criteria
Unsafe destinations fail closed; scan budgets and skip reasons are durable; no arbitrary unrestricted URL fetch tool exists.
