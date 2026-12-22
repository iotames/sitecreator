# Branch and Pull Request Ledger

**Status date:** 2026-12-22 (UTC)

## SiteCreator

| Branch | PR / purpose | Merge state | Required action |
|---|---|---|---|
| `main` | Default integration branch | Active | Keep |
| `architecture/bootstrap` | [PR #1](https://github.com/iotames/sitecreator/pull/1), platform foundation and Agent runtime | Open; not merged | Keep until PR #1 is merged |
| `ci/bootstrap-default-branch-workflow` | [PR #2](https://github.com/iotames/sitecreator/pull/2), default-branch CI bootstrap | Merged | Delete |
| `ci/fix-push-trigger-map` | [PR #3](https://github.com/iotames/sitecreator/pull/3), push event trigger correction | Merged | Delete |
| `ci/fix-golangci-action-reference` | [PR #4](https://github.com/iotames/sitecreator/pull/4), valid immutable lint Action reference | Merged | Delete |
| `ci/probe-runner` | Temporary runner/actionlint diagnostic workflow | Diagnostic completed; no product PR | Delete |

## EasyAdmin branches changed for this project

| Branch | PR / purpose | Merge state | Required action |
|---|---|---|---|
| `main` | Default integration branch | Active | Keep |
| `fix/context-aware-module-sql` | [PR #4](https://github.com/iotames/easyadmin/pull/4) | Merged | Delete |
| `fix/task-center-mutex-key` | [PR #5](https://github.com/iotames/easyadmin/pull/5) | Merged | Delete |

EasyAdmin's `docs/plan/README.md` was verified present on all three inspected EasyAdmin branches. SiteCreator's plan constitution has now been added to every currently listed SiteCreator branch.

## Branch lifecycle

1. Before a branch is considered ready, ensure it contains `docs/plan/README.md` and a current execution handoff.
2. Keep one active implementation branch for the current integration unit; do not create parallel branches for successive fixes.
3. Verify PR merge status and merge commit reachability on the destination branch.
4. Delete the merged feature branch immediately after verification. Never delete main or an unmerged active branch.
5. Re-list remote branches and verify the ref is absent.
6. Update this ledger and the work log in main after every merge/deletion.

## Cleanup outstanding

The merged CI feature branches and the temporary probe branch remain remote refs and still need deletion. The two merged EasyAdmin feature refs also remain. The GitHub operation set available in this session exposes branch listing and ref updates but no branch-delete action; no deletion is claimed here. Use GitHub's branch delete UI or `git push origin --delete <branch>` after the normal merge/ownership checks.

Do not delete `architecture/bootstrap` until PR #1 is merged and the resulting main branch passes its post-merge CI.
