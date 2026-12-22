# STEP3 — Second, materially different experience proof

Status: 待实施

## Goal
Validate that the platform is not accidentally specialized for a B2B product catalog/website by implementing a second experience pattern.

## Change surface
- examples/second-experience/
- docs/case-studies/second-experience/
- tests/solutionpacks/second-experience/

## Implementation
1. Select a different experience kind, preferably knowledge/documentation hub or customer portal.
2. Define its own audiences, journeys, IA, domain model, quality profile and Blueprint.
3. Reuse project, discovery, Blueprint, content, asset, runtime, Agent, quality and release foundations.
4. Use only generic/shared packs and its own solution pack; no Jianye import or dependency.
5. Exercise a distinct interaction and data model that the Jianye pilot does not cover.
6. Record gaps and feed only genuinely reusable changes back to the platform core.

## Verification
- go test ./...
- Dependency scan proving no Jianye-specific package imports.
- End-to-end second experience acceptance suite.

## Completion criteria
The second experience demonstrates reuse of the platform core without cloning the catalog workflow or Jianye data.
