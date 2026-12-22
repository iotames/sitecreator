# SiteCreator

> **Agent-driven Digital Experience Engineering Platform** — a platform for engineering, operating, and evolving digital experiences through autonomous agents and governed human collaboration.

SiteCreator is not a website-only generator and is not a universal low-code editor. It provides a reusable engineering system for discovering, modeling, building, operating, and improving digital experiences. A website is one delivery form; product catalogs, customer portals, knowledge systems, campaign experiences, workflow applications, data experiences, and multi-channel services are other forms.

## Product model

- **Platform core:** project/workspace management, Agent execution, evidence and discovery, experience blueprints, content and assets, runtime delivery, integrations, quality gates, release and operations.
- **Experience kinds:** content sites, brand experiences, product catalogs, commerce storefronts, customer/partner portals, knowledge bases, documentation, campaigns, events, communities, data and workflow experiences, embedded experiences, and API experiences.
- **Capability packs:** reusable abilities such as structured content, catalog, search, forms, identity, localization, workflow, personalization, analytics, and integration.
- **Solution packs:** governed combinations of capabilities, templates, domain models, and workflows for a use case or industry. A solution pack is not a fork of the platform.

The first full-stack pilot is Jianye Textile's B2B fabric discovery and inquiry experience. It exercises a brand/content site, structured product catalog, garment-application guides, supplier information, editorial content, and swatch/inquiry workflows. It does not assume checkout or order management because those flows were not observed in the public reference.

## Runtime and technology baseline

- **Go** owns the statically compiled control plane, business services, APIs, task coordination, Agent orchestration, data access, security, and release control.
- **HTML, CSS, and native JavaScript ES modules** are the dynamic presentation and authoring layer. They run in the browser without npm, Node.js, bundlers, transpilers, or generated frontend bundles.
- **Go html/template** renders server-side pages and SEO-critical content. Template source is loaded at runtime. Development preview can reload changed files without rebuilding or restarting the Go process.
- **Structured content and Blueprint definitions** use versioned JSON contracts validated with JSON Schema at the boundary.
- **EasyAdmin** is pinned at lib/easyadmin as a recursive Git submodule. Its own nested foundations remain managed by their own repositories.

The visual editor changes structured page, section, content, and theme data. It does not turn arbitrary reference-site source into trusted executable code. Preview and published runtime use the same renderer and component contracts.

## Quick start

Clone recursively so EasyAdmin and its nested libraries are present:

~~~bash
git clone --recurse-submodules https://github.com/iotames/sitecreator.git
cd sitecreator
go run ./cmd/sitecreator
~~~

Default management address is inherited from EasyAdmin: http://127.0.0.1:19527.

Initial read-only endpoints:
- GET /api/sitecreator/factory/status
- GET /api/sitecreator/agent/tools
- GET /api/sitecreator/agent/executors
- GET /api/sitecreator/experience/kinds

The current branch establishes the project foundation and technology-neutral experience model. It does not yet claim to implement the full Agent runtime, source scanner, CMS, visual editor, website runtime, or release system.

## Verification

~~~bash
make submodules
make ci
~~~

The same `make ci` command is used by GitHub Actions. It validates recursive submodule pins, formatting, Go module metadata and checksums, tests, race detector, vet, build, and patch whitespace. The independent lint job runs golangci-lint across every first-party Go module.

No frontend toolchain is required. Reusable Go services under lib/ are nested Go modules and are tested independently as part of the parent repository workflow.

## Engineering documentation

- [Product and architecture](docs/ARCHITECTURE.md)
- [Experience capability model](docs/EXPERIENCE_CAPABILITY_MODEL.md)
- [Data model](docs/DATA_MODEL.md)
- [Agent engineering](docs/AGENT_ENGINEERING.md)
- [API contracts](docs/API.md)
- [Standards baseline](docs/STANDARDS.md)
- [Quality model](docs/QUALITY_MODEL.md)
- [Roadmap](docs/ROADMAP.md)
- [CI/CD engineering contract](docs/CI_CD.md)
- [Jianye reference audit](docs/case-studies/jianye-textiles/REFERENCE_AUDIT.md)
- [Engineering rules for Agents](AGENTS.md)
- [Phase plans and execution status](docs/plan/README.md)
