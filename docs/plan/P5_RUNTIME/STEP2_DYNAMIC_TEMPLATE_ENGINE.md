# STEP2 — Runtime template loading and development reload

Status: 待实施

## Goal
Load controlled Go templates and static HTML/CSS/ESM assets at runtime so permitted edits are visible in preview without frontend build or ordinary Go process restart.

## Change surface
- lib/rendering/templates/
- lib/rendering/assets/
- apps/delivery/preview/
- tests/runtime/

## Implementation
1. Define an asset-source interface with workspace and immutable-release implementations.
2. Restrict file resolution to canonical approved roots; reject traversal and symlink escape.
3. Parse Go html/template with an allowlisted function map and contextual escaping.
4. Track content and file revisions; invalidate only affected template/component caches.
5. Provide explicit invalidation plus filesystem event observation for development workspaces.
6. Serve native ESM and CSS from the current approved revision with proper content type and cache policy.
7. Production reads immutable snapshots and does not watch workspaces.

## Verification
- go test ./...
- Temporary workspace edit/reload test.
- Acceptance: save asset, request preview again, observe new output without frontend build or process restart.

## Completion criteria
Development edits take effect safely; production output remains immutable and rooted in a release snapshot.
