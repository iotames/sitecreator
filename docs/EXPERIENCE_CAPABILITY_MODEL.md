# Experience Capability Model

## 1. Core vocabulary

| Term | Meaning | Not to be confused with |
|---|---|---|
| Digital experience | A coherent set of user or machine journeys delivered through one or more channels | A page, a theme, or a CMS record |
| Experience kind | The dominant product pattern, such as a product catalog or customer portal | A feature list |
| Channel | A delivery surface such as web, email, API, kiosk, or embedded UI | A device breakpoint |
| Capability | A reusable ability such as search, content, forms, identity, or localization | A fully formed solution |
| Capability pack | A versioned, installable set of related capabilities and contracts | A website template |
| Solution pack | A governed combination of capabilities, domain models, experience patterns, workflows, and templates for a use case or industry | A platform fork |
| Blueprint | A versioned engineering specification describing what will be built and how success is assessed | An unstructured prompt |
| Experience instance | A configured, deployable instance of a blueprint and its compatible solution/runtime packages | A project workspace |
| Runtime | The delivery engine that renders and serves the published experience | The Agent factory/control plane |

## 2. Experience kinds

The core catalog is intentionally broad but finite. It describes the dominant pattern, not the complete implementation.

| Kind | Example | Common capability combinations |
|---|---|---|
| content_site | Editorial / information website | Content, search, localization, navigation |
| brand_experience | Brand storytelling and customer engagement | Content, media, campaign, analytics |
| product_catalog | B2B product catalog without checkout | Catalog, filters, comparison, inquiry, media |
| commerce_storefront | Transactional commerce | Catalog, cart, pricing, inventory, payment, order |
| customer_portal | Authenticated customer self-service | Identity, account, content, workflow, support |
| partner_portal | Supplier, distributor, and channel workspace | Identity, catalog, pricing, documents, workflow |
| knowledge_base | Searchable support and operational knowledge | Content, search, taxonomy, feedback |
| documentation | Product / developer documentation | Versioned content, search, API reference, localization |
| campaign | Time-bound lead / conversion campaign | Landing pages, forms, consent, analytics |
| event_experience | Event discovery and registration | Event data, schedule, registration, notification |
| community | Member and discussion experience | Identity, profiles, moderation, content, notifications |
| data_experience | Dashboard and decision-support interface | Data connectors, visualization, authorization |
| workflow_experience | Forms, cases, approvals, and self-service flows | Forms, workflow, files, notifications, audit |
| embedded_experience | Experience embedded in a host application | Embed contract, isolated presentation, host integration |
| api_experience | Developer-facing APIs, portals, and machine-consumable service interfaces | API contract, identity, rate policy, developer documentation |

The kinds may be combined within one project. Jianye is primarily a product_catalog experience with brand_experience, content_site, and workflow_experience capabilities.

## 3. Channels

Canonical channel vocabulary:

- web
- mobile_web
- native_mobile
- email
- messaging
- kiosk
- embedded
- api

Responsive layout is a presentation behavior within a channel, not a separate channel. A project can add channel adapters when the business case requires them.

## 4. Capability domains

| Domain | Reusable capability family | Primary owner |
|---|---|---|
| Identity and access | Account, authentication, authorization, organization membership, consent | Platform / solution pack |
| Content | Types, entries, revisions, localization, editorial workflow, scheduled publication | Content service |
| Assets | Upload, metadata, derivatives, licensing, provenance, rendition | Asset service |
| Experience composition | Routes, page models, sections, component registry, theme tokens | Experience service / runtime |
| Discovery | Search, filtering, taxonomy, navigation, recommendations | Domain service / solution pack |
| Forms and workflows | Form schema, submission, state machine, approvals, notification | Workflow service |
| Product and catalog | Products, variants, attributes, classifications, availability claims | Catalog solution pack |
| Commerce | Cart, checkout, price, tax, payment, order, refund | Commerce solution pack |
| Integration | API connectors, webhooks, import/export, mapping, sync runs | Integration service |
| Personalization | Audience rules, contextual content, experiments | Optional capability pack |
| Analytics | Events, funnels, conversions, dashboards, telemetry | Analytics service |
| Governance | Permissions, audit, approvals, retention, policy evaluation | Platform |
| Delivery | Preview, build, release, deploy, rollback, CDN/storage adapters | Delivery service |

Not every experience uses every capability. Packs declare required, optional, and incompatible dependencies. The platform does not install dormant features by default.

## 5. Blueprint minimum

An Experience Blueprint has a schema version and contains:

1. Identity: project, experience key, name, kind, channels, target environments.
2. Purpose: problem statement, business outcomes, success metrics, constraints.
3. Audiences: audience segments, needs, access classes, locales.
4. Journeys: actor, trigger, steps, decisions, success outcome, failure paths.
5. Information architecture: routes, resource types, navigation, search surfaces.
6. Domain model: content types, entities, relations, ownership, source-of-truth.
7. Design system: tokens, typography, breakpoints, components, interaction behavior.
8. Integrations: external systems, API/webhook contracts, trust and failure behavior.
9. Quality profile: accessibility, performance, security, privacy, SEO, localization.
10. Acceptance model: test cases, evidence, thresholds, approvers.

A blueprint is reviewable and diffable. It is not an opaque model-generated JSON blob. References to domain schemas and components are versioned.

## 6. Capability pack contract

A pack manifest includes:

- pack key, version, owner, description, license;
- supported experience kinds and channels;
- runtime/API compatibility range;
- required and optional pack dependencies;
- declared services, tools, events, routes, and permissions;
- data schema and migration versions;
- UI assets and runtime component manifests;
- security capabilities and required secrets;
- test fixtures, acceptance suites, and upgrade/rollback notes.

Pack registration is explicit at the composition root or project instance. No package scanning or arbitrary script discovery.

## 7. Jianye solution profile

The first pilot is a B2B textile discovery and inquiry solution, composed from:

- product_catalog
- brand_experience
- content_site
- workflow_experience (inquiry and swatch request)
- content and asset management
- catalog taxonomy, product specification records, garment-application guides
- lead-capture form, contact methods, and manual sales follow-up

It intentionally excludes cart, checkout, payment, tax, inventory reservation, order fulfillment, and ERP unless a real requirement is confirmed. These would be a separately bounded commerce/operations integration, not a hidden extension of the CMS.
