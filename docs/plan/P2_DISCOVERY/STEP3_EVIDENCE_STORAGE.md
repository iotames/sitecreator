# STEP3 — Immutable captures and evidence storage

Status: 待实施

## Goal
Preserve exact inspected source artifacts and metadata so findings can be reconstructed and independently reviewed.

## Change surface
- lib/discovery/evidence.go
- apps/factory/discovery/store/
- db/migrations/
- docs/DATA_MODEL.md

## Implementation
1. Define SourceCapture, SourceAsset, CrawlEdge and EvidenceFinding repository ports.
2. Store HTML, text, DOM, screenshots, documents and API responses through EasyAdmin storage.
3. Persist SHA-256 checksum, capture time, locator, MIME, size, extractor version and rights status.
4. Deduplicate binary objects by checksum while preserving source relationships.
5. Make captures immutable; corrections create a new capture.
6. Add retention and deletion policy that respects audit/legal hold.
7. Expose stable evidence anchors for page, DOM selector, line, region or document page.

## Verification
- go test ./...
- checksum/size/dedup/permission/retention and restore tests.

## Completion criteria
A finding links to an immutable capture and exact evidence anchor after restart.
