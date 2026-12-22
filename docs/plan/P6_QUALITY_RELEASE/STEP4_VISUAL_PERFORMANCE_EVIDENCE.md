# STEP4 — Visual, responsive, performance and SEO evidence

Status: 待实施

## Goal
Capture reproducible browser evidence and compare implementation quality against accepted design and experience requirements.

## Change surface
- lib/quality/browser/
- apps/delivery/quality/browser/
- testdata/visual/
- docs/QUALITY_MODEL.md

## Implementation
1. Pin browser version, OS image, fonts, locale, timezone and viewport for each run.
2. Capture full-page and region screenshots, DOM, console/network errors and route states.
3. Compare pixel/region/layout diffs with reviewed masks only for genuinely dynamic regions.
4. Test mobile/tablet/desktop responsive behavior and interaction states.
5. Collect navigation/render timing and resource budget evidence.
6. Validate canonical/meta/structured data and internal links.
7. Store screenshots and diffs as immutable artifacts with commit/runtime/content identifiers.

## Verification
- go test ./...
- Browser fixture suite and deterministic screenshot baseline tests.

## Completion criteria
A visual/performance report is reproducible and tied to source, build, browser, viewport and test content.
