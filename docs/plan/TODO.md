# SiteCreator — Main-Branch Handover TODO

Project state: **In progress**. The default branch contains the handover/CI baseline. The initial application implementation is still in PR #1.

## §0 Resume protocol

1. Read `docs/STATUS.md` and `docs/BRANCHES.md`.
2. Fetch the current head of `main` and PR #1; never assume the SHAs below remain current.
3. Fetch the latest push and pull_request workflow runs for the exact PR head.
4. Keep the work on `architecture/bootstrap` while PR #1 is open. Do not create another implementation branch.
5. Fix the currently reported whitespace violations, run the full `make ci` workflow and all lint jobs, update this TODO and `docs/STATUS.md` with exact evidence.
6. Review PR #1. Merge only when the current head is green and the complete diff is reviewed.
7. After merge, verify main's CI and delete `architecture/bootstrap`. Update the branch ledger.
8. Continue with the next P1 step from the feature branch's phase plan, not by opening speculative parallel branches.

## §1 State table

| Work item | State | Evidence / next action |
|---|---|---|
| Main CI workflow bootstrap | Done | PR #2 merged |
| Push event trigger correction | Done | PR #3 merged |
| golangci-lint Action reference | Done | PR #4 merged |
| SiteCreator handover docs on main | This commit | Verify all listed files on main |
| Feature platform foundation | In PR | PR #1; not in main yet |
| Feature branch plan constitution | In progress | Ensure all surviving refs contain docs/plan/README.md |
| PR #1 Go quality gate | Blocked | Latest run failed only at diff-check whitespace; remove 3 trailing spaces |
| PR #1 lint matrix | Passed on latest observed HEAD | Re-run on new HEAD; old SHA result is not reusable |
| EasyAdmin PR #4 and #5 | Merged | Verify pinned submodule in SiteCreator parent CI |
| Merged branch cleanup | Blocked by available GitHub operation set | Delete the merged branch refs listed in docs/BRANCHES.md |
| P1 full integration acceptance | Not done | Real PersistedCenter/SQLite restart/failure tests, concrete policy + approval adapter, real executor, authenticated entry point |

## §2 Phase state

| Phase | Scope | State |
|---|---|---|
| P0 | Repository/product architecture foundation and initial Jianye evidence | Source is in PR #1; awaiting integration |
| P1 | Durable Agent runtime and governance | In progress; not yet end-to-end accepted |
| P2 | Discovery, safe scanner and evidence | Planned |
| P3 | Blueprint, information architecture and design system | Planned |
| P4 | CMS, structured content, media and inquiry workflows | Planned |
| P5 | Dynamic no-build runtime and visual editor | Planned |
| P6 | Integrations, quality, release and operations | Planned |
| P7 | Solution packs and second-experience generalization | Planned |

## §3 Non-negotiable delivery rules

- Every live branch must contain `docs/plan/README.md`.
- Every merged feature branch is deleted after merge verification; keep main and open implementation branches.
- Do not report an item as complete without source evidence and a passing verification command.
- Exact current PR HEAD must pass Go and all lint jobs before merge.
- Never disable a quality gate to turn CI green.
- Keep main's handover and branch ledger current at every merge or branch cleanup.
- The design/implementation pair and STEP file govern future phase work; do not start a new phase from chat instructions alone.
- Publishing, DNS changes, credential disclosure and destructive production operations require explicit authorization.

## §4 Progress log

| Date | Result |
|---|---|
| 2026-12-22 | Added main-branch handover documents; PR #1 remains open and its latest observed CI is blocked by three trailing-whitespace lines. |
