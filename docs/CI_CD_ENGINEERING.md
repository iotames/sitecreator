# CI/CD Engineering Contract

## Single quality gate

Run `make ci` before pushing. GitHub Actions executes the same checks in separately reported stages:

1. Go formatting (`gofmt`) across application and in-repository modules.
2. Canonical module metadata (`go mod tidy`) for each module, with a patch printed on drift.
3. Dependency checksum integrity (`go mod verify`).
4. Unit and integration tests with test caching disabled.
5. Race detector tests for every Go module.
6. Static analysis with `go vet`.
7. Reproducible-path build with `-trimpath`.
8. Git whitespace validation.

The modules are validated independently: root application, `lib/agent`, and `lib/experience`. EasyAdmin and its nested libraries are validated by their own repository CI; SiteCreator checks the exact pinned EasyAdmin submodule commit during application tests and build.

## GitHub event policy

- Feature branch pushes are validated by the associated pull-request synchronization event; this avoids duplicate push and PR workflows for one commit.
- Pushes to `main` are validated after merge.
- `merge_group` validates the exact merge-queue candidate when merge queue is enabled.
- `workflow_dispatch` supports an intentional manual rerun.
- Concurrency cancellation keeps only the newest commit for a branch/PR active. An older run is never treated as evidence for the latest commit.

## Dependency maintenance

Dependabot checks root and nested Go modules plus GitHub Actions weekly. Updates remain pull requests and must pass the same quality gate. Actions are pinned to full commit SHAs with a human-readable release comment.

## Required repository settings

For a true merge gate, configure the `go` check as required, require branches to be up to date before merge, and restrict direct pushes to `main`. If merge queue is enabled, require the `go` check on merge-group commits.

## Release boundary

CI verifies source quality and buildability. Packaging, signed provenance, staging deployment, production publish and rollback are separate release-stage responsibilities; they are not silently coupled to a successful test run.
