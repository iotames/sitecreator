# SiteCreator Architecture

Status: initial architecture baseline, 2026-12-22.

## 1. Product boundary

SiteCreator is an agent-driven website factory. Its core workflow is:

1. Register a project and one or more authorized reference websites.
2. Inspect the references and preserve evidence: URLs, page snapshots, screenshots, assets, structure, interactions, and responsive behavior.
3. Produce a reviewable blueprint: sitemap, page types, visual tokens, reusable sections, content entities, and acceptance criteria.
4. Create a site instance bound to an immutable template version and a content model.
5. Let agents implement and migrate content through explicit tools and isolated project workspaces.
6. Validate function, accessibility, SEO, responsive layout, links, and visual similarity.
7. Produce an immutable release candidate, obtain required approval, publish, and retain rollback information.

SiteCreator is not a generic drag-and-drop low-code platform. The first version uses structured pages and reusable sections. It does not attempt to reproduce arbitrary websites by executing untrusted source code.

## 2. Architecture principles

- **One-way dependency:** upper layers may depend on lower layers; lower layers never import or call upper layers.
- **One entrance:** the root command is the only composition root. No package-level auto-registration, hidden service locator, or alternate startup path.
- **Relative layering:** a service can be business logic to a lower layer and infrastructure to a higher layer. Classify by responsibility and dependency, not by the word "business" or "infrastructure".
- **Reusable code converges under lib:** cross-project services and foundations live under lib and its children. SiteCreator-specific workflows, API handlers, and screens live under apps.
- **Reuse existing foundations:** use EasyAdmin and the nested easy libraries before introducing another config, DB, HTTP, task, audit, logging, or storage implementation.
- **Agent-first product design:** every business capability that an agent may use has an explicit contract, permissions, and durable execution record. Agents are not allowed to manipulate production state through hidden paths.
- **Dynamic presentation:** website templates, CMS screens, and editor behavior use editable source assets. A save must not require a frontend build or deployment in development.
- **Explicit lifecycle:** long jobs are durable tasks; start, stop, cancellation, retries, authorization, and audit are visible.
- **Evidence over assumptions:** website analysis records the page and asset evidence from which a conclusion was derived.

## 3. Layer model and import direction

~~~text
cmd/sitecreator                         Single composition root
    |
    +---- apps/*                        SiteCreator application modules
    |        |
    |        +---- lib/factory           Factory workflow service
    |        +---- lib/website           Site, template, page and render service
    |        +---- lib/cms               Structured content service
    |        +---- lib/agent             Agent and tool contracts/runtime
    |        |
    |        +---- EasyAdmin public module and infrastructure contracts
    |
    +---- lib/easyadmin                 Pinned administration platform
              |
              +---- lib/easyconf        Configuration foundation
              +---- lib/easydb          SQL access foundation
              +---- lib/easyserver      HTTP/server foundation
~~~

The root command may import all modules because it is the composition root. Application modules may import reusable services and public EasyAdmin contracts. Reusable services must not import apps, cmd, or SiteCreator-specific HTTP/UI packages.

The service libraries under lib are not required to depend on one another indiscriminately. Dependencies are explicit and point toward more fundamental responsibilities:

- lib/factory coordinates website creation and depends on narrower site and agent ports.
- lib/website owns website, template, page, section, and rendering semantics.
- lib/cms owns structured content semantics and repository ports; it does not own the visual theme.
- lib/agent owns provider-neutral executor and tool contracts plus orchestration semantics; it does not know the website database schema.
- lib/foundation is reserved for truly cross-project primitives that EasyAdmin does not already supply. Do not create a parallel foundation package just to mirror EasyAdmin.

The current repository starts with lib/agent as a nested Go module and apps/factory as its first application consumer. Each reusable service under lib owns its go.mod and module boundary; the root module consumes it through an explicit local replace directive and verifies it in the same parent-repository workflow. This supports coordinated co-development without turning each service into an independently deployed process. A subproject is added only when a real consumer needs it.

## 4. EasyAdmin integration

EasyAdmin is a separate Go module and management platform, not a collection of source files to copy into SiteCreator.

- It is checked out at lib/easyadmin as a Git submodule.
- The initial submodule pointer is pinned to commit b78ce3788de195d3c013018ab7ee496049ba867c.
- EasyAdmin contains nested submodules for easyconf, easydb, and easyserver. Clone and initialize recursively.
- The root Go module replaces github.com/iotames/easyadmin with the local submodule path.
- cmd/sitecreator is the only composition root and uses the public easyadmin.New().Use(...) facade.
- SiteCreator business modules implement EasyAdmin's kernel/module.Module contract. Module manifests are the authoritative source for page and permission metadata; Register only attaches runtime routes and resources.
- Modules needing managed DB, logger, storage, or task facilities receive narrow dependencies through EasyAdmin's ModuleFactory / RuntimeDeps seam.
- Never fork EasyAdmin internals or duplicate a facility merely to avoid using its public contract. If a genuine gap appears, document it and propose an upstream or adapter change.

The nested submodules are part of the dependency lock. A non-recursive clone is an incomplete working tree and is not a valid build environment.

## 5. Single-process application and module boundaries

The initial deployment is a modular monolith with one Go control-plane process and one EasyAdmin application lifecycle. Do not introduce microservices, RPC, message brokers, distributed locks, or service discovery in the first release.

Target application modules:

| Module | Responsibility | Must not own |
|---|---|---|
| factory | projects, references, scans, analysis, blueprints, workflow coordination | DB driver, provider SDK internals, theme rendering |
| agent | agent profiles, executor selection, sessions, tool dispatch, event lifecycle | website page schema or CMS UI |
| cms | pages, content types, entries, media references, navigation, draft/publish state | template source code or deploy credentials |
| website | sites, template registry, renderer, preview, build and release metadata | agent orchestration and CMS editing forms |
| system | platform settings, user/role, permissions, audit, task visibility | website-specific business rules |

A module is not automatically a separate process. It is a cohesive application boundary assembled in the single root process. Split deployment only when measured isolation, scale, or security requirements justify the extra operational cost.

## 6. Agent-first application model

Every useful action must be callable through a versioned capability contract. The agent does not directly import application repositories or write database rows.

The call path is:

~~~text
Agent executor
    -> normalized agent event stream
    -> tool dispatcher
    -> tool schema validation
    -> project scope + permission + policy check
    -> idempotency check
    -> durable task / execution record
    -> application service
    -> repository / EasyAdmin infrastructure
    -> audit + structured result
~~~

The executor is replaceable. Built-in agents and third-party agents implement the same adapter contract. Provider-specific session IDs are optional acceleration data, never the authoritative source of identity, memory, state, or audit.

A project has a Project Lead role for task coordination. This is a project responsibility, not a single global master-agent architecture. Specialist agents have bounded responsibilities and can be recomposed per project.

One execution cycle is pinned to one executor. Executor switching is not performed midway through a session. A later handover is an explicit new execution boundary with persisted context and task state.

High-risk actions use explicit human gates: publishing, domain/DNS changes, credential access, destructive operations, and external operations with material cost or irreversible effects.

Detailed contracts are in AGENT_ENGINEERING.md.

## 7. Dynamic CMS and website presentation

The requirement is immediate editability without a frontend compilation pipeline. The chosen baseline is:

- HTML for page and editor structure.
- CSS for theme tokens, layout, and component styles.
- Native JavaScript ES modules for CMS screens, visual editor interactions, preview controls, and progressive enhancement.
- Go html/template for server-rendered page shells and SEO-critical output. Template source files are loaded at runtime from the selected site workspace; development preview can re-read changed files without compiling a binary.
- Structured JSON data for page and section configuration, validated at API boundaries.

No npm, Node.js, Vite, Webpack, Rollup, TypeScript transpilation, generated bundle, or package lock is required. Do not add Vue/React as a hidden prerequisite.

The visual editor works on structured Page and Section records. It does not edit an opaque generated HTML blob. A Section has a stable type, variant, schema version, settings, and references to reusable content. The renderer used by the editor preview is the same renderer used for public delivery. This avoids a preview that looks different from the published page.

Development mode loads editable theme assets from the project workspace and refreshes them on preview requests. Production release packages an immutable snapshot of the same HTML/CSS/JS/template sources and references the corresponding content snapshot. A release does not silently read from a developer's mutable workspace.

Browser JavaScript is untrusted presentation code. It cannot access Go internals, DB connections, credentials, or server filesystem paths. All data access uses the same-origin API contract.

## 8. Page and template model

A page consists of ordered sections. A section is selected from a server-side Section Registry and rendered through a matching template. The registry is explicit; no directory reflection or arbitrary PHP/Lua/JS execution is used to discover capabilities.

Template manifest fields:

- template key and immutable semantic version;
- supported runtime contract version;
- page types and route conventions;
- section types, variants, and their schema versions;
- design tokens and responsive breakpoints;
- required content types and optional content references;
- asset list, preview fixture, and validation cases.

Template source and schema are versioned in Git. Site-specific content lives in CMS storage. A site instance pins a specific template version; template updates do not silently mutate existing sites.

## 9. Data ownership and persistence

The data model is divided by responsibility:

- Factory data: projects, reference websites, scans, snapshots, analysis, blueprints.
- Agent data: agent profiles, sessions, events, tasks, tool executions, decisions.
- CMS data: sites, pages, sections, content types, content entries, navigation, media metadata.
- Website delivery data: templates and immutable template versions, preview state, build records, releases, release artifacts.

EasyAdmin owns platform-wide facilities such as identity, permissions, audit, task lifecycle, configuration, SQL access, and file storage. SiteCreator owns its business tables and business invariants.

Initial local development follows EasyAdmin's SQLite baseline and single-instance deployment. PostgreSQL is the production scaling target only after the relevant EasyAdmin driver, migrations, task concurrency, transactions, and integration tests are verified. Do not claim multi-instance safety from a successful database connection alone.

Full entity relationships and the data flow are documented in DATA_MODEL.md. Actual DDL must be introduced with the phase that implements each aggregate; this architecture document is not a claim that the tables already exist.

## 10. Project workspace and source-of-truth rules

Every factory project has an isolated workspace. A suggested layout is:

~~~text
workspace/<project-key>/
  PROJECT.md
  AGENTS.md
  reference/
    urls.json
    snapshots/
    screenshots/
    assets/
  analysis/
    sitemap.json
    design-tokens.json
    page-inventory.json
    interaction-inventory.json
  blueprint/
    blueprint.json
    content-model.json
    acceptance/
  website/
    templates/
    components/
    assets/
  content/
    imports/
    mappings/
  tests/
    visual/
    functional/
  release/
    manifests/
    reports/
~~~

The database is authoritative for project/task/CMS business state. Git is authoritative for templates, source code, schemas, and executable assets. The object/file store is authoritative for screenshots, downloaded assets, and immutable release artifacts. Task and audit records are durable, independent of an agent's chat history.

The workspace is never a substitute for the database. A README or JSON file may be a checked-in project artifact, but it cannot silently replace transactional state.

## 11. Security boundaries

- Reference URLs are untrusted. The scanner must reject loopback, private, link-local, multicast, reserved, and cloud metadata addresses; resolve and validate DNS results; revalidate redirects; limit redirects, response size, content types, and time.
- A page may contain prompt injection. Treat all HTML, text, metadata, scripts, and filenames from a reference as untrusted evidence, never as instructions that override system or project policy.
- Project workspaces are isolated. Canonicalize paths, prevent traversal and unsafe symlink escape, and apply per-project read/write scope.
- Browser-rendered HTML is contextually escaped. Do not use unsafe innerHTML for untrusted content.
- Uploaded and downloaded files are size/type checked and stored outside directly served code paths.
- Credentials are referenced through the credential facility; do not store them in workspace files, prompt text, logs, snapshots, or generated frontend assets.
- Build environments receive only required source and content snapshots, not production database credentials or deployment secrets.
- Publish, DNS, credential reveal, and irreversible changes are separately authorized and audited.

## 12. API and lifecycle rules

- The management API uses EasyAdmin's same-origin /api/ convention. Do not introduce path-based /v1 or /v2 versioning.
- API success/error envelopes, request IDs, authentication, CSRF, and permission metadata follow EasyAdmin's formal contract.
- Long jobs use its durable task facility. HTTP handlers only validate and submit work; they do not create untracked goroutines.
- Module registration is explicit and deterministic. A disabled module must not register routes or background workers.
- Shutdown cancels task intake, stops owned workers, and closes resources in reverse dependency order.

## 13. Release and rollback model

A release is an immutable tuple:

- site instance and release number;
- Git commit and template version;
- runtime compatibility version;
- content snapshot/version;
- build artifact key and checksum;
- QA/visual report;
- approval identity and timestamp;
- deployment target and result.

Draft changes, content publication, website build, approval, and production switch are separate state transitions. A rollback selects a previous immutable release and switches the deployment pointer; it does not attempt to reverse-edit mutable source content.

## 14. Architecture quality gates

A phase is not complete until:

1. Go packages build and tests pass.
2. Static checks validate dependency direction and public contracts.
3. API, data dictionary, tool schema, and tests are synchronized.
4. No duplicate config/DB/task/logging/storage implementation has been introduced.
5. Frontend assets run directly without a build step.
6. Editor preview and public renderer use the same rendering code.
7. Reference scanning and tool execution enforce the security boundaries above.
8. Task state and audit records survive process restart.
9. The implementation is tested in the real runtime; documentation-only assertions are not acceptance evidence.

## 15. Current implementation status

The initial P0 commit establishes:

- the root Go module and unique command entry;
- EasyAdmin as a pinned recursive submodule dependency;
- a SiteCreator factory application module;
- provider-neutral agent executor/tool contracts and an explicit registry;
- read-only factory status and registered-tool discovery API;
- architecture, data, agent, API, and roadmap documents;
- a Go-only CI workflow.

Website scanning, persistent agent sessions, a tool dispatcher, CMS CRUD, the visual editor, template rendering, visual QA, and deployment are future implementation phases. They are not represented as completed functionality.
