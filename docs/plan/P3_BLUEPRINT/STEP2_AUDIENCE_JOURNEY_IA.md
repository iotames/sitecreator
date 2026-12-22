# STEP2 — Audience, journey and information architecture model

Status: 待实施

## Goal
Represent audiences, user/machine journeys and route/resource information architecture as typed, traceable entities.

## Change surface
- lib/experience/journey.go
- lib/experience/ia.go
- apps/factory/blueprints/
- docs/DATA_MODEL.md

## Implementation
1. Define audience needs, constraints, access class and locale scope.
2. Define journey actor, trigger, ordered steps, decisions, alternate/failure paths and measurable success outcome.
3. Define information nodes for route, resource, navigation group, search surface and external destination.
4. Validate unique keys, parent ownership, cycles, duplicate routes and missing references.
5. Bind journey steps to route/resource/capability references.
6. Ensure one project may contain multiple experiences and one experience may expose multiple channels.

## Verification
- go test ./...
- Graph cycle, duplicate key, route uniqueness and orphan reference tests.

## Completion criteria
Every primary journey maps to information architecture and includes at least one failure/alternate behavior.
