# STEP1 — Runtime manifest and route resolution

Status: 待实施

## Goal
Define runtime compatibility and deterministic request resolution by experience, environment, channel, locale, host and route.

## Change surface
- lib/rendering/runtime/
- apps/delivery/runtime/
- docs/DATA_MODEL.md
- docs/API.md

## Implementation
1. Define RuntimeManifest with runtime version, supported component contract, channel and template capabilities.
2. Bind each ExperienceInstance to environment, pack-set digest, runtime version and content snapshot policy.
3. Resolve domain/host, channel, locale, route pattern and access policy in an explicit order.
4. Detect duplicate/ambiguous route patterns before activation.
5. Keep preview route resolution isolated from public production environment.
6. Resolve public requests only against an immutable release; never inspect mutable workspaces.

## Verification
- go test ./...
- Route conflict, host binding, locale and runtime compatibility tests.

## Completion criteria
A public request deterministically resolves to one compatible immutable experience instance and route.
