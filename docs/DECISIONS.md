# Architecture Decisions

Current accepted decisions only. A superseded decision is removed from this current register and replaced with a new entry. Alternatives and reasoning remain in the corresponding design plan.

| ID | Decision | Reason and boundary | Status |
|---|---|---|---|
| D1 | SiteCreator is a general Agent-driven Digital Experience Engineering Platform. | Experience kinds include websites, catalogs, portals, knowledge, workflow, data, embedded and API experiences. Website generation is one solution profile. | Current |
| D2 | The platform core is domain-neutral; industry/business behavior lives in solution packs. | Avoid a closed corporate-site CMS and avoid a universal meta-model for all domain logic. | Current |
| D3 | The root application is a Go modular monolith with one composition root. | One process keeps lifecycle, failures, testing and debugging transparent until a measured isolation/scale need appears. | Current |
| D4 | cmd/sitecreator is the only composition root. | All modules, adapters, providers, executors, services and stores are assembled explicitly here. | Current |
| D5 | EasyAdmin is a Git submodule at lib/easyadmin pinned to ee04335fd9ad7673bcc237fb42617c9942071501. | This immutable merge includes PR #4 context-aware DB/task hooks and PR #5 per-submission mutex keys. Both PR-head Go CI runs passed; the parent must still validate the pinned dependency together with SiteCreator on its exact HEAD. Never follow a moving branch. | Current |
| D6 | Reusable services under lib are nested Go modules. | Each service owns a public contract and can be reused independently; the root module pins and tests local subprojects together. | Current |
| D7 | Go owns the static control plane; browser presentation uses native HTML/CSS/ESM and runtime Go templates. | CMS and visual edits take effect without npm, Node, bundling, transpilation, binary rebuild, or normal process restart. | Current |
| D8 | Editor preview and production share one versioned renderer. | Avoid divergent render implementations and preview/publish inconsistency. | Current |
| D9 | Agent tools, HTTP APIs, MCP, and event integrations call the same application services. | Prevent a weaker Agent-only path from bypassing business validation and policy. | Current |
| D10 | Agent identity, context, task state, events, decisions and audit are platform-owned durable data. | Provider sessions are replaceable execution details, not the project source of truth. | Current |
| D11 | Experience kinds and channels are separate concepts. | A product catalog may serve web and API; a portal may serve web and mobile. Avoid kind/channel coupling. | Current |
| D12 | CMS is structured content infrastructure, not the owner of every business transaction. | Commerce orders, payments, customer cases, inventory, and other domains remain separate bounded contexts or connected systems. | Current |
| D13 | Initial persistence follows the verified EasyAdmin SQLite baseline; PostgreSQL is a production target after verification. | No untested multi-instance or database guarantees. | Current |
| D14 | Public claims and source data retain provenance, scope, units, review state, and approval. | An Agent must not silently turn inferred/unconfirmed content into published truth. | Current |
| D15 | High-risk actions require explicit policy and human authorization. | Autonomous task continuation does not imply authority to publish, change domains, disclose credentials, or destroy data. | Current |
