# SiteCreator Execution TODO

Project state: In progress — platform foundation and P1 Agent runtime are being implemented on the feature branch. CI/CD hardening is part of the engineering baseline.

This file is the durable execution index. It is updated only from verified repository, test and exact-HEAD CI evidence.

## Current baseline

- Repository: iotames/sitecreator
- Working branch: architecture/bootstrap
- Pull request: https://github.com/iotames/sitecreator/pull/1
- Main is not changed by this work.
- EasyAdmin foundations: [PR #4](https://github.com/iotames/easyadmin/pull/4) and [PR #5](https://github.com/iotames/easyadmin/pull/5) are merged; #4 added context-aware DB/task hooks, #5 added per-submission mutex keys. Both PR-head Go CI runs passed.
- SiteCreator's `lib/easyadmin` gitlink is pinned to exact merge commit `ee04335fd9ad7673bcc237fb42617c9942071501`. Parent-repository CI must validate this combined source on the current SiteCreator HEAD.
- Current scope: generalized DXP platform, Experience model, Jianye evidence baseline, Agent executor lifecycle, durable Agent sessions/events/checkpoints/handoffs, governed tools and task links.

## Phase status

| Phase | Focus | Status |
|---|---|---|
| P0 | Platform foundation, DXP experience model, Jianye initial evidence baseline | Implemented; prior baseline CI passed |
| P1 | Durable Agent runtime and governance | In progress — executor lifecycle, durable persistence and the EasyAdmin Task Center adapter are committed; central policy wiring, real Executor adapter, authenticated entry point and real Task Center restart test remain open. The current HEAD is not CI-verified. |
| P2 | Multi-source discovery and evidence | Planned |
| P3 | Experience Blueprint and design system | Planned |
| P4 | Structured content, assets and workflow | Planned |
| P5 | Dynamic runtime and visual authoring | Planned |
| P6 | Integration, quality, release and operations | Planned |
| P7 | Solution packs and second-experience proof | Planned |

Design/implementation pair index: docs/plan/README.md.

## CI/CD baseline

Workflow configuration present on `architecture/bootstrap`:

- [x] Push trigger covers all branches; pull requests target `main`; merge queue and manual dispatch events are declared.
- [x] Concurrency cancels obsolete runs for the same PR/ref.
- [x] The root Go job delegates to the shared `make ci` quality gate.
- [x] Lint has an explicit matrix for the root, `lib/agent` and `lib/experience` modules.
- [x] Recursive submodule checkout, full Git history for diff checks, module metadata/checksum checks, unit tests, race detector, vet and build are configured.
- [x] Third-party Actions are pinned to immutable commit SHAs.
- [ ] GitHub Actions creates actual `go` and `lint` jobs for the exact current PR head.
- [ ] Exact current PR head passes the complete Go and lint quality gates.
- [ ] Repository administrator verifies branch protection requires the `go` and `lint` checks on `main`.

**Current CI evidence:** run [51000788662](https://github.com/iotames/sitecreator/actions/runs/51000788662) was created for commit `78ec480`, but GitHub returned zero jobs and zero check runs. No runner steps executed; this is not a code-test failure and is not a passing CI result. The workflow configuration itself is present, but its execution path remains unverified.

## P1 Agent runtime implementation state

- [x] Provider-neutral executor contract, bounded concurrency, cancellation and timeout normalization.
- [x] Optional executor lifecycle supervisor: ordered startup, readiness, rollback and reverse shutdown.
- [x] Durable Agent Profile, Session, Event, Checkpoint and Handoff domain contracts.
- [x] SQLite schema and EasyAdmin-managed DB adapter.
- [x] Transactional session create/start event and lifecycle state/event changes.
- [x] Transactional event sequence allocation and durable run-scoped EventSink.
- [x] Checkpoint persistence, restart reopening and event replay projection.
- [x] Transactional handoff request/completion, including executor change and context version.
- [x] Central Tool Dispatcher, offline JSON Schema validation, trusted project/resource scope and fail-closed policy port.
- [x] Immutable ToolSpec registry snapshots and startup freeze.
- [x] Durable ToolExecution idempotency reservation, policy decision audit, approval-required resume, output sensitivity retention and indeterminate-side-effect handling.
- [ ] Connect a concrete project permission-policy adapter and one-time approval verifier; do not expose mutating tools before this is complete.
- [ ] Verify the committed EasyAdmin Task Center adapter with the real PersistedCenter/SQLite worker, startup recovery, cancellation and failure injection; no second generic scheduler is allowed.
- [ ] Add provider adapter only after its execution protocol, permissions and process boundary are selected and reviewed.
- [ ] Expose application services to HTTP/MCP only after authorization and event parity tests.

## Jianye pilot status

- [x] Initial public-page audit recorded; not a complete crawl.
- [x] Candidate Experience Blueprint recorded; not business-owner approved.
- [x] Sampled sitemap and open questions recorded.
- [ ] Full source/route/pagination discovery.
- [ ] Desktop/mobile screenshots and interaction inventory.
- [ ] Complete product/content/media inventory with source provenance.
- [ ] Confirm product units, measurement bases, MOQ/sampling policies, certification scope and company claims with the owner.
- [ ] Confirm rights to use original images, logos, text and certificates.
- [ ] Approve Blueprint and design system.
- [ ] Implement CMS/catalog/inquiry workflows.
- [ ] Implement no-build runtime and visual editor.
- [ ] Complete browser, accessibility, data, security, SEO and performance acceptance.
- [ ] Produce immutable release candidate and verified rollback.
- [ ] Extract reusable B2B catalog/inquiry solution pack.
- [ ] Validate a materially different second experience kind.

## Execution rules

1. Read the current phase pair and STEP before implementation.
2. Verify branch/dependency state; never infer progress from chat.
3. Work in dependency order; do not mark unrun commands as passed.
4. Update STEP and TODO.md after verified state changes.
5. Preserve blockers, unresolved facts and human approvals as durable records.
6. Production publish, DNS, credential reveal and destructive operations require explicit authorization.
