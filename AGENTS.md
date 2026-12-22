# SiteCreator Engineering Rules

This file is the entry contract for every human developer and coding agent working in this repository.

## Read before changing code

1. README.md
2. docs/ARCHITECTURE.md
3. docs/DECISIONS.md
4. The relevant contracts in docs/DATA_MODEL.md, docs/AGENT_ENGINEERING.md, and docs/API.md
5. The current phase documents under docs/plan/

When a document conflicts with code, inspect the implementation and tests first, correct the inconsistency, and record the resulting decision. Do not infer repository state from a previous conversation.

## Non-negotiable architecture rules

1. **Dependencies point downward only.** The composition root may know all modules. An application module may depend on reusable services and public platform contracts. A reusable service must not import an application module or the composition root.
2. **One composition root.** cmd/sitecreator is the only place that assembles modules, providers, executors, stores, and lifecycle. Do not add secondary global registries or hidden package-level initialization.
3. **Keep lib reusable.** Cross-project capabilities and reusable services belong under lib and its subdirectories. SiteCreator-specific HTTP/UI workflows belong under apps. Do not put business-specific rules in generic foundations.
4. **Reuse before rebuilding.** EasyAdmin and its nested easy libraries already provide configuration, SQL access, HTTP lifecycle, authentication, audit, tasks, scheduling, and storage foundations. Do not create parallel infrastructure without a documented gap and a design decision.
5. **Explicit registration.** No init() side effects, reflection-based directory scanning, implicit plugin discovery, or string-key service locator as the normal call path.
6. **Agent-first contracts.** Agent capabilities must be discoverable from typed, versioned tool contracts. Read and write operations are distinguished; write/external tools declare permissions, idempotency semantics, and audit behavior.
7. **Durable state.** Agent identity, task state, events, tool execution, decisions, and release history are stored by SiteCreator. A remote provider session identifier is never the only source of truth.
8. **Long work is task work.** HTTP handlers do not start untracked goroutines. Website scans, generation, QA, and deployment run through the persisted task facility.
9. **No build-based frontend.** HTML, CSS, and native JavaScript modules are served as source assets. Do not introduce npm, Node.js, Vite, Webpack, TypeScript compilation, or a required frontend build.
10. **One rendering model.** Editor preview and public-site rendering use the same page/section renderer and the same template assets. A saved development edit must be visible without rebuilding or recompiling.
11. **Explicit human gates.** Agents may analyze, propose, build, and test within their granted scope. Publish, domain changes, credential access, destructive operations, and other declared high-risk actions require the appropriate authorization.
12. **Security is part of the contract.** Reference websites are untrusted input. Protect against SSRF, prompt injection, path traversal, unsafe HTML, credential leakage, and cross-project workspace access.

## Layering model

~~~text
cmd/sitecreator                Composition root; the only place that wires the system
  |
  +--> apps/*                  SiteCreator application modules and HTTP/UI workflows
  |      |
  |      +--> lib/services/*   Reusable agent, factory, website, CMS-domain services
  |      |
  |      +--> EasyAdmin public module/platform contracts
  |
  +--> lib/easyadmin           Pinned EasyAdmin submodule
           |
           +--> lib/easyconf, lib/easydb, lib/easyserver
                              Nested, more fundamental infrastructure libraries
~~~

The relationship is conceptual as well as physical: a service may be infrastructure to a higher service and a business capability to a lower one. Judge a package by the responsibilities it serves, not by its name.

## Go package conventions

- Packages expose narrow constructors and interfaces; callers inject the dependencies they actually use.
- Keep provider SDKs, browser automation libraries, database drivers, and external service clients behind adapters.
- Do not expose a lower-level DB handle to domain packages. Application services define repositories or narrow persistence ports.
- Keep SQL visible and parameterized. Avoid ORM magic and implicit schema mutation.
- All I/O accepts context and has explicit timeout/cancellation semantics.
- API, tool, event, and persisted-data changes must update their contracts, tests, and documentation together.

## Frontend conventions

- Use browser-native ES modules with explicit imports and exports.
- Keep markup, styling, behavior, and content data separately editable.
- Use JSDoc types and runtime schema validation at API/data boundaries; do not use TypeScript as a required compile step.
- Avoid unsafe innerHTML. Prefer DOM APIs and explicit escaping.
- The page editor manipulates structured page/section data; it does not execute arbitrary source code supplied by reference websites.
- Keep one shared page renderer for editor preview and production delivery.

## Change governance

- Architecture, dependency-direction, data-model, public API, or tool-contract changes require paired DESIGN_PLAN and IMPL_PLAN documents in docs/plan/.
- The DESIGN_PLAN is the design authority; the IMPL_PLAN translates it into ordered, verifiable work slices.
- A design approval and an implementation authorization are separate gates for future work. Do not infer implementation permission from a design discussion.
- Every implementation slice needs a repeatable verification command and a truthful status. A checkbox is not proof of a passing test.
- Do not push directly to main, force-push, or rewrite published history. Use a focused branch and pull request.
- Do not claim a build, browser test, integration test, or deployment passed unless it was actually run and its result is recorded.
