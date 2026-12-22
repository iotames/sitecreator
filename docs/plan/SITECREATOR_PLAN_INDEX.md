# SiteCreator Plan Index

This file is the SiteCreator-specific index. The governing plan-directory workflow and lifecycle rules are defined by the adjacent `README.md` constitution.

## Governing SiteCreator documents

- `SITECREATOR_DESIGN_PLAN.md`: platform-level product and architecture authority.
- `SITECREATOR_IMPL_PLAN.md`: overall phase sequence and implementation red lines.
- `TODO.md`: live execution state, dependencies, blockers and progress log.
- `Pn_*_DESIGN_PLAN.md`: one design authority per phase.
- `Pn_*_IMPL_PLAN.md`: implementation slices governed by that phase's design.
- `STEPn_*.md`: independently verifiable work under `docs/plan/<PHASE>/`.

The design plan defines purpose, boundaries, data/contracts, decisions and acceptance. The implementation plan defines scope, ordering, risks and verification. Each STEP defines exact work surface, actions, commands and completion criteria.

## Phase index

| Phase | Design | Implementation |
|---|---|---|
| P1 Agent runtime | P1_AGENT_RUNTIME_DESIGN_PLAN.md | P1_AGENT_RUNTIME_IMPL_PLAN.md |
| P2 Discovery and evidence | P2_DISCOVERY_DESIGN_PLAN.md | P2_DISCOVERY_IMPL_PLAN.md |
| P3 Blueprint and design system | P3_BLUEPRINT_DESIGN_PLAN.md | P3_BLUEPRINT_IMPL_PLAN.md |
| P4 Content, assets and workflow | P4_CONTENT_DESIGN_PLAN.md | P4_CONTENT_IMPL_PLAN.md |
| P5 Dynamic runtime and authoring | P5_RUNTIME_DESIGN_PLAN.md | P5_RUNTIME_IMPL_PLAN.md |
| P6 Quality, release and operations | P6_QUALITY_RELEASE_DESIGN_PLAN.md | P6_QUALITY_RELEASE_IMPL_PLAN.md |
| P7 Solution packs and generalization | P7_SOLUTION_PACKS_DESIGN_PLAN.md | P7_SOLUTION_PACKS_IMPL_PLAN.md |

## SiteCreator-specific execution rules

1. Inspect the current branch, worktree, pinned submodules, exact code, tests and plan files before resuming.
2. The current product integration branch is `architecture/bootstrap`, associated with PR #1. Do not create another implementation branch while this PR remains the active integration unit.
3. `main` is the handover/integration baseline. Keep status, branch ledger, work log and TODO synchronized there after merges and branch cleanup.
4. Every surviving branch must contain `docs/plan/README.md`.
5. Once a PR is merged and its merge commit is verified on the target branch, delete the corresponding feature branch. Never delete main or an unmerged active branch.
6. Never mark an item implemented without source anchors and a passing verification command.
7. Use EasyAdmin's durable Task Center for long-running work; do not create a second generic scheduler.
8. Keep reference data, inferred facts, verified facts, rights status and human approval distinct.
9. Publishing, DNS/domain changes, credential reveal and destructive production operations require explicit authorization.

The initial P0 repository foundation was created under the user's explicit instruction to design, implement and push the platform baseline. P1 remains in progress; P2–P7 are planned and must be executed in dependency order.
