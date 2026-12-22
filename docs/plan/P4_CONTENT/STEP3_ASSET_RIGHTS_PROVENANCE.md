# STEP3 — Asset rights and provenance service

Status: 待实施

## Goal
Manage media and evidence assets with provenance, rights, checksums, safe processing and controlled renditions.

## Change surface
- lib/content/assets/
- apps/cms/assets/
- db/migrations/
- docs/DATA_MODEL.md

## Implementation
1. Add upload metadata: media type, checksum, size, source, project scope and rights status.
2. Validate MIME by content sniffing, size, extension policy and image/document decoder limits.
3. Generate approved renditions with explicit processing metadata.
4. Preserve original object and transformation provenance.
5. Represent license, rights owner, permitted use, expiry and review state.
6. Keep storage outside directly served code path; issue access through authorized handler.
7. Track references; deletion requires explicit policy and must not erase audit evidence.

## Verification
- go test ./...
- MIME spoofing, oversize, checksum, rights-state and cross-project authorization tests.

## Completion criteria
Unknown-rights assets cannot enter a production release without explicit rights decision; every rendition traces to source.
