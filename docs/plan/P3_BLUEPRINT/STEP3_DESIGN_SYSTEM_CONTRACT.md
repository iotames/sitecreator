# STEP3 — Design tokens and component mapping contract

Status: 待实施

## Goal
Define reusable, versioned design tokens and component/interaction contracts that are independent from a single site template.

## Change surface
- lib/experience/designsystem.go
- lib/rendering/manifest/
- docs/EXPERIENCE_CAPABILITY_MODEL.md
- tests/designsystem/

## Implementation
1. Define semantic token groups: color, typography, spacing, dimensions, borders, elevation, motion and breakpoints.
2. Define component identity/version, slots, variants, properties, states and responsive behavior.
3. Define accessibility contract for names, roles, keyboard and focus expectations.
4. Link Blueprint component needs to exact component manifest versions.
5. Record visual evidence references used to derive tokens and patterns.
6. Distinguish global brand tokens from component-local defaults.

## Verification
- go test ./...
- Token schema, component manifest compatibility and missing-token tests.

## Completion criteria
A Blueprint resolves each component and token reference to a compatible version and evidence source.
