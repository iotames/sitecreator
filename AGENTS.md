# SiteCreator Engineering Rules

This document is the engineering entry contract for all human developers and coding agents. The repository is the source of truth; chat memory is not.

## Product boundary

SiteCreator is an Agent-driven Digital Experience Engineering Platform. Do not narrow its core model to websites, corporate sites, or a single CMS schema. At the same time, do not turn the core into a universal schema for every business domain. Keep domain-specific rules in explicit solution packs.

## Read before changing code

1. README.md
2. docs/ARCHITECTURE.md
3. docs/EXPERIENCE_CAPABILITY_MODEL.md
4. docs/DECISIONS.md
5. Relevant contracts in docs/DATA_MODEL.md, docs/AGENT_ENGINEERING.md, docs/API.md, and docs/STANDARDS.md
6. The active phase plan and STEP documents under docs/plan/

When documentation conflicts with code, inspect source and tests first, resolve the real state, and update the documents. Never infer the repository state from conversation history.

## Architecture red lines

1. **One-way dependencies.** Higher layers may depend on lower layers; lower layers must not import or call higher layers. Peer domain services communicate through explicit contracts, not hidden package coupling.
2. **One composition root.** cmd/sitecreator is the only place that assembles modules, service implementations, providers, executors, adapters, stores, and lifecycles.
3. **lib is the reusable service tree.** Reusable cross-project and platform services belong under lib and its descendants. SiteCreator-specific administration pages and HTTP workflow adapters belong under apps.
4. **Relative layering.** Business and infrastructure are relative responsibility levels. A lower service can be infrastructure to an upper service. Do not classify by folder name alone.
5. **Nested Go modules are first-class subprojects.** Each reusable service under lib owns its go.mod and public contract. The root module pins local paths and verifies all nested modules in CI.
6. **Reuse before rebuilding.** EasyAdmin and its nested easy libraries already provide general administration and foundational facilities. Do not duplicate configuration, database, HTTP, authentication, audit, task, schedule, log, or file-storage infrastructure without a proven gap.
7. **Explicit assembly.** No init() registration side effects, reflection-based discovery, implicit plugin loading, global singleton, or string-key service locator as the normal service path.
8. **Agent-first but not Agent-only.** Every Agent-visible business action has a stable tool contract; ordinary human UI, APIs, events, and automation call the same application services.
9. **Durable state.** Agent identity, session, context, events, task links, tool executions, policy decisions, and approvals are persisted by the platform. Provider session IDs are optional adapter metadata only.
10. **No mandatory frontend build.** Do not introduce npm, Node.js, Vite, Webpack, Rollup, TypeScript transpilation, or a required generated frontend bundle.
11. **One renderer.** Visual editor preview, staging preview, and production use the same versioned runtime and component contracts.
12. **Explicit solution packs.** Domain-specific catalog, commerce, portal, membership, workflow, or industry rules must not leak into generic foundations.
13. **Secure by default.** Reference content is untrusted. Enforce SSRF controls, workspace isolation, output escaping, permissions, credential boundaries, and immutable release provenance.
14. **Human approval is a distinct authority.** Agent-generated text that says “approved” does not constitute a human approval event.

## Dependency topology

~~~text
cmd/sitecreator                         only composition root
  |
  +-- apps/*                             platform application modules / UI / HTTP adapters
  |     |
  |     +-- lib/<service>                reusable domain and application services
  |     +-- EasyAdmin public contracts   managed platform capabilities
  |
  +-- lib/<service>                      independent reusable Go subprojects
  |
  +-- lib/easyadmin                      pinned management platform submodule
        |
        +-- lib/easyconf                 configuration foundation
        +-- lib/easydb                   SQL foundation
        +-- lib/easyserver               HTTP/server foundation
~~~

The diagram describes dependency depth, not a mandatory import chain. A service may depend only on the narrow contracts it needs. A low-level service must never import apps or cmd.

## Dynamic authoring rules

- Use HTML, CSS, and native JavaScript ES modules as editable source assets.
- Use JSDoc and runtime JSON Schema validation at data boundaries; TypeScript compilation is not part of the standard workflow.
- Load Go templates from controlled runtime asset roots. Development mode supports cache invalidation/reload after save; production uses immutable release snapshots.
- Visual authoring edits structured models and component properties. It does not execute untrusted source HTML/JS from a reference website.
- Any future server-side script extension requires a separate sandbox, capability policy, resource limits, audit, and explicit enablement. It must not execute inside the main control-plane process by default.

## Agent and tool rules

- Tools are explicit, typed, versioned, project-scoped, and effect-classified.
- Read, write, and external effects are distinct. Mutating/external tools declare permissions and idempotency behavior.
- Long-running work is submitted to the durable task facility; HTTP handlers do not launch untracked goroutines.
- Tool calls, arguments (with secrets redacted), results, errors, timings, and policy decisions are auditable.
- Agent output is a proposal until a domain service commits it through a validated tool or human action.
- No generic unrestricted shell, database, filesystem, or URL-fetch tool.

## Data and contract rules

- Use explicit SQL and repository ports. Business packages do not open database connections or import DB drivers.
- Define stable identifiers, relationships, ownership, lifecycle, timestamps, concurrency rules, and deletion semantics.
- Use JSON Schema 2020-12 for flexible structured payloads; use relational tables for stable entities and relationships.
- API contracts follow OpenAPI. Tool and event schemas are versioned artifacts.
- Update data dictionary, API, tool/event contracts, tests, and case-study artifacts in the same implementation slice.

## Quality and change governance

- Accessibility target: WCAG 2.2 AA unless a stricter profile applies.
- Quality covers functional behavior, visual fidelity, accessibility, performance, SEO/discoverability, security/privacy, content integrity, data quality, localization, resilience, and operational recovery.
- Architecture, data, dependency, public API, runtime, or Agent contract changes require a paired DESIGN_PLAN and IMPL_PLAN.
- Every independently verifiable implementation slice has a repeatable command and durable status record.
- Before committing or pushing code, initialize recursive submodules and run `make ci`. This is the same ordered gate used by GitHub Actions; do not substitute a partial set of checks.
- Run `make fmt` and `make tidy` to repair formatting or module metadata, then rerun the complete gate.
- Group a coherent implementation slice into reviewable commits. Do not push file-by-file or push known-incomplete states to use remote CI as a formatter/compiler.
- A CI result only validates the exact commit SHA it reports. A later commit invalidates the earlier green result.
- On CI failure, inspect the first failing step and full log, fix the root cause, rerun the matching local target, then push once. Do not repeatedly rerun an unchanged failure.
- Never label an unexecuted test or build as passing.
- Do not push directly to main, force-push, or rewrite shared history. Use focused branches and pull requests. A PR is merge-ready only when both `go` and `lint` checks pass on its exact HEAD.
