# Branch and Pull Request Ledger

**Status date:** 2026-12-22 (UTC)  
**Rule:** every live branch contains `docs/plan/README.md`. A feature branch is deleted immediately after its PR is merged and its merge commit is verified on the target branch. An unmerged implementation branch is retained.

## SiteCreator branches

| Branch | Head at audit | PR / purpose | Merge state | Branch action |
|---|---|---|---|---|
| `main` | `fd1b5d6b758cb9868366ce00775bdfcf05a066ee` | Default integration branch | Current | Keep |
| `architecture/bootstrap` | `b7069efa030945ac67c4de188814c9b732935ffb` | [PR #1](https://github.com/iotames/sitecreator/pull/1), platform foundation and Agent runtime | Open; not merged | Keep; do not delete |
| `ci/bootstrap-default-branch-workflow` | `6068e1521a1d7af00da24b98b43a1947c2d0dfe6` | [PR #2](https://github.com/iotames/sitecreator/pull/2), install CI workflow on main | Merged | Delete |
| `ci/fix-push-trigger-map` | `44597d14b34287e36dd7cc87550e82bb062899fb` | [PR #3](https://github.com/iotames/sitecreator/pull/3), explicit push event mapping | Merged | Delete |
| `ci/fix-golangci-action-reference` | `23383081d36236ddef85756e80418e400c0703d2` | [PR #4](https://github.com/iotames/sitecreator/pull/4), valid immutable lint Action reference | Merged | Delete |
| `ci/probe-runner` | `9d4f64ca846fabb7b4103c0e64948e0c0bd9ab8c` | Temporary runner/actionlint diagnostic workflow | Diagnostic only; no product PR | Delete after confirming diagnostic result (confirmed) |

## EasyAdmin branches touched for SiteCreator

| Branch | Head at audit | PR / purpose | Merge state | Branch action |
|---|---|---|---|---|
| `main` | `ee04335fd9ad7673bcc237fb42617c9942071501` | Default integration branch | Current | Keep |
| `fix/context-aware-module-sql` | `93dea5e4ab73689db80b9f5f46e5e650d4b9b05f` | [PR #4](https://github.com/iotames/easyadmin/pull/4) | Merged | Delete |
| `fix/task-center-mutex-key` | `19d365ff326eaf5d4ba1ce88a3d89e54ae4d36d7` | [PR #5](https://github.com/iotames/easyadmin/pull/5) | Merged | Delete |

EasyAdmin's `docs/plan/README.md` was already present on all three inspected branches.

## Cleanup protocol

1. Verify the PR is merged and obtain its merge commit SHA.
2. Verify the merge commit is reachable from the destination branch.
3. Verify no open PR or active work references the branch.
4. Delete the merged feature branch; never delete `main` or an unmerged active branch.
5. Re-list remote branches and confirm the ref is absent.
6. Record the deletion date/result in this ledger.

## Current cleanup limitation

The GitHub connector available in this session can inspect branches and update refs, but it does not expose a branch-delete operation. No deletion has been performed or claimed. The six SiteCreator cleanup targets and two EasyAdmin cleanup targets above remain explicit outstanding cleanup actions. Use GitHub's branch delete UI or `git push origin --delete <branch>` after the normal merge/ownership checks. The product branch `architecture/bootstrap` must remain until PR #1 is merged.
