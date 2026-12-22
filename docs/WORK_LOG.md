# Work Log

All timestamps below are UTC. This log records repository-visible changes and their verification evidence, not intentions.

## 2026-12-22

### SiteCreator main handover
- Confirmed `main` previously contained only a short README and `.github/workflows/ci.yml`; no `docs/` directory, plan constitution, TODO or branch ledger existed.
- Added a durable root README and `docs/STATUS.md`, `docs/BRANCHES.md`, `docs/WORK_LOG.md`, `docs/CI_CD.md`, `docs/plan/README.md` and `docs/plan/TODO.md` to the default branch.
- Copied the repository plan constitution into `docs/plan/README.md`; the same path is required on every surviving branch.
- Recorded PR #1 as the single active implementation transfer point. The P1 source is not described as merged.

### CI workflow bootstrap and repair
- PR #2 merged the canonical CI workflow to main.
- PR #3 made the push event map explicit.
- PR #4 fixed the golangci-lint Action reference to `golangci/golangci-lint-action@<full SHA>`.
- The diagnostic runner and actionlint probe established that GitHub-hosted runner startup works and the invalid Action reference was the workflow-graph failure.
- Latest observed PR #1 HEAD at handover: `b7069efa030945ac67c4de188814c9b732935ffb`.
- Latest observed CI runs on that HEAD: #51010543294 (push) and #51010550714 (pull_request), both failed at the final whitespace check. The lint matrix passed; tests, race detector and build passed before that final check.
- Three trailing-whitespace instances are recorded in `docs/STATUS.md` and must be removed before the PR can merge.

### EasyAdmin foundation changes
- EasyAdmin PR #4 merged as `17744e75bb63af0292fd1a322dd48d7dd5e29fe2`.
- EasyAdmin PR #5 merged as `ee04335fd9ad7673bcc237fb42617c9942071501`.
- The SiteCreator feature branch pins the latter SHA in `lib/easyadmin`.
- Merged EasyAdmin feature branches remain in the remote branch list and are marked for deletion in `docs/BRANCHES.md`.

## Handover rule

A new execution session must begin with `docs/STATUS.md`, `docs/BRANCHES.md`, and `docs/plan/TODO.md`, then verify the exact live refs and CI runs before changing code. Chat history is not the source of project state.
