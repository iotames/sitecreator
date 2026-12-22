# STEP3 — Quality profiles and acceptance runner

Status: 待实施

## Goal
Build a reusable quality evaluator across digital-experience types, with explicit required dimensions and fail-closed release rules.

## Change surface
- lib/quality/profile/
- lib/quality/runner/
- apps/delivery/quality/
- docs/QUALITY_MODEL.md

## Implementation
1. Define quality profile schema and project binding.
2. Register evaluators for functional, content/data, accessibility, security/privacy, localization, resilience and SEO.
3. Define severity, evidence requirements and policy thresholds.
4. Distinguish automated pass/fail, not-applicable, skipped, human-review-required and inconclusive.
5. Make critical/high policy findings block candidate approval.
6. Persist exact tool/evaluator versions, input artifact digests and report.
7. Prevent an Agent from self-approving quality or release.

## Verification
- go test ./...
- Seeded finding, false-green, skipped-test and policy-gate tests.

## Completion criteria
Quality results are reproducible, evidence-backed and enforce the configured release gate.
