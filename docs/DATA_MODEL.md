# SiteCreator Data Model

Status: logical model for phase planning. Tables are introduced with their implementing phase; this document does not claim the database schema is already installed.

## 1. Storage rules

- EasyAdmin owns platform tables for users, roles, permissions, sessions, audit, and durable generic tasks.
- SiteCreator owns website-factory business data and business invariants.
- Use SQL-first repositories and explicit SQL scripts. Do not introduce an ORM or allow business packages to open their own database connections.
- The initial database is the EasyAdmin SQLite baseline. PostgreSQL becomes a supported production target only after migrations, transactions, task concurrency, query behavior, and integration tests pass.
- Numeric database identifiers use signed 64-bit integers. Public identifiers and external correlation identifiers are separate strings; do not expose sequential internal IDs as authorization tokens.
- Mutable business rows use created_at, created_by, updated_at, updated_by, and nullable deleted_at where soft deletion is meaningful. Append-only events and audit records use created_at and actor attribution, but are not soft-deleted.
- Persist timestamps in UTC. API timestamps use RFC3339. JSON columns are reserved for variable schema/configuration payloads, not as a substitute for normal relational entities.
- Foreign keys are explicit. Hard cascading deletion is not the default for projects, sites, content, agent sessions, or releases.

## 2. Main entities and relationships

| Entity | Key fields | Relationships / purpose |
|---|---|---|
| Project | id, project_key, name, status, workspace_key | The durable work unit. A project has many references, scans, analyses, blueprints, agent tasks, and site instances. |
| ReferenceSite | id, project_id, original_url, normalized_url, authorization_state | A project may register multiple authorized references. The original URL is retained for provenance; normalized URL is used for deduplication and policy checks. |
| Scan | id, project_id, reference_site_id, status, started_at, finished_at | One scan run. A reference may be scanned repeatedly; scan history is append-oriented. |
| PageSnapshot | id, scan_id, url, captured_at, html_object_key, screenshot_object_key, content_hash | Evidence captured from a page. Large binary content lives in file/object storage, not in DB blobs. |
| Analysis | id, project_id, scan_id, version, result_json, confidence | Structured extraction of sitemap, page kinds, sections, design tokens, assets, interactions, and SEO observations. |
| Blueprint | id, project_id, version, status, sitemap_json, tokens_json, component_map_json, content_model_json | The reviewable design/data plan. Approval identity and time are recorded. |
| Site | id, project_id, site_key, name, status, template_version_id, runtime_version, config_json | A deployable website instance. A project may own one or more sites. |
| Template | id, template_key, name, status | A named template family. |
| TemplateVersion | id, template_id, version, manifest_json, source_commit, runtime_compatibility | Immutable release of template source, section registry, theme tokens, schemas, and fixtures. |
| Page | id, site_id, page_key, path, title, status, seo_title, seo_description | A site has many pages. Page paths are unique within a site. |
| Section | id, page_id, position, section_key, type, variant, schema_version, props_json, content_ref | Ordered page composition. Content references point to reusable content entries where appropriate. |
| ContentType | id, site_id, type_key, schema_json, version | Defines validated fields for a kind of reusable content, e.g. product, article, team member, case study. |
| ContentEntry | id, site_id, content_type_id, slug, status, data_json, published_version | A content type has many entries; entries can be referenced by multiple pages/sections. |
| Navigation | id, site_id, menu_key, items_json, version | Site-scoped navigation structure. |
| MediaAsset | id, site_id, object_key, mime_type, size_bytes, checksum, metadata_json | Relational metadata points to binary content in the storage facility. |
| AgentProfile | id, agent_key, role, executor_key, policy_json, status | A role/profile defines responsibilities and boundaries, not a hard-coded process. |
| AgentSession | id, project_id, agent_profile_id, executor_key, status, context_version, summary | A durable session owned by SiteCreator. Provider session IDs are optional metadata. |
| AgentEvent | id, session_id, sequence_no, event_type, payload_json, created_at | Ordered append-only event history for messages, tool calls, progress, waits, and completion. |
| AgentTaskLink | id, project_id, session_id, easyadmin_task_id, task_kind, status | Connects a SiteCreator domain operation to EasyAdmin's persisted task facility; it does not replace the generic task center. |
| ToolExecution | id, project_id, session_id, task_link_id, tool_name, tool_version, input_hash, idempotency_key, status | Durable audit and idempotency record for each capability invocation. |
| Release | id, site_id, release_no, template_version_id, content_snapshot, source_commit, artifact_key, status | Immutable release candidate and production release record. |
 
## 3. Relationship outline

~~~text
Project 1---N ReferenceSite 1---N Scan 1---N PageSnapshot
   |
   +---N Analysis
   |
   +---N Blueprint
   |
   +---N Site 1---N Page 1---N Section
   |          |                 |
   |          |                 +--- references ContentEntry
   |          +---N Navigation
   |          +---N ContentType 1---N ContentEntry
   |          +---N MediaAsset
   |          +---N Release
   |
   +---N AgentSession 1---N AgentEvent
   |          |
   |          +---N ToolExecution
   |
   +---N AgentTaskLink ---> EasyAdmin Task Center
~~~

## 4. Key constraints

- project_key, site_key, template_key, page_key, content type key, and content slug are unique in their declared scope.
- A Page path is unique per Site. A published path cannot be changed without a content/release audit event.
- A Section type and schema_version must exist in the pinned TemplateVersion's section registry. Unknown section types fail validation; they do not silently render arbitrary markup.
- Section props_json validates against the schema declared for its section version.
- ContentEntry.data_json validates against its ContentType schema version. Content type changes require explicit migration/compatibility rules.
- TemplateVersion is immutable after publication. A changed template creates a new version.
- A Release references immutable template, source, content, and artifact snapshots. The release record must not point to a moving "latest" reference.
- ToolExecution records the normalized input hash and idempotency key. Reusing a key with a different input is a conflict, not a second execution.
- AgentEvent sequence_no is unique within a session. Events are append-only.
- Project and Site identifiers are checked on every cross-entity operation to prevent cross-project access.

## 5. Data flow and ownership

1. Project service creates Project and ReferenceSite records.
2. Scanner task writes Scan and PageSnapshot metadata; page source, screenshots, and downloaded assets go to storage, with checksums and provenance in the database.
3. Analysis service consumes snapshots and writes versioned Analysis; it does not mutate source evidence.
4. Blueprint service creates a candidate Blueprint. Human review updates approval fields and the blueprint state.
5. Factory service creates Site and pins a TemplateVersion. CMS services write Page, Section, ContentType, ContentEntry, Navigation, and MediaAsset records.
6. Agent execution writes AgentSession, AgentEvent, AgentTaskLink, and ToolExecution records. Long-running work is tracked by EasyAdmin's durable task center; SiteCreator links the generic task to its business aggregate.
7. Build/QA produces immutable reports and artifacts. Release records bind the resulting checksums, content snapshot, template version, and source commit.
8. Deploy changes the active release pointer only after the required approval. Rollback selects a previously recorded immutable release.

## 6. Transaction boundaries

- Creating a project and its first reference is one transaction.
- Recording scan metadata and the scan task transition is one transaction; binary storage writes are staged and then finalized with checksums.
- Blueprint approval is an atomic state transition with actor and timestamp.
- CMS draft updates use optimistic version checks to prevent lost updates.
- Tool invocation reservation, idempotency decision, and durable task creation are committed before external execution begins.
- Release approval and production pointer switch are separate auditable operations.
- External network calls and model execution do not run inside a database transaction.

## 7. Phase implementation constraints

P0 defines the model. P1/P2 freeze exact table DDL for the corresponding aggregates and synchronize the SQL files, data dictionary, repositories, API contracts, and tests in the same change. Do not create all future tables upfront or seed empty abstractions for features that do not yet exist.
