# API Contract

SiteCreator extends the EasyAdmin same-origin API. The platform's response envelope, request ID, authentication, CSRF, permission, and error semantics remain authoritative. The API prefix is /api/; do not add /v1 or /v2 path prefixes.

## 1. Implemented in P0

| Method | Path | Purpose | State |
|---|---|---|---|
| GET | /api/sitecreator/factory/status | Factory module readiness and registered tool count | Implemented |
| GET | /api/sitecreator/agent/tools | Stable, sorted snapshot of registered Agent tool specs | Implemented; registry is initially empty |

These endpoints are exposed by the factory module and registered through EasyAdmin's Module Registrar. The tool catalog endpoint is not an execution endpoint.

## 2. Response conventions

Follow EasyAdmin's formal response envelope:

- Success: ok=true, data, meta.
- Error: ok=false, error, meta.
- Request ID is returned only at meta.request_id.
- The same API service is consumed by the browser UI and Agent/MCP adapters. Do not create a special agent-only business implementation.

Use stable error codes. Authentication and authorization failures are not returned as successful data. Request handlers validate transport shape; application services validate business state and invariants.

## 3. Planned API groups

The following route groups are design targets and are not implemented by P0:

| Group | Representative path | Scope |
|---|---|---|
| Projects | /api/sitecreator/projects | Project lifecycle and workspace metadata |
| References | /api/sitecreator/projects/{id}/references | Authorized reference registration |
| Scans | /api/sitecreator/scans | Scan task creation and status |
| Analysis | /api/sitecreator/projects/{id}/analysis | Structured analysis and evidence |
| Blueprints | /api/sitecreator/projects/{id}/blueprints | Versioned blueprint proposal and approval |
| CMS | /api/sitecreator/sites/{id}/pages and /content | Structured pages, content, navigation, media |
| Templates | /api/sitecreator/templates | Template registry and compatibility |
| Preview | /api/sitecreator/sites/{id}/preview | Editor preview and runtime refresh |
| Builds | /api/sitecreator/sites/{id}/builds | Build and QA task lifecycle |
| Releases | /api/sitecreator/sites/{id}/releases | Candidate, approval, deploy, rollback |

Routes are illustrative contract grouping. Exact request/response schemas are frozen when each implementing phase is designed. Path examples do not authorize arbitrary resource IDs; each request must enforce project/site ownership and permission checks.
