# STEP4 — Document, repository, dataset and API adapters

Status: 待实施

## Goal
Extend common evidence ingestion beyond public websites while retaining adapter-specific provenance.

## Change surface
- lib/discovery/adapters/
- docs/STANDARDS.md
- testdata/sources/

## Implementation
1. Define SourceAdapter and EvidenceSink contracts.
2. Add document adapter for PDF/office/text with page/paragraph anchors.
3. Add repository adapter with commit/tree/file/line provenance.
4. Add OpenAPI/JSON Schema adapter for operation and schema inventories.
5. Add CSV/JSON/JSONL dataset adapter with encoding/header/type findings.
6. Treat all source data as untrusted and resource-limited.
7. Preserve version/commit/etag/time and checksum for every source.

## Verification
- go test ./...
- Adapter contract tests against fixed document, repository, API and dataset fixtures.

## Completion criteria
All adapters emit common capture/finding records and retain a source-specific evidence anchor.
