# SiteCreator Architecture Design Plan

Status: initial baseline created on 2026-12-22.

## 1. Purpose and measurable goals

Create an agent-driven website factory that turns an authorized reference website and business requirements into a structured blueprint, a manageable site instance, a verifiable website, and an auditable release.

The platform must make the full workflow reproducible from durable project data and repository assets. It must not depend on an individual agent session as the project memory.

Success measures:

1. An agent can discover and invoke every permitted business capability through a formal tool contract.
2. Projects, scans, analysis, blueprint, CMS content, tasks, events, QA, and releases remain inspectable after process restart.
3. A human can edit a page or theme asset and see the updated preview without npm, Node.js, a bundler, or a frontend compilation step.
4. Editor preview and public site delivery use the same rendering path.
5. A template update cannot silently mutate an existing site or published release.
6. A release can be traced to source commit, template version, content snapshot, QA report, and approval record.

## 2. Current-state evidence

- The SiteCreator repository was empty before this baseline; there was no existing application code or branch to preserve.
- EasyAdmin is a separate Go module with a public root facade, a Module contract, RuntimeDeps/ModuleFactory, and an existing no-build native ESM WebUI.
- EasyAdmin itself uses nested easyconf, easydb, and easyserver submodules; recursive initialization is therefore required.
- EasyAdmin's default operating model is a single application lifecycle with SQLite as its default database, and its code exposes a public module registration seam intended for business projects.
- The initial SiteCreator commit uses that seam instead of copying EasyAdmin kernel or infrastructure code.

## 3. Current decisions

| Decision | Current conclusion |
|---|---|
| Primary control-plane language | Go |
| Administration platform | EasyAdmin submodule at lib/easyadmin |
| Application topology | Modular monolith, one process, one composition root |
| Reusable service location | lib and its children |
| Dynamic CMS and presentation | HTML, CSS, native JavaScript ES modules, runtime templates |
| Frontend build | None; npm/Node/bundler/TypeScript transpilation are excluded |
| Agent access | Versioned tools through one dispatcher and application-service path |
| Persistence baseline | EasyAdmin SQLite single-instance baseline; PostgreSQL only after verification |
| Human gates | Blueprint approval, release approval, domain/credential/destructive actions |

## 4. Architecture outcomes

### 4.1 Layered project

- cmd/sitecreator: only composition root and process entry.
- apps: SiteCreator-specific application modules, handlers, and WebUI pages.
- lib: reusable service projects and cross-project foundations. Each reusable service is a nested Go module with its own go.mod; the root module consumes it through an explicit local replace and verifies it in the same CI workflow.
- lib/easyadmin: pinned management platform dependency.
- lib/easyadmin/lib/easyconf, easydb, easyserver: deeper foundation libraries maintained by their own repositories.
- SiteCreator code must never be imported by EasyAdmin or by a lower-level library.

### 4.2 Service responsibilities

- Agent: executor adapters, role profiles, sessions, tool registry/dispatcher, event lifecycle, context reconstruction.
- Factory: project lifecycle, reference inspection, analysis, blueprint, and workflow.
- CMS: site/page/section/content/media/navigation data and editorial lifecycle.
- Website: template registry, runtime rendering, preview, build, QA/release metadata.
- EasyAdmin: generic administration, auth, task, audit, DB, config, log, and storage foundation.

### 4.3 Dynamic editing

The CMS UI uses native browser modules and structured page/section data. Themes and runtime templates are editable source assets. In development, preview loads current source and data; no generated frontend bundle is produced. The page editor changes data and declared component settings, not arbitrary executable source obtained from an external site.

### 4.4 Agent contract

Every capability has a name, version, input schema, effect category, permission, and idempotency semantics. The dispatcher centrally checks schema, project scope, permission, idempotency, task lifecycle, and audit before a tool reaches a business service.

## 5. Data model requirements

The data model is separated into factory, agent, CMS, template, and release aggregates. Projects own references, scans, analysis, blueprints, sessions, and site instances. Sites own pages, sections, content types, content entries, navigation, media metadata, and releases. Large binary evidence is kept in file/object storage. Templates and release artifacts are immutable and versioned.

Mutable rows share created/updated actor and time fields; append-only events retain sequence and creation time. All times are UTC. SQL is explicit and parameterized. Exact DDL is introduced by the phase that implements each aggregate, not pre-created for all future functionality.

## 6. Acceptance criteria

- Dependency direction is mechanically testable and matches the architecture graph.
- The root module builds with recursively initialized EasyAdmin dependencies.
- P0 tests and CI cover tool registry validation and factory module registration/response.
- The public API contract and tool contract remain synchronized with implementation.
- No frontend build tool or package manifest is introduced.
- The design clearly distinguishes implemented P0 assets from unimplemented roadmap capabilities.
- Security constraints for untrusted references, agent tools, workspaces, and releases are preserved in subsequent phase plans.

## 7. Known boundaries

P0 is a project foundation, not a complete website generator. Website discovery, extraction, CMS persistence, live visual editor, template runtime, browser QA, agent provider adapters, deployment, and rollback remain future phases. Exact PostgreSQL support and multi-instance safety are not asserted.

## 8. Design review

The initial design favors a small number of explicit boundaries over a general plugin framework. EasyAdmin's actual module contract is used, and the first SiteCreator library contains only the provider-neutral Agent contracts needed to establish the agent-first direction. New libraries are introduced with their first real consumer, not as empty placeholders.
