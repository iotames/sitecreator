# SiteCreator — Current Project Status

**Status date:** 2026-12-22 (UTC)  
**Default branch:** `main`  
**Active implementation branch:** `architecture/bootstrap`  
**Active pull request:** [#1 — Agent-driven digital experience platform foundation](https://github.com/iotames/sitecreator/pull/1)

## Executive state

The main-branch handover gap is being closed. The default branch now has a README, plan-directory constitution, execution TODO, status report, branch ledger, work log, CI contract, and the default-branch Actions workflow.

The product implementation is **not merged**. PR #1 remains open. The feature branch contains the initial platform foundation and a P1 Agent-runtime implementation slice. This is not a completed product lifecycle.

## Completed and evidenced

### Main-branch / CI foundation
- [x] Main-branch CI workflow is installed.
- [x] Push event declaration was corrected.
- [x] golangci-lint Action uses the required immutable `owner/repository@SHA` syntax.
- [x] The workflow creates the expected Go and lint jobs.
- [x] CI is configured to run push verification on main and pull-request verification on feature branches; feature pushes no longer create a duplicate second CI run.
- [x] Handover/status/branch/plan files have been committed to main.
- [x] All six currently listed SiteCreator branch refs have `docs/plan/README.md`.

### EasyAdmin foundation
- [x] [EasyAdmin PR #4](https://github.com/iotames/easyadmin/pull/4) merged: context-aware database/task hooks and module SQL registration.
- [x] [EasyAdmin PR #5](https://github.com/iotames/easyadmin/pull/5) merged: per-submission task mutex keys, retaining the old fallback behavior.
- [x] SiteCreator's feature branch pins `lib/easyadmin` to `ee04335fd9ad7673bcc237fb42617c9942071501`.

### Feature branch implementation (not yet in main)
- [x] General DXP product boundary and Experience kind/channel/capability vocabulary.
- [x] Initial Jianye public-page audit, sampled sitemap, and candidate Blueprint.
- [x] Go modular-monolith composition root and application/infrastructure layering baseline.
- [x] Provider-neutral Agent executor contract, lifecycle supervisor, durable profile/session/event/checkpoint/handoff contracts.
- [x] SQLite-backed Agent store and replay/checkpoint/handoff implementation.
- [x] Tool registry, schema validation, dispatch and fail-closed policy ports.
- [x] EasyAdmin Task Center adapter under `internal/agenttask`, TaskLink persistence, cancellation/event/terminal-state path, and session-scoped mutex key.
- [x] Architecture test corrected by keeping the Task Center adapter below the application-composition layer.

These are source-level implementation slices. They do not imply production policy, real provider execution, or end-to-end restart acceptance is complete.

## Latest verified CI evidence

Latest completed runs on the code baseline `b7069efa030945ac67c4de188814c9b732935ffb`:
- Push run [51010543294](https://github.com/iotames/sitecreator/actions/runs/51010543294) — failed at final whitespace check.
- Pull-request run [51010550714](https://github.com/iotames/sitecreator/actions/runs/51010550714) — failed at final whitespace check.
- All three lint jobs passed.
- The Go job completed dependency/module checks, vet, unit/integration tests, race detector, and binary build, then failed at `make diff-check`.

The exact outstanding findings were trailing spaces in:
- `docs/case-studies/jianye-textiles/REFERENCE_AUDIT.md`: audit date and reference lines.
- `docs/plan/SITECREATOR_DESIGN_PLAN.md`: date line.

**Do not treat the PR as green.** Remove these spaces, rerun the PR workflow, and use only the resulting exact HEAD's checks as merge evidence. Documentation-only synchronization commits have since been added to the feature branch; the exact current head must be fetched again before any merge decision.

## P1 outstanding work

- [ ] Remove the three reported trailing whitespace instances; run the exact CI again.
- [ ] Run real EasyAdmin PersistedCenter + SQLite worker integration tests: submit-hook rollback, cancellation, restart recovery, failure injection, and TaskLink/task state convergence.
- [ ] Connect a concrete project permission-policy adapter and one-time approval verifier before enabling mutating Agent tools.
- [ ] Add and verify at least one real Agent executor/provider adapter.
- [ ] Expose Agent submission only through an authenticated, project-scoped application boundary.
- [ ] Verify event history, EasyAdmin task state, and SiteCreator TaskLink state converge after success, failure, cancellation, and process interruption.
- [ ] Complete source/design review of PR #1 and merge only when its exact HEAD passes Go and all lint checks.
- [ ] After merge, verify main CI and delete `architecture/bootstrap`.

## Later phases

| Phase | Scope | State |
|---|---|---|
| P2 | Multi-source website discovery, safe scanning, immutable evidence and findings | Planned |
| P3 | Experience Blueprint, journeys, information architecture and design system | Planned |
| P4 | Structured CMS, content schemas, media, provenance, rights and inquiry workflows | Planned |
| P5 | Dynamic no-build runtime, versioned components and visual authoring | Planned |
| P6 | Integrations, quality evaluation, release, deployment and rollback | Planned |
| P7 | Reusable solution packs and a second materially different experience proof | Planned |

## External inputs required later

- Business-owner confirmation of Jianye's product units, measurement basis, MOQ, sampling policies, claims and certifications.
- Confirmation of rights to reuse original images, logos, article copy and certificates.
- Production publishing, DNS/domain changes, credential reveal and destructive operations require explicit authorization.
- Main branch protection/ruleset should require Go and lint checks. The current integration permission does not expose repository-administration settings.
