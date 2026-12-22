# SiteCreator Data Model

Status: platform-wide logical model. Exact SQL schemas are introduced with their implementing phase and must be reflected in the data dictionary and tests.

## 1. Storage and modeling rules

- EasyAdmin owns generic identity, permissions, audit, configuration, task, SQL access, log, and file-storage foundations under its public contract.
- SiteCreator owns business entities for experience engineering and delivery.
- Use SQL-first repositories and explicit DDL. Business/domain libraries do not open database connections or import DB drivers.
- Initial local development uses SQLite because it is the verified EasyAdmin baseline. PostgreSQL is the production direction after a complete integration and concurrency test matrix.
- Internal numeric IDs may be used for joins. Public resource keys are stable and non-sequential; a public key is not an authorization secret.
- Mutable entities use a consistent created_at/created_by/updated_at/updated_by set; soft deletion only where it is meaningful. Append-only events, audit, approvals, and release history are not soft-deleted.
- Persist timestamps in UTC and transmit RFC3339.
- Use relational columns for stable searchable identities and relationships. JSON is used for versioned schemas, flexible payloads, blueprint documents, and snapshots; it must not conceal stable relational data.
- Every project-owned query validates project/experience scope. Tenant/workspace isolation is tested at repository and service boundaries.

## 2. Aggregate boundaries

### Platform and project

| Entity | Main fields | Relationships |
|---|---|---|
| Organization | id, org_key, name, status | Owns workspaces, users/memberships, policy |
| Workspace | id, org_id, workspace_key, name, status | Contains projects, repositories, environment policies |
| Project | id, workspace_id, project_key, name, status, owner, workspace_root | Owns references, scans, blueprints, Agents, experiences, tasks |
| Environment | id, project_id, env_key, kind, config_ref, policy_ref | Dev/preview/staging/prod settings for project experiences |
| Experience | id, project_id, experience_key, name, primary_kind, status | Has channels, blueprint versions, instances, content and releases |
| ExperienceChannel | id, experience_id, channel, locale_scope, route_domain | One experience can expose multiple channels |
| ExperienceInstance | id, experience_id, environment_id, pack_set_digest, runtime_version, state | Immutable config/content/runtime binding for one environment |

### Discovery and evidence

| Entity | Main fields | Relationships |
|---|---|---|
| ReferenceSource | id, project_id, source_key, source_type, uri, authorization_state | Web URL, repository, document store, API schema, uploaded package, or manual source |
| InspectionRun | id, project_id, source_id, status, started_at, completed_at, policy_version | Repeated inspections preserve history |
| SourceCapture | id, run_id, locator, captured_at, content_type, object_key, checksum | Captured HTML, screenshot, PDF, API response, image, or text |
| EvidenceFinding | id, run_id, finding_type, subject_key, evidence_refs, confidence, status | Observations, inferred structures, conflicts, gaps |
| SourceAsset | id, source_id, asset_key, media_type, object_key, checksum, rights_status | Binary evidence and source media metadata |
| CrawlEdge | id, run_id, from_locator, to_locator, relation_type, status | Navigation/link graph |

Evidence artifacts are immutable once captured. Analysis findings may be revised but must retain their source evidence and analyst/model provenance.

### Experience design

| Entity | Main fields | Relationships |
|---|---|---|
| Blueprint | id, experience_id, version, schema_version, status, document_json | Candidate/approved versions |
| Audience | id, blueprint_id, audience_key, name, needs_json | Blueprint audiences |
| Journey | id, blueprint_id, journey_key, actor, trigger, outcome, steps_json | User/machine journeys |
| InformationNode | id, blueprint_id, node_key, parent_id, node_type, route_pattern | Route/resource/navigation structure |
| DesignSystemRef | id, blueprint_id, pack_key, version, token_digest | References a versioned design system |
| IntegrationRequirement | id, blueprint_id, key, direction, contract_ref, trust_level | Source/target integration needs |
| AcceptanceCase | id, blueprint_id, case_key, profile, steps_json, expected_json | Executable or human-reviewed acceptance |
| BlueprintApproval | id, blueprint_id, version, actor_id, decision, comment, created_at | Append-only design approval |

The Blueprint document is versioned and diffable; normalized relational tables are used for major searchable/reusable entities. Do not write an opaque JSON document and claim it is a complete data model.

### Capability and solution packs

| Entity | Main fields | Relationships |
|---|---|---|
| Pack | id, pack_key, pack_kind, owner, license, status | Capability or solution pack |
| PackVersion | id, pack_id, version, manifest_json, source_commit, compatibility | Immutable version |
| PackDependency | id, pack_version_id, dependency_key, version_range, dependency_kind | Required/optional/conflicting pack refs |
| ProjectPackBinding | id, project_id, pack_version_id, config_json, status | Selected project pack set |
| PackMigration | id, pack_version_id, from_version, to_version, migration_ref | Upgrade compatibility |

Pack activation is explicit. A project release records an immutable pack-set digest.

### Content and assets

| Entity | Main fields | Relationships |
|---|---|---|
| ContentType | id, project_id, pack_version_id, type_key, schema_version, schema_json | Defines a structured content kind |
| ContentEntry | id, project_id, content_type_id, entry_key, slug, status, current_revision | Reusable content entity |
| ContentRevision | id, entry_id, revision_no, data_json, provenance_json, author, created_at | Immutable entry history |
| ContentRelation | id, from_entry_id, relation_type, to_entry_id | Typed content relations |
| Taxonomy | id, project_id, taxonomy_key, name | Project taxonomy |
| TaxonomyTerm | id, taxonomy_id, term_key, parent_id, name | Hierarchical terms |
| Asset | id, project_id, object_key, media_type, checksum, rights_status, provenance_json | Asset metadata for stored binaries |
| AssetRendition | id, asset_id, rendition_key, object_key, width, height, format | Derived renditions |
| LocaleVariant | id, owner_type, owner_id, locale, revision_id, translation_state | Localized content/experience binding |
| EditorialTransition | id, subject_type, subject_id, from_state, to_state, actor, reason, created_at | Review/publish transitions |

Page composition and reusable content are separate. A Page references ordered Sections; Sections reference component manifests and optionally ContentEntry records. Do not copy a product's full detail into every page that mentions it.

### Agent and execution

| Entity | Main fields | Relationships |
|---|---|---|
| AgentProfile | id, project_id, profile_key, role, executor_key, policy_ref, status, config_json, config_version | Project-scoped role and executor configuration |
| AgentSession | id, project_id, profile_id, executor_key, status, context_version, summary, last_sequence | Platform-owned execution identity; provider session IDs are not primary keys |
| AgentEvent | event_id, project_id, session_id, sequence_no, event_type, schema_version, actor_kind, actor_id, correlation_id, causation_id, payload_json, occurred_at, created_at | Append-only normalized event stream; sequence assigned by repository transaction |
| AgentCheckpoint | id, project_id, session_id, sequence_no, schema_version, summary, state_json, created_at | Rebuildable state projection pinned to an exact committed event sequence |
| AgentHandoff | id, project_id, session_id, from_executor, to_executor, reason, actor_kind, actor_id, status, context_json, created_at, completed_at | Explicit, durable executor transition with work summary and evidence |
| ToolExecution | id, project_id, session_id, task_id, tool_key, version, input_hash, idempotency_key, status | Durable tool invocation audit |
| PolicyDecision | id, actor, project_id, resource, action, decision, policy_version, reason | Authorization decision log |
| TaskLink | id, project_id, session_id, run_id, easyadmin_task_no, task_kind, attempt_no, state | Connects a SiteCreator Agent run/session to one EasyAdmin task attempt |

Agent persistence starts with an EasyAdmin-managed SQLite database. `lib/agent` contains domain records and repository ports only; `internal/agentstore` is the SQL adapter. Session creation/start event, state transitions/lifecycle events and handoff state/event changes are transactional. Events are immutable and unique by `(session_id, sequence_no)`. Checkpoints cannot exceed the committed session sequence and must advance monotonically. The replay projection rejects event gaps, wrong scope and invalid lifecycle transitions.

EasyAdmin remains the generic task engine. SiteCreator adds business task identity and links; it must not fork a second generic task scheduler.

### Runtime, quality, and release

| Entity | Main fields | Relationships |
|---|---|---|
| RuntimeManifest | id, runtime_version, compatibility, manifest_json | Runtime capabilities |
| ComponentManifest | id, pack_version_id, component_key, version, schema_json, template_ref | Component contract |
| RouteDefinition | id, experience_id, route_key, pattern, content_ref, access_policy | Runtime route |
| PageComposition | id, page_id, revision, sections_json, version | Page structure |
| PreviewSession | id, instance_id, workspace_revision, expires_at, status | Controlled mutable preview |
| Build | id, instance_id, source_commit, content_snapshot, pack_digest, status, artifact_key | Reproducible build |
| QualityRun | id, build_id, profile, status, report_key, summary_json | QA evidence |
| Release | id, experience_id, release_no, build_id, status, approved_by, approved_at | Immutable release |
| Deployment | id, release_id, environment_id, status, target_ref, result_json | Environment switch |
| RollbackEvent | id, deployment_id, target_release_id, actor, reason, created_at | Auditable rollback |

### Integration

| Entity | Main fields | Relationships |
|---|---|---|
| ConnectorDefinition | id, connector_key, version, capabilities_json, auth_schema | Versioned connector type |
| Connection | id, project_id, connector_key, credential_ref, config_json, status | Secret-free configuration plus credential reference |
| ExternalMapping | id, connection_id, local_type, external_type, mapping_json | Field/key mapping |
| SyncRun | id, connection_id, direction, status, cursor, report_ref | Import/export/sync history |
| WebhookEndpoint | id, project_id, event_filter, secret_ref, status | Outbound event delivery |
| WebhookDelivery | id, endpoint_id, event_id, status, attempts, next_retry_at | Durable delivery state |

## 3. Relationship overview

~~~text
Organization
  +-- Workspace
        +-- Project
              +-- ReferenceSource -> InspectionRun -> SourceCapture / EvidenceFinding
              +-- Experience -> Blueprint(version) -> Audience / Journey / IA / Acceptance
              |     +-- ProjectPackBinding -> PackVersion -> Components / Schemas / Tools
              |     +-- ContentType -> ContentEntry -> ContentRevision / Relations
              |     +-- RouteDefinition -> PageComposition -> Sections -> ComponentManifest
              |     +-- ExperienceInstance -> Build -> QualityRun -> Release -> Deployment
              +-- AgentProfile -> AgentSession -> AgentEvent / ToolExecution / Handoff
              +-- Connection -> ExternalMapping / SyncRun / WebhookDelivery
              +-- TaskLink -> EasyAdmin Task Center
~~~

## 4. Key invariants

- project_key, experience_key, pack_key, content type keys, entry keys, and route keys are unique in their declared scope.
- A route is unique within an experience/channel/locale scope.
- Every content revision identifies its schema version and provenance.
- A component reference must resolve to a component manifest compatible with the selected pack/runtime versions.
- PackVersion and RuntimeManifest are immutable after release.
- An approved Blueprint version is immutable; changes create a new candidate.
- ToolExecution idempotency key is scoped to project/tool. Reusing a key with a different input hash is a conflict.
- AgentEvent sequence is monotonic and unique within a session.
- External calls never execute inside a long database transaction.
- Release binds source commit, pack-set digest, runtime version, content snapshot, configuration digest, quality evidence, and approval.
- Cross-project and cross-organization access is checked in services and repositories, not inferred from UI visibility.
- Unknown units, uncertain source values, and unverified claims remain explicitly unresolved; normalization cannot invent certainty.

## 5. Data flow and source of truth

1. Project service creates project/workspace and registers sources.
2. Discovery workers capture evidence to immutable object storage and write metadata/provenance.
3. Analysis creates findings and confidence assessments from evidence; it never edits the source capture.
4. Blueprint service creates a candidate and records review/approval separately.
5. Pack composition resolves compatible versions and records the exact pack set.
6. Content service creates schema-bound entries/revisions. Editors and Agents use the same validators.
7. Runtime resolves a preview or immutable release snapshot and renders from versioned components.
8. Quality workers create reproducible functional/visual/accessibility/data/security reports.
9. Delivery service creates a release candidate, obtains approval, switches environment, and records result.
10. Integration service records inbound/outbound sync and webhook delivery state independently.

## 6. Transaction and consistency rules

- Project + initial workspace registration: one transaction plus idempotent filesystem initialization.
- Blueprint approval: atomic state change with actor/time and immutable version.
- Content draft update: optimistic version check; publication is a separate transition.
- Tool reservation: commit idempotency record and task before starting external model/browser execution.
- Source capture: staged object write, checksum verification, then metadata finalization.
- Release: artifact creation and quality completion precede approval and environment switch.
- Webhook delivery: persist pending delivery before network dispatch; retry using idempotency.
- Do not hold DB transactions across model calls, browser sessions, HTTP requests, file uploads, or long-running builds.

## 7. Phase implementation constraints

The data model is intentionally broader than P0. Implement only the aggregates required by the current phase, with exact SQL DDL, indexes, constraints, migration/ensure behavior, repositories, API/tool schemas, and tests in the same slice. Do not create all future tables upfront.
