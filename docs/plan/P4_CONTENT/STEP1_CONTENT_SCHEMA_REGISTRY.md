# STEP1 — Versioned content type and schema registry

Status: 待实施

## Goal
Implement ContentType manifests backed by JSON Schema with versioning and compatibility rules.

## Change surface
- lib/content/types/
- apps/cms/schema/
- docs/DATA_MODEL.md
- docs/STANDARDS.md

## Implementation
1. Define stable content type key, owner pack, semantic version, JSON Schema and lifecycle metadata.
2. Validate the schema itself before registration.
3. Bind every content revision to exact content type/schema version.
4. Define compatible, conditionally compatible and breaking schema change categories.
5. Add schema migration/preview contract; never rewrite historical revisions silently.
6. Keep domain-specific types in solution packs and generic editorial types in the shared content service.

## Verification
- go test ./...
- JSON Schema valid/invalid payload and compatibility fixture tests.

## Completion criteria
Every content entry validates against an immutable schema version and schema changes are reviewable.
