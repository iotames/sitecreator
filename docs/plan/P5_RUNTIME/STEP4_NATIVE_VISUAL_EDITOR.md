# STEP4 — Native ESM visual editor and structured page authoring

Status: 待实施

## Goal
Provide no-build visual authoring of structured page/section/content/theme models, with responsive preview and immediate save feedback.

## Change surface
- apps/cms/webui/
- webui/pages.js
- lib/rendering/editor-contract/
- docs/API.md

## Implementation
1. Build page tree, section list, component selector, property inspector and content reference picker.
2. Use HTML/CSS/native ESM only; no npm, Node, Vite, bundler or TypeScript compilation.
3. Load component editor metadata from validated manifests.
4. Persist structured changes through CMS APIs with optimistic version checks.
5. Add responsive viewport previews and accessible keyboard interactions.
6. Keep source editing as a separate privileged workflow; editor's canonical state remains structured data.
7. Support save, discard, revision comparison and preview invalidation.

## Verification
- go test ./...
- Browser interaction tests and model round-trip tests.
- Inspect source assets and confirm there is no package manifest or build requirement.

## Completion criteria
A user can create/edit a structured page and see changes in preview without compiling frontend source.
