# Architecture Decisions

Current decisions only. If a decision changes, update or remove the old current entry and record the replacement with its reason. Implementation details belong in code and phase plans, not in this register.

| ID | Decision | Reason / boundary | Status |
|---|---|---|---|
| D1 | The root application is a Go modular monolith. | One process and one composition root keep lifecycle and debugging transparent. Do not split into services before measured isolation or scale requirements. | Current |
| D2 | cmd/sitecreator is the only composition root. | It explicitly assembles EasyAdmin and SiteCreator modules. No implicit package registration or second startup path. | Current |
| D3 | EasyAdmin is a Git submodule at lib/easyadmin, pinned to b78ce3788de195d3c013018ab7ee496049ba867c. | Reuse the actual public facade and module contract; keep EasyAdmin's own release and history independent. Nested submodules are initialized recursively. | Current |
| D4 | Go owns the statically compiled control plane. | Application lifecycle, API, tasks, agent orchestration, data access, audit, security, and release control remain in Go. | Current |
| D5 | CMS and website presentation use HTML/CSS/native JavaScript ES modules with runtime-loaded templates. | Source files are directly executable/editable; no npm, Node, TypeScript transpilation, or bundler is required. Go html/template provides safe server rendering where SEO requires it. | Current |
| D6 | The editor and public site share one page/section renderer. | Preview fidelity must not depend on a separate renderer or a build-only frontend representation. | Current |
| D7 | SiteCreator capabilities are exposed through versioned Agent tool contracts. | Agents may only use declared capabilities; authorization, idempotency, task state, and audit are enforced centrally. | Current |
| D8 | Agent identity, session state, context, events, and decisions are platform-owned durable data. | A provider session identifier is not a durable source of truth and must not prevent executor replacement. | Current |
| D9 | Initial deployment is single-instance with EasyAdmin's SQLite baseline. | It matches the current verified admin baseline and minimizes setup cost. PostgreSQL support requires a complete integration and concurrency test matrix before being declared production-ready. | Current |
| D10 | Project workspaces, templates, CMS data, and release artifacts have separate authorities. | Git owns source and schemas; CMS storage owns content state; task/audit storage owns execution history; object storage owns binary evidence and immutable artifacts. | Current |
| D11 | Publishing and other high-risk operations have explicit human authorization. | Autonomous implementation must not imply authority to change domains, disclose credentials, or publish externally. | Current |\n| D12 | Reusable services under lib are nested Go subprojects. | Each reusable service owns its module boundary and contract; the root module pins it through a local replace and verifies it as part of the parent repository workflow. This keeps cross-project code reusable while allowing coordinated co-development. | Current |

## Considered but not selected

### Frontend language and build system

- Native JavaScript ES modules: selected because browsers execute them directly and EasyAdmin already follows a zero-build ESM approach.
- PHP as a separate server runtime: not selected for the initial architecture because it introduces a second server lifecycle and duplicates the rendering/application boundary without being necessary to meet the no-build requirement.
- Vue/React with npm and a bundler: not selected because a compile/bundle toolchain would become a required part of editing and delivery.

### Process topology

A microservice topology is deferred. The current system is a modular monolith; process isolation may later be applied specifically to untrusted browser automation or builds, where a security boundary is valuable. It is not a reason to split ordinary domain modules into network services.
