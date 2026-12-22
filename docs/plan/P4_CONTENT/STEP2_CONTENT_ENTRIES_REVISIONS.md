# STEP2 — Content entries, revisions and relations

Status: 待实施

## Goal
Implement reusable content entities and immutable revision history with typed relationships.

## Change surface
- lib/content/entries/
- lib/content/relations/
- apps/cms/api/
- db/migrations/
- docs/DATA_MODEL.md

## Implementation
1. Implement entry create/read/update/query using stable public keys.
2. Store immutable revision with schema version, actor and provenance.
3. Use optimistic concurrency for draft updates.
4. Implement typed relations and taxonomy assignment with ownership validation.
5. Keep PageComposition separate from content entities.
6. Provide APIs for listing, detail, revision diff and restore-to-new-revision.
7. Ensure project/experience scope is checked in service and repository.

## Verification
- go test ./...
- Transaction, optimistic concurrency, cross-project access and relation integrity tests.

## Completion criteria
One product/article/entity can be referenced across multiple pages without duplicated source-of-truth fields.
