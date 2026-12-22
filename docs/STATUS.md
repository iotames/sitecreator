# SiteCreator — Current Project Status

**Status date:** 2026-12-22 (UTC)  
**Default branch:** `main`  
**Active implementation branch:** `architecture/bootstrap`  
**Active pull request:** [#1 — Agent-driven digital experience platform foundation](https://github.com/iotames/sitecreator/pull/1)

## Executive state

The repository handover gap is now being closed on `main`. Previously, the default branch contained only a short README and the CI workflow; the implementation, phase plans, Jianye audit, and Agent runtime code lived on the feature branch. This file makes that separation explicit.

The product implementation is **not merged**. PR #1 remains open. The feature branch has an initial platform foundation and a P1 Agent-runtime implementation slice, but the complete product lifecycle is not implemented.

## Main branch contents

At the time of this handover, `main` contains:
- The default-branch GitHub Actions workflow and CI bootstrap fixes merged through PRs #2, #3, and #4.
- This repository-level status, branch ledger, work log, plan constitution, and execution handover.

The SiteCreator application source, Agent runtime and phase plans are in PR #1 until integration succeeds.

## Verified completed work

### Repository / CI foundation
- [x] GitHub Actions workflow installed on the default branch (PR #2).
- [x] Push event mapping made explicit (PR #3).
- [x] golangci-lint action reference corrected to the required `owner/repository@SHA` form (PR #4).
- [x] CI now creates the intended Go and lint jobs instead of failing before job creation.
- [x] The lint matrix has passed on the latest observed feature-branch run.
- [x] The Go job has reached tests, race detection, and production build successfully on the latest observed run; the final whitespace gate still fails.

### EasyAdmin infrastructure
- [x] [EasyAdmin PR #4](https://github.com/iotames/easyadmin/pull/4) merged: context-aware database/task hooks and module SQL registration.
- [x] [EasyAdmin PR #5](https://github.com/iotames/easyadmin/pull/5) merged: per-submission task mutex keys; existing callers retain the old fallback behavior.
- [x] SiteCreator feature branch pins `lib/easyadmin` to `ee04335fd9ad7673bcc237fb42617c9942071501`.

### Feature-branch implementation (not yet part of main)
- [x] General DXP product boundary and Experience kind/channel/capability vocabulary.
- [x] Initial Jianye public-page audit, sampled sitemap, and candidate Blueprint.
- [x] Go modular-monolith composition root and application/infrastructure layering baseline.
- [x] Provider-neutral Agent executor contract, lifecycle supervisor, durable profile/session/event/checkpoint/handoff contracts.
- [x] SQLite-backed Agent store and replay/checkpoint/handoff implementation.
- [x] Tool registry, schema validation, dispatch and fail-closed policy ports.
- [x] EasyAdmin Task Center adapter under `internal/agenttask`, TaskLink persistence, cancellation/event/terminal-state path, and session-scoped mutex key.
- [x] Architecture test corrected by placing the Task Center adapter below the application-composition layer.

These are source-level completed slices, not evidence that every production integration is complete.

## Current CI evidence

Latest observed exact-head runs before this handover:
- Push run [51010543294](https://github.com/iotames/sitecreator/actions/runs/51010543294) — failed.
- Pull-request run [51010550714](https://github.com/iotames/sitecreator/actions/runs/51010550714) — failed.

Both runs target feature HEAD `b7069efa030945ac67c4de188814c9b732935ffb`. The three lint jobs passed. The Go job completed module metadata/checksum verification, vet, unit/integration tests, race detector, and binary build, then failed at `make diff-check` because three newly added Markdown lines contain trailing spaces:
- `docs/case-studies/jianye-textiles/REFERENCE_AUDIT.md` lines 3–4.
- `docs/plan/SITECREATOR_DESIGN_PLAN.md` line 3.

This is a real quality-gate failure. Remove the trailing whitespace without disabling `git diff --check`, then rerun CI on the resulting exact HEAD. Do not merge PR #1 until the current PR head has successful Go and all lint checks.

## Outstanding P1 work

- [ ] Remove the three reported trailing-whitespace instances; rerun the complete CI.
- [ ] Run the real EasyAdmin PersistedCenter + SQLite worker integration tests, including hook rollback, cancellation, restart recovery and failure injection.
- [ ] Connect a concrete project-permission policy adapter and one-time approval verifier before enabling mutating Agent tools.
- [ ] Add and verify at least one real Agent executor/provider adapter.
- [ ] Expose Agent submission only through an authenticated, project-scoped application boundary.
- [ ] Verify task state, TaskLink state and Agent run event history converge after success, failure, cancellation and process interruption.
- [ ] Complete code/design review of PR #1 and merge only after exact-head checks pass.
- [ ] After merge, verify `main` CI and delete the merged feature branch.

## Later phases

| Phase | Scope | State |
|---|---|---|
| P2 | Multi-source website discovery, safe scanning, immutable evidence and findings | Planned |
| P3 | Experience Blueprint, journeys, information architecture and design system | Planned |
| P4 | Structured CMS, content schemas, media, provenance, rights and inquiry workflows | Planned |
| P5 | Dynamic no-build runtime, versioned components and visual authoring | Planned |
| P6 | Integrations, quality evaluation, release, deployment and rollback | Planned |
| P7 | Reusable solution packs and a second materially different experience proof | Planned |

## Human / environment inputs still needed later

- Business-owner confirmation of Jianye's product units, measurement basis, MOQ, sampling policies, claims and certifications.
- Confirmation of rights to reuse original images, logos, article copy and certificates.
- Production publishing, DNS/domain changes, credential reveal and destructive operations require explicit authorization.
- Repository ruleset/branch protection should require the `go` and `lint` checks on `main`; current integration permissions do not expose a write/read path for repository administration settings.
