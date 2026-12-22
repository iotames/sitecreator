# STEP2 — Bounded website inspector and browser capture

Status: 待实施

## Goal
Build a bounded crawler and browser inspector that captures structure and interaction evidence without performing external business actions.

## Change surface
- lib/discovery/web/
- apps/factory/discovery/web/
- testdata/discovery/

## Implementation
1. Implement crawl frontier, canonical URL handling, sitemap/robots processing and link classification.
2. Capture response status/headers, title, canonical, language, metadata and content type.
3. Extract links, headings, forms, controls, navigation, image references and structural DOM anchors.
4. Use browser worker for rendered DOM and documented viewport screenshots.
5. Capture empty/invalid form states where safe; never submit a real contact, registration or purchase form.
6. Apply page/depth/host/resource budgets and record every skip reason.
7. Normalize dynamic regions for evidence without hiding meaningful page changes.

## Verification
- go test ./...
- Deterministic fixture crawl and browser snapshot tests.

## Completion criteria
A fixture site can be crawled reproducibly with explicit coverage, failed URLs and skip reasons; real form submissions are absent.
