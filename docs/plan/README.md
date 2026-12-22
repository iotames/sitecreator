# Plan Governance

This directory is the durable source of truth for multi-step SiteCreator work. A new agent must read the current plan files and verify the repository state; chat history is not an implementation state store.

## 1. Document pair

Each substantial phase has exactly one pair:

- PHASE_DESIGN_PLAN.md: purpose, current-state evidence, decisions, design contracts, data model, and acceptance criteria.
- PHASE_IMPL_PLAN.md: scope, dependency order, implementation slices, impacted paths, verification commands, risks, and rollback.

The design plan is authoritative. The implementation plan translates it into execution order and must not expand the design scope.

For a phase with multiple independently verifiable slices, create STEPn_*.md files in a matching docs/plan/<phase>/ directory. Each STEP states its goal, exact change surface, verification command, completion criteria, and implementation notes. Do not create empty step files for hypothetical work.

## 2. Lifecycle

1. Inspect the repository and relevant dependency source before designing.
2. Write the design plan with alternatives and explicit decisions.
3. Complete a quality pass across engineering practice, user experience, complexity, and architectural consistency.
4. Obtain explicit design approval for future major changes.
5. Obtain an explicit implementation instruction before starting work.
6. Execute in dependency order, updating the relevant step and verification evidence.
7. Report actual verification and known limitations; do not convert an unrun command into a passing check.

The initial P0 foundation in this repository was created under the user's explicit instruction to design, implement, and push the initial architecture. This does not automatically authorize future architectural expansions.

## 3. Execution rules

- One composition root and one current phase plan.
- A step is complete only after its verification command has actually passed.
- Long-running work uses the persisted task facility; no unowned goroutines.
- If a design assumption is contradicted by source or tests, stop expanding that path, record the evidence, and update the design before continuing.
- Keep changes small enough to verify. No speculative abstractions or empty packages.
- Never force-push or rewrite shared history. Use a focused branch and PR.
- Merge and feature-branch deletion are separate lifecycle actions; do not delete an unmerged branch.
