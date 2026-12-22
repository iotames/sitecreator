# Work Log

All times are UTC. This log records repository-visible state and verification evidence, not intentions.

## 2026-12-22 — Main-branch handover and branch governance

- Confirmed main previously held only a short README and the CI workflow, with no `docs/` handover or `docs/plan/README.md`.
- Added the main-branch status, branch ledger, work log, CI contract, plan constitution and execution TODO.
- Updated the root README to make the handover path and the active PR explicit.
- Copied the plan-directory constitution to every currently listed SiteCreator branch, including the active implementation branch and the temporary/merged refs that still exist remotely.
- Preserved the SiteCreator phase-specific index as `docs/plan/SITECREATOR_PLAN_INDEX.md`.
- Set the canonical CI push trigger to main only; feature branches are validated by their pull-request workflow, avoiding duplicate push and PR runs.

## CI root-cause and repair history

- PR #2 merged the canonical CI workflow to main.
- PR #3 made the push event map explicit.
- PR #4 corrected the golangci-lint Action reference to the required `golangci/golangci-lint-action@<full SHA>` form.
- A temporary runner probe confirmed GitHub-hosted runner startup and ran actionlint against the workflow.
- The latest completed full run on feature code baseline `b7069ef` reached and passed module checks, vet, tests, race detector and build; final `git diff --check` failed on three Markdown trailing-space instances. The lint matrix passed.
- The next code/CI action is to remove those whitespace defects and verify the resulting exact PR head.

## EasyAdmin infrastructure

- EasyAdmin PR #4 merged as `17744e75bb63af0292fd1a322dd48d7dd5e29fe2`.
- EasyAdmin PR #5 merged as `ee04335fd9ad7673bcc237fb42617c9942071501`.
- SiteCreator's active feature branch pins the EasyAdmin submodule to the latter SHA.
- Both EasyAdmin PR-head Go CI runs passed. The parent SiteCreator CI still must validate the integrated submodule with the parent code.

## Branch cleanup

Merged CI branches and the temporary probe ref in SiteCreator, plus two merged EasyAdmin feature refs, remain on the remote. They are listed in `docs/BRANCHES.md`. Their deletion is not complete; it must be verified and then recorded.
