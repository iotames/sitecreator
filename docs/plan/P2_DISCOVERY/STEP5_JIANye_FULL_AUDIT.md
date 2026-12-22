# STEP5 — Complete Jianye discovery and evidence baseline

Status: 待实施

## Goal
Replace the partial public-page audit with a complete, timestamped and evidence-backed baseline for the Jianye pilot.

## Change surface
- docs/case-studies/jianye-textiles/
- projects/jianye-textiles/reference/
- projects/jianye-textiles/analysis/
- scanner fixtures and reports

## Implementation
1. Crawl all publicly discoverable pages, pagination, taxonomy, product detail pages and internal links under the agreed domain policy.
2. Capture desktop/mobile screenshots and rendered DOM for each distinct page template and interaction state.
3. Inventory every product SKU and collection relationship; distinguish duplicates/overlapping categories.
4. Inventory all article, FAQ, company, supply-chain, contact and application-guide content.
5. Record product units, measurement basis, sample policies, MOQ, delivery claims, certifications and company metrics with exact evidence.
6. Inventory source images and rights/provenance; do not assume public visibility grants reuse rights.
7. Inspect contact form field/validation states without submitting any real data.
8. Reconcile scan outputs against REFERENCE_AUDIT.md and record deltas and unresolved questions.

## Verification
- Scan report schema validation.
- URL coverage reconciliation and deterministic asset checksum check.
- Manual review of all unresolved/contradictory facts.

## Completion criteria
The route and asset inventory has explicit coverage and exclusions; every finding cites evidence; the audit no longer claims full coverage without proof.
