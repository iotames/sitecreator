# SiteCreator Roadmap

The system is delivered in dependency order. Each phase has a paired DESIGN_PLAN and IMPL_PLAN under docs/plan. Later phases do not create speculative code before their prerequisites are accepted and tested.

| Phase | Focus | Principal deliverables | Depends on |
|---|---|---|---|
| P0 | Architecture and project foundation | Go module, unique entry point, EasyAdmin recursive submodule, agent contracts/registry, CI, architecture and data contracts | None |
| P1 | Agent runtime and durable execution | Agent profiles, executor adapters, normalized events, tool dispatcher, permissions, idempotency, task/audit integration, restart recovery | P0 |
| P2 | Website factory core | Project/workspace, reference URL policy, scan tasks, snapshots, structured analysis, blueprint versions and approval | P1 |
| P3 | CMS and content model | Site/page/section/content type/content entry/navigation/media APIs, schema validation, draft/publish lifecycle | P0, P2 |
| P4 | Template runtime and visual editor | Template manifests/versions, section registry, runtime renderer, native ESM CMS UI, live preview, shared editor/public rendering | P3 |
| P5 | Agent implementation, QA and release | Workspace-scoped coding tools, content migration, browser functional/visual tests, build artifacts, approval-gated release, rollback | P1, P2, P3, P4 |
| P6 | Industry templates and operational maturity | Reusable industry templates, quality metrics, concurrency hardening, optional PostgreSQL production matrix, deployment adapters | P5 |

## P0 acceptance

- One command starts the EasyAdmin-backed application.
- EasyAdmin is pinned by submodule commit and can be initialized recursively.
- SiteCreator has one explicit factory module and one agent tool registry.
- Tool definitions reject duplicate names, invalid schemas, unknown effects, and write/external tools without permission declarations.
- The current API exposes factory readiness and the registered tool catalog.
- Go tests, vet, and build run in CI with nested submodules.
- Documentation distinguishes implemented code from future target architecture.
- No frontend package manager or compilation toolchain is required.

## Release criteria

A phase is complete only when its own acceptance criteria and tests pass. A phase description is not evidence of implementation. A website template is not production-ready until a separate site instance has exercised it through content entry, preview, responsive/browser validation, and release rollback.
