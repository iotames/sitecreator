# P5 — Dynamic Runtime and Visual Authoring Implementation Plan

Status: planned.

| Step | Deliverable | Depends on | Verification |
|---|---|---|---|
| 1 | Runtime manifest, instance binding and route resolver | P3 | route, locale, compatibility and access tests |
| 2 | Runtime template/static asset loader and development reload | P3, P4 | edit/reload acceptance without restart or build |
| 3 | Versioned component/section registry and schema validation | Steps 1-2 | compatibility, missing-component and invalid-prop tests |
| 4 | Native ESM visual editor and structured page composition | P4 | browser round-trip/editor interaction tests |
| 5 | Shared renderer, SEO/accessibility and public preview parity | Steps 1-4 | screenshot equality, WCAG checks and route tests |

No package.json, lockfile or generated frontend bundle is introduced. Production release copies source assets to an immutable snapshot and records checksums.
