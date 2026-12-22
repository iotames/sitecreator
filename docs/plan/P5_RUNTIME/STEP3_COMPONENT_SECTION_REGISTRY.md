# STEP3 — Versioned component and section registry

Status: 待实施

## Goal
Define explicit reusable components and page sections with versioned manifests, slots, states and validated properties.

## Change surface
- lib/rendering/components/
- lib/rendering/sections/
- pack manifests
- docs/EXPERIENCE_CAPABILITY_MODEL.md

## Implementation
1. Define component key/version, description, slots, variants, property schema and asset references.
2. Define accessibility contract and responsive behavior.
3. Define section composition schema and allowed nested/related component rules.
4. Register manifests explicitly from selected packs at composition/instance activation.
5. Reject unknown component keys, incompatible versions and invalid properties.
6. Keep component identity separate from a specific route/page type.
7. Add deterministic fixture renderer for tests.

## Verification
- go test ./...
- Manifest compatibility, invalid property, missing component and deterministic registry tests.

## Completion criteria
Every page section references an explicit compatible component version; no reflection or directory scanning is required.
