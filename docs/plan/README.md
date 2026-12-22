# Plan Governance

This directory is the durable source of truth for multi-step SiteCreator work. A new Agent must inspect the repository, current branch, code, tests and plan files; chat history is not an implementation state store.

## Governing documents

- SITECREATOR_DESIGN_PLAN.md: platform-level product and architecture authority.
- SITECREATOR_IMPL_PLAN.md: overall phase sequence and implementation red lines.
- TODO.md: current phase and Jianye pilot status, updated only from verified evidence.
- Pn_*_DESIGN_PLAN.md: one design authority per phase.
- Pn_*_IMPL_PLAN.md: implementation slices governed by that phase's design.
- STEPn_*.md: independently verifiable work under docs/plan/<PHASE>/.

The design plan defines purpose, boundaries, data/contracts, current decisions and acceptance. The implementation plan defines scope, ordering, risks and verification. Each STEP defines exact work surface, actions, commands and completion criteria.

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

## Lifecycle and execution rules

1. Inspect repository and dependency source before designing.
2. Write/review design with evidence, alternatives, decisions, data model and acceptance.
3. Complete a quality pass across engineering practice, usability, complexity and architectural consistency.
4. Obtain design approval for a new major scope and explicit implementation authorization before starting that planned phase.
5. Execute STEP files in dependency order; update TODO.md after verified state changes.
6. A checkbox is not proof of a passing command. Do not mark a step implemented unless the specified verification actually ran and passed.
7. Keep source evidence, inference, verified facts, human decisions and approvals distinct.
8. Use EasyAdmin's durable task facility for long-running work; do not create a parallel scheduler.
9. Do not create empty speculative modules or expose unrestricted shell/DB/filesystem tools.
10. Never force-push or rewrite shared history. Use focused branches and pull requests.

The initial P0 repository foundation was created under the user's explicit instruction to design, implement and push the base platform. Subsequent phases are now planned here and require implementation in dependency order. Production publish, domain/DNS changes, credential reveal and destructive operations require separate explicit authorization.
