# SiteCreator Execution TODO

Project state: In progress — platform foundation and P1 Agent runtime are being implemented on the feature branch. CI/CD hardening is part of the engineering baseline.

This file is the durable execution index. It is updated only from verified repository, test and exact-HEAD CI evidence.

## Current baseline

- Repository: iotames/sitecreator
- Working branch: architecture/bootstrap
- Pull request: https://github.com/iotames/sitecreator/pull/1
- Main is not changed by this work.
- EasyAdmin foundation fix: https://github.com/iotames/easyadmin/pull/4 (open; observed head `93dea5e4ab73689db80b9f5f46e5e650d4b9b05f`).
- SiteCreator's `lib/easyadmin` gitlink is verified at `68e87baf7edfcdfcd97ce228d92f6b6370880a05`, three commits behind that PR head; it is an immutable pin, not a branch. Advance it only after PR #4 merges and the parent CI passes.
- Current scope: generalized DXP platform, Experience model, Jianye evidence baseline, Agent executor lifecycle, durable Agent sessions/events/checkpoints/handoffs, governed tools and task links.

## Phase status

| Phase | Focus | Status |
|---|---|---|
| P0 | Platform foundation, DXP experience model, Jianye initial evidence baseline | Implemented; prior baseline CI passed |
| P1 | Durable Agent runtime and governance | In progress — executor lifecycle and durable persistence implemented; central tool dispatch and Task Center integration are progressing; exact latest HEAD must pass full CI and lint. |
| P2 | Multi-source discovery and evidence | Planned |
| P3 | Experience Blueprint and design system | Planned |
| P4 | Structured content, assets and workflow | Planned |
| P5 | Dynamic runtime and visual authoring | Planned |
| P6 | Integration, quality, release and operations | Planned |
| P7 | Solution packs and second-experience proof | Planned |

Design/implementation pair index: docs/plan/README.md.

## CI/CD baseline

- [x] PR-only validation for feature branches; pushes validate main after integration.
- [x] Concurrency cancels stale runs for the same PR/ref.
- [x] Merge queue event is covered.
- [x] Local and remote quality gates share `make ci`.
- [x] First-party nested Go modules are checked independently.
- [x] Recursive submodule pins, tidy state and module checksums are verified.
- [x] Unit/integration tests, race detector, vet, build and whitespace checks are part of the shared gate.
- [x] Actions are pinned to immutable commit SHAs; Dependabot tracks Go and Actions dependencies.
- [ ] Exact latest PR HEAD passes the full `go` and `lint` CI jobs.
- [ ] Repository administrator verifies branch protection requires the `go` and `lint` checks on `main`.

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
- [ ] Link Agent task identity/progress/recovery to EasyAdmin Task Center; do not add another generic scheduler.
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
