# P5 — Dynamic Runtime and Visual Authoring Design Plan

Status: planned; design authority for P5.

## Objective

Build a dynamic, no-frontend-compilation experience runtime and visual authoring environment. Saving a content, theme or approved template edit must update preview without npm, Node.js, a bundler, a transpiler, Go rebuild or ordinary process restart.

## Scope

- Runtime manifest and compatibility contract.
- Route/resource resolver for channel, locale and environment.
- Runtime loading of Go html/template and static HTML/CSS/native ESM assets.
- Development asset revision/cache invalidation and reload.
- Immutable production runtime snapshots.
- Versioned component/section manifests and prop schema.
- Structured visual editor, theme tokens and responsive preview.
- Shared rendering path for editor, QA, staging and public delivery.

## Design decisions

1. Browser presentation uses HTML/CSS/native JavaScript ES modules. No frontend compilation system is a prerequisite.
2. Go html/template is the server-rendering baseline for SEO-critical content and safe data binding.
3. Template functions are constrained and source paths are rooted in approved project/pack locations.
4. Development mode observes file/content revision changes and invalidates only affected caches. A save does not restart the Go process.
5. Production uses immutable versioned source snapshots; it never reads a mutable development workspace.
6. Page composition is a structured ordered set of versioned components/sections with JSON Schema property validation.
7. Editor preview, browser QA and public runtime use the same renderer and component implementation.
8. Raw trusted source editing is an advanced capability with review, permission, test and rollback; source extracted from references is never executed.
9. Native ESM is served as modules; assets use explicit paths and CSP. Avoid hidden runtime bundling.

## Data model

RuntimeManifest, ComponentManifest, RouteDefinition, PageComposition, PreviewSession, RuntimeAssetRevision and ReleaseSnapshot. A release binds exact runtime/component/template/content versions and asset checksums.

## Acceptance

- A change to a permitted template/asset appears in preview without a frontend build or normal Go restart.
- Production output remains immutable while the working copy changes.
- Unknown component or schema version fails visibly and safely.
- Editor and public renderer produce the same output for a given release snapshot.
- Responsive and keyboard interactions are testable using browser automation.
