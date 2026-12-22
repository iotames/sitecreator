# STEP1 — Pack manifest and version registry

Status: 待实施

## Goal
Define explicit capability/solution pack manifests and deterministic compatibility/dependency resolution.

## Change surface
- lib/solutionpacks/manifest/
- lib/solutionpacks/registry/
- docs/EXPERIENCE_CAPABILITY_MODEL.md
- docs/DATA_MODEL.md

## Implementation
1. Define pack key/version/kind/owner/license/description.
2. Declare supported experience kinds, channels and runtime/API compatibility.
3. Declare required, optional and conflicting dependencies.
4. Declare services, tools, events, routes, schemas, migrations, components, permissions and acceptance suites.
5. Validate manifest and dependency graph before activation.
6. Resolve immutable versions deterministically; expose conflict report and activation plan.
7. Register explicitly at composition/instance boundary; no init/reflection scanning.

## Verification
- go test ./...
- Manifest validation, dependency graph, conflict and compatibility tests.

## Completion criteria
Packs can be inspected and resolved before activation; incompatible packs fail with actionable diagnostics.
