# SiteCreator — Execution TODO and Handover

Project state: **In progress**. Main is the integration/handover baseline. PR #1 is the active product implementation unit.

## §0 Resume protocol

1. Read `docs/STATUS.md`, `docs/BRANCHES.md`, and this file.
2. Fetch current `main`, `architecture/bootstrap`, PR #1, and the latest Actions runs. SHAs in old logs are evidence, not live refs.
3. Keep the current implementation in `architecture/bootstrap` while PR #1 is open. Do not create another implementation branch for incremental fixes.
4. Remove the three reported Markdown trailing-space defects, then run the exact Go and all lint gates on the resulting HEAD.
5. Review P1 behavior and execute real EasyAdmin PersistedCenter/SQLite integration tests before merging.
6. Merge PR #1 only after exact-head checks pass and source review is complete.
7. Immediately after merge, verify main's CI and delete the merged implementation branch. Update `docs/BRANCHES.md` and `docs/WORK_LOG.md`.
8. Continue from the P1 phase plan and STEP dependency order. Do not infer progress from chat.

## §1 Current work items

| # | Work item | State | Evidence / next action |
|---|---|---|---|
| 1 | Main-branch handover | Done | README, STATUS, BRANCHES, WORK_LOG, CI_CD, plan constitution and TODO are on main |
| 2 | CI workflow graph and Action reference | Done | PRs #2, #3, #4 merged |
| 3 | CI duplicate feature push run | Corrected | Canonical workflow pushes on main; feature branches use PR checks |
| 4 | Plan constitution in every SiteCreator branch | Done | Verified after writing branch README on all current refs |
| 5 | Feature platform baseline | In PR | PR #1; not in main until merge |
| 6 | Current exact-head Go CI | Blocked | Last completed code baseline failed final diff-check on three trailing-space lines; remove and rerun |
| 7 | Current exact-head lint | Previously passed | All three lint jobs passed on b7069ef; rerun for current HEAD |
| 8 | P1 real Task Center integration | Not done | PersistedCenter/SQLite worker, rollback, cancellation, restart and failure injection |
| 9 | P1 security/production integration | Not done | Concrete project permission adapter, one-time approval verifier, real executor and authenticated project-scoped boundary |
| 10 | Merge PR #1 | Waiting | Requires exact-head Go + lint success and complete review |
| 11 | Delete merged branches | Outstanding | Three SiteCreator merged CI refs, one SiteCreator probe ref, two EasyAdmin merged feature refs; details in BRANCHES.md |
| 12 | Post-merge handover | Not done | Verify main CI, update STATUS/TODO/WORK_LOG, delete architecture/bootstrap |

## §2 Phase status

| Phase | Scope | Status |
|---|---|---|
| P0 | Repository/product architecture foundation and initial Jianye evidence | Implemented on feature branch; awaiting PR #1 integration |
| P1 | Durable Agent runtime and governance | In progress; not yet end-to-end accepted |
| P2 | Multi-source discovery, safe scanning and evidence | Planned |
| P3 | Experience Blueprint, journeys, IA and design system | Planned |
| P4 | CMS, structured content, media rights/provenance and inquiry workflows | Planned |
| P5 | Dynamic no-build runtime, versioned components and visual editor | Planned |
| P6 | Integrations, quality evaluation, release, deployment and rollback | Planned |
| P7 | Solution packs and second-experience generalization | Planned |

## §3 P1 implementation detail

Implemented source slices on the active feature branch:
- Provider-neutral executor contract, bounded concurrency, cancellation and timeout normalization.
- Executor lifecycle supervisor.
- Durable Agent Profile, Session, Event, Checkpoint and Handoff contracts.
- SQLite schema/store and event sequencing.
- Checkpoint persistence, reopening and replay projection.
- Handoff persistence and context-version tracking.
- Central Tool Dispatcher, JSON Schema validation, scoped resource checks and fail-closed policy port.
- Tool execution idempotency reservation, policy audit and approval-required resume contracts.
- EasyAdmin Task Center adapter under `internal/agenttask`, TaskLink persistence, executor event sink, cancellation and terminal state handling.
- Per-project/per-session Task Center mutex key.

Still required before P1 acceptance:
- Real PersistedCenter + SQLite integration tests and restart recovery proof.
- Concrete permission-policy adapter and one-time approval verifier.
- At least one real provider/executor adapter.
- Authenticated, project-scoped task submission boundary.
- State convergence and failure-injection proof across Task Center, TaskLink and Agent events.

## §4 Jianye pilot status

Completed baseline: initial public-page audit, sampled route inventory, primary buyer journeys, first-pass domain data requirements, candidate Experience Blueprint and sitemap.

Still required: complete route/pagination discovery; desktop/mobile screenshots; interaction/form states; complete product/media inventory with provenance; owner confirmation of units, measurement basis, MOQ, sample policy, claims and certificates; media rights; approved Blueprint/design system; CMS/catalog/inquiry implementation; dynamic runtime/editor; browser/accessibility/security/SEO/performance acceptance; immutable release and rollback; reusable B2B solution pack.

Do not silently invent product units, certification evidence, commercial policy, performance claims, conversion targets or asset rights.

## §5 Execution and branch rules

- Every surviving branch must contain `docs/plan/README.md`.
- After a PR is merged and its merge commit is verified, delete its feature branch immediately. Preserve main and unmerged active branches.
- Keep source and exact verification evidence in docs; a checkbox alone is not a pass.
- Do not disable or weaken quality gates to obtain a green result.
- Keep main's handover and branch ledger current after every merge or branch cleanup.
- Production publishing, DNS/domain changes, credential disclosure and destructive operations need explicit authorization.

## §6 Progress log

| Date | Result |
|---|---|
| 2026-12-22 | Main-branch handover committed; plan constitution copied to all current SiteCreator refs; merged-branch cleanup remains outstanding. |
