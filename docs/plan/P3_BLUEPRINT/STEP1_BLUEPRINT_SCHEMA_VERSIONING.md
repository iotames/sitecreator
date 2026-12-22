# STEP1 — Blueprint schema and versioned repository

Status: 待实施

## Goal
Expand the current technology-neutral Experience Blueprint into a complete, immutable and reviewable engineering specification.

## Change surface
- lib/experience/blueprint.go
- lib/experience/schema/
- apps/factory/blueprints/
- docs/EXPERIENCE_CAPABILITY_MODEL.md
- docs/DATA_MODEL.md

## Implementation
1. Define JSON Schema 2020-12 for the Blueprint envelope and each major section.
2. Include problem/outcomes, kind/channels/locales/environments, audience, journeys, IA, domain schema refs, design system, integration, quality and acceptance.
3. Add canonicalization and digest calculation with deterministic map/key handling.
4. Add BlueprintVersion repository port and immutable candidate state.
5. Separate schema validation errors from business completeness warnings.
6. Preserve evidence references and confidence/status for all source-derived claims.
7. Add fixture Blueprints for catalog, knowledge/documentation, portal and workflow experiences.

## Verification
- cd lib/experience && go test ./...
- JSON Schema fixture tests and canonical digest stability tests.

## Completion criteria
A Blueprint round-trips with stable digest; invalid schemas fail; all references are versioned and source-evidence aware.
