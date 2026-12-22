# SiteCreator Implementation Plan

Status: P0 foundation changes are authored on the architecture/bootstrap branch. Passing build/test status is determined by the repository CI run, not by this document.

## 1. Scope

This plan implements the minimum coherent foundation for the approved SiteCreator architecture:

- root Go module and one command entry;\n- nested Go module boundary for the reusable lib/agent project;
- recursive EasyAdmin submodule dependency;
- a SiteCreator factory module assembled through EasyAdmin;
- provider-neutral Agent contracts and explicit tool registry;
- two read-only endpoints for service readiness and tool discovery;
- engineering rules, architecture/data/agent/API/roadmap documents;
- Go-only CI.

This slice does not implement reference scanning, model-provider calls, persistent Agent sessions, CMS CRUD, visual editing, template packaging, browser automation, deployment, or PostgreSQL production certification.

## 2. Ordered implementation slices

| Step | Change | Dependencies | Verification |
|---|---|---|---|
| 1 | Repository metadata, Go module, nested submodule lock, unique command entry | None | git submodule status --recursive; go list ./... |
| 2 | Agent tool/executor contracts and explicit registry | Step 1 | cd lib/agent && go test ./... |
| 3 | Factory module and read-only API routes | Steps 1-2 | go test ./apps/factory/... |
| 4 | Architecture, decision, data, Agent, API, and roadmap documents | Steps 1-3 | Link/path review; compare claims with source |
| 5 | CI workflow for recursive submodules, tests, vet, and build | Steps 1-4 | GitHub Actions result on PR head |

## 3. Architecture constraints during implementation

- The root command only assembles. It contains no website business logic.
- apps/factory depends on lib/agent and EasyAdmin public contracts.
- lib/agent does not import EasyAdmin, apps, or cmd.
- Tool metadata is validated once at registration. No automatic discovery.
- Write/external tools must declare a permission; the dispatcher added in P1 must enforce it at invocation time.
- The P0 API only exposes registered tool metadata; it does not execute tools.
- SiteCreator uses EasyAdmin's Module.Manifest as the authority for page/permission metadata. Module.Register attaches routes only.
- No frontend source or build tool is introduced in this slice.
- Do not alter EasyAdmin submodule content from the SiteCreator parent repository.

## 4. Risk and rollback

| Risk | Mitigation |
|---|---|
| EasyAdmin submodule is incomplete after clone | Document and automate recursive submodule initialization |
| Parent module cannot build against pinned EasyAdmin | CI checks test/vet/build with the exact submodule pointer |
| Duplicate permissions/routes during module registration | Manifest owns metadata; Register only attaches routes; unit tests assert the contract |
| Prematurely broad Agent abstraction | Keep P0 contracts small; dispatcher/persistence arrive in P1 |
| Future documents claim unimplemented features | Current status and roadmap explicitly distinguish target from delivered code |

Rollback is a normal revert of the P0 feature branch before merge. Do not rewrite the main branch or move the EasyAdmin submodule pointer without an explicit dependency update.

## 5. Completion evidence

The P0 code artifacts are present in the branch. The final completion state must be updated from actual GitHub Actions output. Any unavailable runner, nested-submodule failure, or failed build must be reported as a known limitation rather than treated as a pass.
