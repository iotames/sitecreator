# CI/CD Engineering Contract

## Goals

The repository has one repeatable quality gate shared by local development and GitHub Actions. CI is a merge gate, not a remote formatter or the first place basic compilation errors are discovered.

## Trigger policy

- Pull requests targeting `main` run the required Go and lint jobs.
- Pushes to `main` run the same verification after integration.
- `merge_group` runs the checks required by GitHub merge queue.
- `workflow_dispatch` is reserved for an explicit manual verification.
- Feature-branch pushes are validated by the open pull request workflow; they do not independently start a duplicate push workflow.
- A new commit cancels obsolete runs for the same PR/ref. No path filters are used for the required workflow, so a docs-only or workflow-only PR cannot accidentally leave a required status check missing.

## Local developer gate

After changing code, module dependencies, nested Go modules or Git submodule references:

```bash
make submodules
make ci
```

To repair rather than merely check formatting/module metadata:

```bash
make fmt
make tidy
make ci
```

`make ci` is ordered and fail-fast. It verifies, without changing the working tree:

1. Recursive submodules are initialized at the exact SHAs recorded by the parent repository.
2. Go sources are gofmt-clean; failures print the exact formatter diff.
3. Every first-party Go module has canonical `go.mod` and `go.sum` (`go mod tidy -diff`).
4. Downloaded module checksums verify.
5. `go vet` passes for root, Agent and Experience modules.
6. Unit and integration tests run without cached test results.
7. The race detector runs for every first-party Go module.
8. The application binary builds with `-trimpath`.
9. The patch has no whitespace errors (`git diff --check`).

The separate lint job runs the same pinned golangci-lint version against each first-party Go module. Its configuration starts from the standard linter set; custom rules must be justified by a concrete quality requirement and tuned in source control.

## Dependency and supply-chain policy

- Git submodules are pinned by commit SHA; never follow a floating branch from the application repository.
- A dependency change must be verified in its own repository CI and then tested through the parent repository's pinned submodule revision.
- Go modules are canonicalized before commit. CI uses the non-mutating `go mod tidy -diff` check.
- GitHub Actions are pinned to full commit SHAs, with release tags recorded as comments for human readability.
- Dependabot checks Go module and GitHub Actions updates weekly. Dependency updates are ordinary PRs and must pass the same checks.
- CI tokens receive read-only repository contents permission. Checkout credentials are not persisted into the job workspace.

## Pull request and commit discipline

- Make one coherent implementation change, run `make ci`, then commit and push it as one logical unit.
- Do not push intermediate files or commits that are known not to compile or format.
- When a check fails, inspect the first failing step and its full log, fix the cause, run the identical local target, and update the PR. Do not repeatedly rerun an unchanged failure.
- The exact current PR head must have successful `go` and `lint` checks before merge. A green result on an earlier SHA is not evidence for a later SHA.
- Never force-push or bypass a failed required check. Prefer small, reviewable commits and keep the plan/TODO synchronized with verified state.

## Release boundary

The PR workflow proves the source is ready to integrate. The main-branch workflow proves the integrated revision. A version tag starts the release workflow; publishing binaries, deploying production, changing DNS or revealing credentials remains a separate explicitly authorized operation.

## Repository administration

Repository administrators should configure branch protection or a ruleset for `main` to require the `go` and `lint` status checks, prohibit force pushes, and require the branch to be current (or use merge queue). The GitHub integration used for this change cannot read or modify the repository's branch-protection settings, so that setting must be verified by an administrator in GitHub repository settings.
