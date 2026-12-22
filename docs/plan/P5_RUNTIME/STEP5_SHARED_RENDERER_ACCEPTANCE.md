# STEP5 — Shared renderer, SEO and accessibility acceptance

Status: 待实施

## Goal
Prove preview, visual QA and public production use the same versioned rendering and component contracts.

## Change surface
- lib/rendering/
- apps/delivery/
- tests/browser/
- docs/QUALITY_MODEL.md
- docs/STANDARDS.md

## Implementation
1. Route editor preview, staging and production through the same renderer interface and component version.
2. Add canonical/meta title/description, social metadata, sitemap and Schema.org JSON-LD where source data supports it.
3. Preserve server-rendered semantic HTML and progressive enhancement.
4. Add link, responsive, keyboard/focus and accessibility test hooks.
5. Compare preview/public DOM and screenshot for identical release snapshots.
6. Ensure missing/uncertain data is not converted into unsupported structured claims.

## Verification
- go test ./...
- Browser screenshot comparison at documented viewports.
- WCAG 2.2 AA quality profile and link/SEO tests.

## Completion criteria
The same immutable inputs produce the same preview and production render; quality reports bind to exact runtime/component/content versions.
