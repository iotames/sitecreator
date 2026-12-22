# API Contract

The SiteCreator API is the machine-facing boundary shared by human UI, Agent tools, MCP adapters, automation, and external clients. A second API implementation for Agents is prohibited.

## 1. Base rules

- Use EasyAdmin's same-origin /api/ routing, authentication, CSRF, request ID, permission, and response semantics.
- OpenAPI 3.2.1 is the source-controlled HTTP description. JSON Schema 2020-12 is used for nested contracts and validation.
- API evolution is additive by default. Breaking changes require an explicit contract migration and deprecation period.
- Every read/write is project/organization/environment scoped. UI visibility is not authorization.
- Long-running work returns a durable task reference; it does not hold an HTTP request open for minutes.
- Use stable resource keys in public contracts. Do not expose internal DB IDs as authorization tokens.

## 2. Implemented P0 endpoints

| Method | Path | Purpose | State |
|---|---|---|---|
| GET | /api/sitecreator/factory/status | Platform module readiness and catalog count | Implemented |
| GET | /api/sitecreator/agent/tools | Sorted registered Agent tool definitions | Implemented; registry starts empty |
| GET | /api/sitecreator/experience/kinds | Technology-neutral experience-kind catalog | Implemented |

These are read-only foundation endpoints, not proof that the corresponding runtime, tools, or experience types are fully implemented.

## 3. Planned API groups

| Domain | Representative group | Scope |
|---|---|---|
| Project | /api/sitecreator/projects | Organizations/workspaces/projects, state, workspaces |
| Sources | /api/sitecreator/projects/{project}/sources | Reference URLs, repositories, documents, API descriptions, uploaded source |
| Discovery | /api/sitecreator/projects/{project}/inspections | Scan tasks, snapshots, graph, findings, evidence |
| Blueprint | /api/sitecreator/experiences/{experience}/blueprints | Candidate/version/diff/review/approval |
| Packs | /api/sitecreator/packs | Pack discovery, compatibility, project binding, migrations |
| Content | /api/sitecreator/experiences/{experience}/content | Content types, entries, revisions, taxonomy, localization |
| Assets | /api/sitecreator/projects/{project}/assets | Upload, metadata, renditions, rights, provenance |
| Runtime | /api/sitecreator/experiences/{experience}/preview | Preview sessions, route/component validation, render diagnostics |
| Integration | /api/sitecreator/projects/{project}/connections | Connectors, mapping, test, sync, webhooks |
| Quality | /api/sitecreator/experiences/{experience}/quality | Test profiles, execution, reports, evidence |
| Delivery | /api/sitecreator/experiences/{experience}/releases | Build, candidate, approval, deploy, rollback |
| Agent | /api/sitecreator/agent/* | Profiles, sessions, tasks, events, handoff, policy outcomes |

Exact route/request/response schemas are frozen with their implementing phase. The table is capability grouping, not an assertion that all routes exist.

## 4. Response and error rules

Follow EasyAdmin's formal response envelope:
- success: ok=true, data, meta;
- error: ok=false, error, meta;
- request ID is exposed through meta.request_id.

Use stable error codes for invalid schema, missing resource, conflict, version mismatch, permission denied, policy denied, approval required, idempotency conflict, unsupported contract, and external dependency failure.

Do not return secrets, unrestricted filesystem paths, provider credentials, or unredacted sensitive task output in API responses.

## 5. Tool/API convergence

Human handlers, Agent tools, MCP tools, and event handlers call the same application service. They differ only in transport/identity context. Permission evaluation, validation, domain state transitions, idempotency, task lifecycle, and audit are enforced below the transport layer.

## 6. Events and webhooks

External event delivery uses versioned, CloudEvents-compatible envelopes where appropriate. Webhook delivery is durable, retried, signed, idempotent, and observable. The internal event log remains the authoritative history.
