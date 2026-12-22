# STEP4 — Integration, quality profile and acceptance model

Status: 待实施

## Goal
Make integrations and quality requirements explicit design inputs rather than implementation surprises.

## Change surface
- lib/experience/integration.go
- lib/experience/acceptance.go
- apps/factory/blueprints/
- docs/QUALITY_MODEL.md
- docs/STANDARDS.md

## Implementation
1. Model integration direction, external system, operation, data categories, auth scope, trust level, rate limits and failure mode.
2. Model project quality profile with required dimensions and policy thresholds.
3. Define acceptance cases with preconditions, steps, expected outcome, evidence type and execution/manual review mode.
4. Bind each journey and requirement to one or more acceptance cases.
5. Ensure secret references are not embedded in Blueprint.
6. Provide baseline profile covering functional, visual, accessibility, performance, discoverability, content/data, security/privacy, localization and resilience.

## Verification
- go test ./...
- Schema tests for missing quality dimension, invalid integration scope and unbound primary journey.

## Completion criteria
The Blueprint can produce an implementation plan and a traceable acceptance suite.
