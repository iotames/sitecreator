# SiteCreator — Digital Experience Engineering Platform Design Plan

Date: 2026-12-22  
Status: platform-level design authority.

## OGSM

### Objective

Build a general Agent-driven Digital Experience Engineering Platform that engineers, operates and evolves multiple kinds of digital experiences. Website generation is one capability, not the product boundary.

### Goals

1. A project can describe an experience independently from its industry, channel or eventual runtime.
2. Agents can complete governed engineering work through durable, versioned and auditable contracts.
3. Experience blueprints connect business goals, audiences, journeys, data, design, integration and quality.
4. Content, assets, runtime components and solution packs are structured and reusable.
5. Editors can save and preview changes without npm, Node, bundling, transpilation or ordinary Go process restart.
6. Every release is reproducible, quality-evaluated, attributable and reversible.
7. Jianye's B2B fabric discovery/inquiry experience is the first full-stack pilot and a source of reusable capability, not a hard-coded platform template.

### Strategies

- Keep a small domain-neutral platform core and compose domain-specific capability/solution packs.
- Separate experience kind, channel, capability, solution pack, Blueprint, instance and release.
- Use Go for the static control plane and native HTML/CSS/ESM plus runtime templates for dynamic authoring.
- Reuse EasyAdmin as the management and generic infrastructure foundation.
- Make evidence, data provenance, content integrity, quality and approval first-class state.
- Prove generality with a second materially different experience type after the Jianye pilot.

### Measures

- Every important requirement traces to a Blueprint element and acceptance case.
- Every public business claim has source, scope, status and approval state.
- Every primary journey has functional coverage and appropriate visual evidence.
- Preview and production use the same renderer and component contract.
- No frontend compilation toolchain is required.
- Each release records source, pack set, runtime, content, configuration, quality evidence, approver and rollback target.
- A second experience can reuse platform capabilities without copying Jianye-specific code/data.

## 1. Product boundary

SiteCreator supports content and brand experiences, product catalogs, commerce storefronts, customer/partner portals, knowledge/documentation, campaigns/events, communities, data experiences, workflow experiences, embedded experiences and API experiences.

It is not:
- a website-only generator;
- a generic CMS with an AI chat panel;
- a universal low-code editor for every business domain;
- an unrestricted code agent with production credentials;
- a microservice collection created before operational boundaries exist.

It is:
- an engineering control plane for digital-experience projects;
- an Agent execution and governance environment;
- a versioned Blueprint and capability composition system;
- a structured content, asset and runtime platform;
- a repeatable quality, delivery and evolution system.

## 2. Core vocabulary

- Project: durable work unit with requirements, sources, Agents, artifacts and releases.
- Experience: user/machine-facing product composed from one or more experience kinds and channels.
- Experience kind: dominant product pattern, e.g. product catalog or customer portal.
- Channel: delivery surface, e.g. web, email, embedded or API.
- Capability pack: versioned reusable capabilities and contracts.
- Solution pack: domain/use-case composition of capabilities, data schemas, workflows, components and tests.
- Blueprint: structured, reviewable engineering specification.
- Experience instance: configured instance bound to exact pack/runtime/content versions.
- Release: immutable source/pack/runtime/content/quality/approval tuple.

A product catalog is not automatically commerce. Commerce transactions, payments, inventory and orders remain separate bounded contexts.

## 3. Architecture and layering

- cmd/sitecreator is the only composition root.
- apps contains SiteCreator application modules, HTTP adapters and human UI.
- lib contains reusable Go service projects; each owns go.mod and a narrow public contract.
- lib/easyadmin is the pinned administration platform submodule; nested easyconf/easydb/easyserver remain maintained by their own repositories.
- Upper layers may depend on lower layers. Lower layers must never import apps or cmd.
- Business and infrastructure are relative layers; classify by responsibility and dependency direction.
- Do not create empty future modules. Add a lib project with its first real consumer and tests.
- Use EasyAdmin public facades and managed infrastructure instead of cloning generic facilities.

## 4. Platform domains

- Agent runtime: executors, roles, sessions, events, tools, policies, handoff.
- Discovery: multi-source inspection, captures, assets, evidence and findings.
- Experience design: Blueprint, audiences, journeys, IA, design system, acceptance.
- Content: schemas, entries, revisions, taxonomy, localization and editorial workflow.
- Assets: metadata, binary store, renditions, rights and provenance.
- Runtime: routes, components, sections, themes, preview and delivery rendering.
- Integration: connectors, connections, mappings, sync, webhooks.
- Quality: functional, visual, accessibility, performance, SEO, data and security evaluation.
- Delivery: build, release, approval, deploy, observe and rollback.
- Solution packs: domain-specific data models and workflows.

Peer services communicate via explicit interfaces/events, never by importing one another's repository implementations.

## 5. Agent-first lifecycle

Requirement/source -> Project -> Discovery/evidence -> Blueprint -> Pack composition -> Implementation -> Quality evaluation -> Release candidate -> Approval -> Deploy -> Observe/evolve.

Human UI, HTTP, MCP and event adapters call the same application services. Durable events and tasks—not provider conversation memory—are the authoritative work history. Project Lead is a project-level coordination role, not a globally privileged master-agent architecture.

## 6. Dynamic CMS/runtime

- Go owns API, authorization, validation, task/orchestration, data access and server-rendering.
- HTML/CSS/native ESM are directly editable runtime assets.
- Go html/template supplies SEO-critical server rendering with contextual escaping.
- Development source and content changes invalidate appropriate caches and are visible on preview without frontend compilation or Go restart.
- Preview, QA and public production use the same renderer and component versions.
- Production reads immutable release snapshots, never mutable Agent workspaces.
- Structured editing is the default; trusted source editing is privileged and untrusted reference code is never executed.

## 7. Data and security

Persistent design covers organization/workspace/project, source/evidence, experience/Blueprint, packs, content/assets, Agent execution, integrations, runtime/quality/release. Exact DDL is introduced by phase with indexes, constraints, migrations and tests.

Reference inputs are untrusted. Enforce SSRF controls, DNS/redirect revalidation, workspace isolation, output escaping, policy/permissions, credential boundaries and immutable release provenance. Public content and product claims retain source, scope, unit, verification status and approval.

## 8. Jianye pilot

Primary kind: product_catalog. Composed capabilities: brand_experience, content_site and workflow_experience.

Pilot scope:
- fabric collections/products and structured specifications;
- garment application guides;
- company/supply-chain and evidence-backed claims;
- editorial/education content;
- contact, swatch and sourcing inquiry workflow.

No cart, checkout, payment, order, inventory reservation or ERP is assumed until confirmed. Product measurements must preserve value, unit, measurement basis, scope, verification status and evidence. Original images, logos, text and certificates require usage rights.

## 9. Phase roadmap

P0 foundation and generalized experience model; P1 Agent runtime; P2 multi-source discovery/evidence; P3 Blueprint/design system; P4 content/assets/workflows; P5 dynamic runtime/editor; P6 integrations/quality/release; P7 solution packs and second-kind generalization proof.

Each phase has paired design/implementation plans and independently verifiable STEP files. TODO.md is the live execution index.

## 10. Acceptance and known boundaries

The architecture baseline is accepted only when:
- product kinds and channels are independent;
- capability/solution pack model is explicit;
- imports obey one-way dependencies;
- data ownership and source-of-truth are unambiguous;
- Agent policy/task/audit path is centralized;
- no-build runtime and same-renderer preview/production contract is explicit;
- Jianye evidence, Blueprint and unresolved claims are recorded;
- implemented P0 is clearly distinguished from planned P1-P7.

The initial Jianye audit is not a complete crawl. Business owner confirmation, exact product specs, conversion targets, certificate evidence, rights, mobile interaction capture and production authorization remain open inputs.
