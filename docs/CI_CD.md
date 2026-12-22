# CI/CD Engineering Contract

## Required behavior

- Pull requests targeting `main` run the Go quality gate and the lint matrix.
- Pushes to `main` run the same verification after integration.
- `merge_group` runs the checks required by GitHub merge queue.
- `workflow_dispatch` is available for deliberate manual verification.
- Feature branches are checked by their pull-request workflow; do not run a duplicate push workflow for every feature commit.
- New commits cancel obsolete runs for the same PR/ref.
- No path filters are used for the required PR workflow; documentation-only and workflow-only PRs still receive the required checks.

## Local gate

After changing Go code, module dependencies, nested modules or submodule references:

~~~bash
make submodules
make ci
~~~

Repair formatting/module metadata before verification with:

~~~bash
make fmt
make tidy
make ci
~~~

The ordered, fail-fast `make ci` gate verifies recursive submodule pins, gofmt, `go mod tidy -diff`, downloaded checksums, vet, unit/integration tests, race detection, production build and committed-patch whitespace. The separate lint matrix runs the pinned golangci-lint version for the root, `lib/agent` and `lib/experience` Go modules.

## Workflow safety and dependencies

- Git submodules pin exact commit SHAs; no floating branch dependencies.
- A foundation change is tested in its own repository and then in the parent repository at the pinned revision.
- GitHub Actions use full immutable commit SHAs with release tags in comments.
- CI uses read-only repository contents permissions and does not persist checkout credentials.
- A failed check is diagnosed from its first failing step and full log; fix the cause rather than repeatedly rerunning unchanged code.
- Exact current PR HEAD must pass Go and every lint job before merge. A green check on an earlier SHA does not count.
- Never bypass a failed gate or force-push shared history.

## Branch protection

The repository administrator should require the `go` and `lint` checks on `main`, prohibit force pushes, and require the branch to be current or use merge queue. The current GitHub connector does not expose repository ruleset/branch-protection administration, so this remains an administrator verification item.

## Release boundary

CI verifies source integration. Release tagging, production deployment, DNS changes, credential reveal and destructive actions are separate controlled operations requiring their own authorization.
