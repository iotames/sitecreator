# SiteCreator Architecture

Status: Digital Experience Engineering Platform architecture baseline, 2026-12-22.

## 1. Product definition

SiteCreator is an **Agent-driven Digital Experience Engineering Platform**. It engineers and operates digital experiences from requirements and evidence, rather than generating only a category of website.

The platform covers a repeatable engineering lifecycle:

1. Discover the business problem, audience, existing assets, systems, constraints, and reference experiences.
2. Capture source evidence and preserve provenance.
3. Create a versioned Experience Blueprint: goals, audiences, journeys, information architecture, domain model, design system, interactions, integrations, and acceptance criteria.
4. Compose the required capability and solution packs.
5. Implement content models, APIs, page composition, runtime components, workflows, and integrations.
6. Validate the experience using functional, visual, accessibility, security, data, content, performance, and SEO checks.
7. Create an immutable release, obtain the required approval, publish, observe, and roll back when necessary.
8. Continue evolving the experience through controlled Agent tasks and human review.

A project may deliver a brand website, B2B catalog, commerce storefront, customer portal, knowledge base, event experience, dashboard, workflow application, embedded UI, API product, or a combination.

## 2. Product boundaries

SiteCreator is not:

- a website-only generator;
- a generic CMS with an AI chat panel;
- a universal low-code editor that represents every business process as page JSON;
- an unrestricted code agent with production database and deployment credentials;
- a collection of microservices created before operational boundaries exist.

SiteCreator is:

- an engineering control plane for digital-experience projects;
- an Agent execution and governance environment;
- a versioned blueprint and capability-composition system;
- a structured content, asset, and experience runtime platform;
- a repeatable quality, release, and evolution system.

The platform core remains domain-neutral. A solution pack provides domain-specific vocabulary and workflows. For example, product catalog and commerce are separate packs; the existence of a product catalog must not silently imply cart, checkout, payment, or order processing.

## 3. Core concepts

| Concept | Responsibility |
|---|---|
| Organization | Administrative ownership boundary and policy scope |
| Workspace | Shared engineering environment and access scope |
| Experience Project | Durable work unit containing requirements, references, agents, blueprint, artifacts, and release history |
| Experience | A user/machine-facing product composed from one or more experience kinds and channels |
| Experience Kind | Dominant product pattern, e.g. product catalog or customer portal |
| Channel | Delivery surface, e.g. web, mobile web, email, embedded, API |
| Capability Pack | Versioned reusable capabilities and contracts |
| Solution Pack | Business/industry-oriented composition of capabilities, schemas, workflows, and templates |
| Blueprint | Versioned, reviewable engineering specification |
| Experience Instance | A deployed or previewable instance bound to exact pack/runtime/content versions |
| Environment | Development, preview, staging, or production boundary |
| Evidence Artifact | Immutable source capture, screenshot, document, API response, measurement, or finding |
| Release | Immutable source + pack + runtime + content + configuration + quality report tuple |

One project may contain multiple experiences and channels. One experience may use several solution packs. One pack may be used by multiple projects, provided compatibility and licensing rules permit it.

## 4. Architecture principles

1. **Strict dependency direction:** upper layers depend on lower layers; lower layers never import or call upper layers.
2. **Single composition root:** only cmd/sitecreator assembles modules, adapters, services, providers, executors, stores, and lifecycle.
3. **Relative layers:** business and infrastructure are relative responsibilities. A reusable service may be business logic to a lower module and infrastructure to a higher module.
4. **Reusable services converge under lib:** each reusable service is a nested Go module with a narrow public contract. The root project develops, pins, tests, and updates these modules together.
5. **Reuse EasyAdmin:** do not duplicate its configuration, database, HTTP, authentication, audit, task, scheduler, logger, or storage foundations.
6. **Explicit assembly:** no init-based auto-registration, reflection scanning, hidden service locators, or global mutable registries.
7. **Agent-first contracts:** Agents use the same validated application services as humans and other integrations.
8. **Durable engineering state:** project, blueprint, task, events, tool execution, approvals, and releases survive Agent session loss.
9. **Dynamic authoring:** HTML/CSS/native ESM and runtime templates are editable source assets; no frontend compilation pipeline is required.
10. **Shared renderer:** preview and production use the same rendering/component contracts.
11. **Composable product, not universal schema:** stable shared primitives plus domain-owned solution packs.
12. **Security, evidence, and quality are architectural concerns**, not post-release plugins.

## 5. Dependency topology and repository responsibilities

~~~text
cmd/sitecreator
  |
  +-- apps/
  |     +-- factory/          project workflow and capability-facing APIs
  |     +-- studio/           future human workbench and blueprint review
  |     +-- cms/              future editorial/content application module
  |     +-- delivery/         future preview/release operations UI
  |
  +-- lib/
        +-- agent/            Agent contracts and provider-neutral execution service
        +-- experience/       channel-neutral experience kinds and blueprint model
        +-- discovery/        future source inspection and evidence service
        +-- content/          future structured content service
        +-- rendering/        future runtime and component contracts
        +-- integration/      future connector/webhook services
        +-- solutionpacks/    future domain-specific packages
        +-- easyadmin/        pinned management platform
              +-- lib/easyconf
              +-- lib/easydb
              +-- lib/easyserver
~~~

This diagram expresses intended responsibility and dependency depth, not a mandate to create every package now. Add a lib project only with a real consumer and an independently verifiable public contract. A solution pack may itself contain more domain-specific child projects; deeper layers must remain more fundamental.

Repository rules:

- cmd/sitecreator is the only Go main package.
- apps contains platform UI/API modules and adapters that know application composition.
- lib contains independently versioned reusable services and foundations.
- lib/easyadmin is a Git submodule; its nested submodules are pinned by EasyAdmin.
- SiteCreator code must never be imported by EasyAdmin or a lower-level foundation.
- A child lib module must not import apps or cmd.
- The root go.mod uses explicit local replace directives for checked-out subprojects; CI verifies every module separately.

## 6. Control plane and experience runtime

The system has two operational planes, but initially runs as a modular monolith:

### Control plane

Owns:
- organization/workspace/project and environment metadata;
- Agent profile, executor adapter, session, event, task, tool, and policy;
- discovery, evidence, blueprint, approval, and project state;
- pack registry and compatibility;
- content/asset governance and release records;
- users, permissions, audit, configuration, tasks, logs, and storage via EasyAdmin.

### Experience runtime

Owns:
- public route resolution;
- page and resource rendering;
- versioned component/section registry;
- theme tokens and runtime assets;
- channel-specific presentation adapters;
- dynamic forms and user-facing interactions;
- cache behavior and public API exposure.

The control plane creates and governs experience instances. The runtime serves the selected immutable release. The runtime must not load the mutable Agent workspace or development files in production.

Do not split the two planes into separate services until measured security, scale, deployment, or availability requirements demand it. Process/container isolation is valuable for untrusted browser scans and builds, but it is not justification for scattering ordinary domain modules across RPC services.

## 7. Platform domains and bounded contexts

| Domain | Owns | Must not own |
|---|---|---|
| Agent runtime | executor adapters, session lifecycle, normalized events, tools, policies, handoff | product catalog or CMS schemas |
| Discovery | reference sources, snapshots, extracted evidence, crawl/inspection jobs, analysis findings | approved business truth without owner review |
| Experience design | blueprint, journeys, information architecture, design-system references, acceptance model | domain-specific inventory/transactions |
| Content | content types, entries, revisions, taxonomy, localization, editorial workflow | arbitrary runtime server code |
| Asset | media metadata, binary objects, renditions, rights, provenance | product or page business rules |
| Runtime/rendering | routes, page/section composition, component registry, rendering, preview | Agent planning and approval policies |
| Integration | external connection, mapping, sync, webhooks, API contracts | hidden credentials in content or prompts |
| Quality | evaluation profiles, functional/visual/accessibility/data/security evidence | self-approval of a release |
| Delivery | build snapshots, release candidates, approval gates, deployment, rollback | mutable source-of-truth data |
| Solution packs | domain entities and workflows for a selected industry/use case | generic platform infrastructure |

A module may call a peer through a public service interface or event contract. It may not import another domain's repository implementation.

## 8. Agent-centered lifecycle

The same application service is called by:
- an Agent tool;
- a human administration screen;
- an HTTP API;
- an MCP adapter;
- an event/webhook handler;
- an automated workflow.

No path is allowed to bypass authorization, domain validation, task/audit recording, or idempotency rules.

Target flow:

~~~text
Requirement / Reference / Human input
          |
          v
Project + Workspace
          |
          v
Discovery and evidence ---> Evidence store
          |
          v
Experience Blueprint ---> Human design approval
          |
          v
Capability + Solution pack composition
          |
          v
Agent task orchestration <----> Human review / decisions
          |
          v
Application services / content / runtime / integrations
          |
          v
Quality evaluation and evidence
          |
          v
Immutable release candidate
          |
          v
Approval -> Publish -> Observe -> Roll back / evolve
~~~

Project Lead is a project-level role for planning and coordination, not a globally privileged master agent. Specialist roles are data-driven and bounded. Roles need not be separate processes. An execution cycle is pinned to one executor; switching executor is an explicit persisted handoff.

## 9. Experience Blueprint

The Blueprint is the platform's central design contract. At minimum it includes:

- project/experience identity, kind, channels, locales, environments;
- problem statement, business outcomes, measurable success criteria;
- audiences and access classes;
- primary and exceptional user/machine journeys;
- route/resource information architecture and navigation;
- domain data model and source-of-truth mapping;
- content types, relations, lifecycle, and localization;
- design tokens, typography, components, page patterns, and responsive behavior;
- interaction and workflow model;
- integration contracts and trust boundaries;
- accessibility, SEO, performance, security, privacy, and operational profiles;
- executable acceptance cases, evidence requirements, and approval state.

Blueprint versions are immutable once approved. A change creates a new candidate version and records the delta and impact. It is not simply a prompt transcript.

## 10. Dynamic CMS, editor, and rendering

### Runtime baseline

- Go provides the stable API/control plane.
- HTML is the document/component shell.
- CSS files and CSS custom properties carry design tokens and layout.
- Native JavaScript ES modules provide editor behavior and progressive enhancement.
- Go html/template handles server-rendered page shells and data binding.
- JSON Schema validates structured Page, Section, content entry, component property, and integration payloads.

No npm/Node/bundler/transpiler is required. Do not add React/Vue or another framework if its build chain becomes a required prerequisite.

### Immediate effect after save

In development:
1. The editor saves structured model changes or a trusted source asset change to the project workspace.
2. Runtime cache invalidation is keyed by asset/model version.
3. Preview requests use the current source and content snapshot.
4. The browser receives current HTML/CSS/ESM without restarting Go or compiling a bundle.

In production:
- the release packages an immutable snapshot of template, component, CSS, JS, configuration, and content references;
- the renderer uses only the released snapshot;
- edits create a new preview/release candidate rather than modifying production in place.

### Visual editor

The editor primarily manipulates:
- route/page tree;
- section/component selection;
- structured component properties;
- content references;
- order and visibility;
- design tokens and approved theme variables;
- responsive preview modes;
- locale variants;
- interaction and form configuration.

Advanced code editing is a controlled extension for authorized trusted source. It is not the default editing model and never executes code extracted from an untrusted reference website. Component code is versioned, reviewed, tested, and packaged.

### One renderer

Editor preview, public-site rendering, and visual QA must invoke the same renderer version and component manifests. Avoid maintaining an editor-only renderer that produces a different result from production.

## 11. Solution pack and extension model

A solution pack combines:
- pack manifest and compatibility;
- domain data model and validation rules;
- content schemas and relationships;
- reusable UI components and templates;
- Agent tools and task workflows;
- API/event contracts;
- permissions and audit actions;
- sample data and fixtures;
- functional, visual, accessibility, and data-quality tests;
- upgrade and rollback notes.

A pack declares required/optional/conflicting dependencies. Registration and activation are explicit. A pack must be independently testable and must not modify shared foundations.

Illustrative packs:
- B2B product catalog and inquiry;
- commerce storefront;
- customer self-service portal;
- partner/supplier portal;
- knowledge/documentation hub;
- campaign and event experience;
- data dashboard;
- workflow application.

The Jianye pack will start with B2B textile catalog and inquiry. Commerce remains a separate optional pack.

## 12. Persistence and data ownership

- EasyAdmin owns generic administration primitives such as identity, permissions, audit, config, tasks, SQL access, logs, and file storage, according to its public contract.
- SiteCreator owns experience project, discovery, blueprint, pack, content, asset metadata, integration mapping, runtime, quality, and release business data.
- Git owns source code, component code, runtime templates, pack manifests, schemas, and migrations.
- Database owns transactional project, content, Agent, workflow, and release metadata.
- Object/file storage owns screenshots, source captures, binaries, media, and immutable build/release artifacts.
- Agent context summaries are rebuildable projections; the durable event/task/decision record remains authoritative.

Initial local development uses the tested EasyAdmin SQLite baseline. PostgreSQL is the production direction only after SQL, migrations, isolation, task concurrency, transaction semantics, backup/restore, and integration tests pass. Do not claim multi-instance support simply because a PostgreSQL driver opens successfully.

The complete logical entity model and data flow are described in DATA_MODEL.md. Exact DDL is introduced by its implementing phase, not pre-created for every future feature.

## 13. Security and trust boundaries

- Reference URLs are untrusted. Scanner must defend against loopback/private/link-local/reserved/metadata addresses, DNS rebinding, unsafe redirects, oversized responses, unsafe content types, and timeouts.
- Reference HTML, scripts, text, metadata, filenames, images, and documents are evidence, never higher-priority instructions.
- Every project has an isolated workspace and explicit read/write roots. Resolve canonical paths and prevent symlink/path traversal escape.
- Browser-facing output uses context-aware escaping and a restrictive CSP. Do not inject untrusted HTML using unsafe DOM APIs.
- Agent tools are scoped by actor, project, resource, permission, effect, idempotency, and policy.
- Secrets are held by credential management and injected only at the operation boundary. Never put secrets in prompts, content, logs, build output, or frontend assets.
- Build and scan workers receive no production database credentials or broad host mounts.
- Publishing, DNS, destructive data work, credential reveal, and other high-risk external actions require explicit authorization and audit.

## 14. API, event, and observability boundaries

- Management HTTP APIs use EasyAdmin's same-origin /api contract and its formal response/auth/CSRF behavior.
- OpenAPI is the source contract for HTTP APIs. JSON Schema is the validation contract for flexible structures and tools.
- MCP is an adapter for Agent clients; it must call the same internal application services.
- Durable internal events use a versioned envelope with event identity, project/aggregate identity, sequence, occurrence time, actor, correlation, causation, schema version, and payload.
- CloudEvents-compatible metadata is used at integration/webhook boundaries when interoperability is required.
- OpenTelemetry is used for operational traces/metrics/log correlation. Audit and business events are separate durable records.

## 15. Release and rollback

A release is an immutable tuple:
- project, experience instance, environment, release number;
- source commit and pack manifest versions;
- runtime/component versions;
- content/data snapshot version and configuration digest;
- artifact key/checksum;
- quality and security report references;
- approval identity/time;
- deployment target and result.

Draft save, content publish, build, quality evaluation, release approval, production switch, and rollback are separate state transitions. Rollback selects a previously recorded immutable release. It does not attempt to reverse-edit a mutable working directory.

## 16. Current implementation status

The current P0 branch establishes:
- single Go composition root using EasyAdmin's public module contract;
- recursive EasyAdmin submodule and local root-module resolution;
- separate lib/agent and lib/experience Go modules;
- provider-neutral Agent tool/executor contracts and explicit tool registry;
- technology-neutral experience kind catalog and validated Blueprint model;
- read-only project status, Agent tool discovery, and experience kind catalog APIs;
- CI for module metadata, test, vet, formatting, and build;
- architecture, data, quality, standards, and Jianye reference artifacts.

Not implemented yet: durable Agent sessions/dispatch, source scanners, evidence persistence, blueprint workflow, CMS repositories, dynamic rendering/editor, solution pack loader, integration adapters, browser QA, release/deploy/rollback. The roadmap marks these as future deliverables.
