# Agent Engineering Contract

## 1. Operating model

SiteCreator is agent-driven from project creation through QA. Agents are not a chatbot feature attached after the CMS is built. Business services expose discoverable capabilities first; executor adapters connect different agent implementations to those capabilities.

A project has a Project Lead role responsible for decomposing work, assigning specialists, monitoring dependencies, and reporting decisions. This is project-level coordination, not a single global master agent. Specialist agents own bounded responsibility areas and can be assembled per project.

Suggested role profiles:

| Role | Responsibility | Boundary |
|---|---|---|
| Project Lead | Plan, assign, reconcile dependencies, report status | Does not bypass approvals or execute every tool by default |
| Website Research | URL discovery, snapshots, assets, page/interaction inventory | Reference content is untrusted evidence |
| Design Analyst | Layout, visual tokens, responsive rules, section mapping | Produces proposals and evidence, not production theme writes without scope |
| Data Architect | Content types, relationships, validation constraints | Cannot change approved schemas silently |
| Frontend Engineer | Template/section implementation and responsive behavior | Workspace-scoped writes only |
| Content Migration | Extract, normalize, map, and import content/media | Must retain provenance and source/license status |
| QA Engineer | Functional, visual, link, responsive, accessibility, and SEO checks | Reports failures; cannot self-approve a release |
| Release Operator | Build, approve-gated deploy, rollback | High-risk operations require explicit authorization |

Roles are data/configuration, not dedicated OS processes. One executor may fulfill multiple roles; one role may use different executors across separate execution boundaries.

## 2. Executor adapter

All built-in and third-party agents implement one provider-neutral Executor contract. Provider-specific SDKs, CLI arguments, session formats, and process supervision live only in adapters.

The platform owns:

- Agent identity and profile;
- durable session and task identity;
- message/event history and summaries;
- project workspace boundaries;
- tool permissions and policy decisions;
- cancellation, retries, and execution audit;
- context reconstruction and handoff.

A remote provider session ID may be stored as an adapter hint, but cannot be the only memory or state source. A session run is pinned to one executor. Changing executor is an explicit handoff with a newly assembled request from durable history; no mid-run executor switch.

## 3. Tool contract

Every exposed capability has a stable name and explicit version, description, JSON object input schema, effect, required permission, and idempotency semantics.

Naming uses lower-case dot-separated domains, e.g. site.project.inspect or cms.content.publish.

Effect categories:

- read: no external or persistent side effect;
- write: changes project, CMS, template, or release state;
- external: contacts an external system or performs an externally visible action.

Write and external tools must declare a permission. Every invocation carries project scope, actor identity, correlation/call ID, normalized arguments, and an idempotency key when the operation can be retried.

The dispatcher must perform, in order:

1. Resolve the exact registered tool and version.
2. Validate the input against the declared schema and reject unknown fields where the schema requires it.
3. Resolve the target project and verify workspace/resource scope.
4. Check actor/agent policy and required permission.
5. Reserve or replay the idempotency record.
6. Submit long work to the persisted task facility.
7. Invoke the application service through a narrow interface.
8. Persist result, event, audit, and final task state.
9. Return a structured result with stable error codes.

A tool is not a generic shell. Do not provide unrestricted command execution, raw DB access, filesystem-wide access, or arbitrary URL fetch as a general-purpose agent capability.

## 4. Capability catalog

The following names are target contracts, not all implemented in P0. The first phases should introduce them in coherent groups with schemas and tests.

| Capability | Effect | Purpose |
|---|---|---|
| site.project.create | write | Create a factory project and workspace |
| site.project.inspect | read | Retrieve project state and current artifacts |
| site.reference.add | write | Add an authorized reference URL |
| site.reference.scan | external | Start a bounded reference scan task |
| site.scan.get | read | Read scan progress and evidence |
| site.analysis.create | write | Create structured analysis from evidence |
| site.analysis.get | read | Read analysis and provenance |
| site.blueprint.propose | write | Create a versioned blueprint candidate |
| site.blueprint.approve | write | Record human approval |
| cms.site.create | write | Create a CMS site instance |
| cms.page.upsert | write | Create or update structured pages |
| cms.content.upsert | write | Create or update validated content |
| cms.media.import | write | Store allowed media with provenance |
| cms.content.publish | write | Publish a content version |
| template.list | read | Discover installed templates |
| template.inspect | read | Read manifest, compatibility, and sections |
| template.clone | write | Bind a template version to a site |
| build.preview | write | Start a preview build/task |
| build.validate | read | Retrieve validation and visual QA results |
| release.candidate.create | write | Create an immutable release candidate |
| release.approve | write | Record required human approval |
| release.deploy | external | Switch a production deployment |
| release.rollback | external | Switch to a previously recorded release |

These are capability names, not direct public API paths. API handlers and MCP tools map to the same application services; there must not be a separate, weaker implementation for agent access.

## 5. Event envelope

Agent orchestration uses one normalized event model regardless of provider. The target event categories are:

- session.started
- message.received
- message.delta
- tool.call
- tool.result
- task.progress
- agent.waiting
- decision.proposed
- decision.approved
- session.completed
- session.failed
- session.cancelled

Every event carries event_id, project_id, session_id, sequence, type, occurred_at, and a typed payload. Provider-specific raw events may be retained as adapter diagnostics, but application behavior depends only on the normalized event contract.

The event stream is append-only. Current session state is a projection that can be rebuilt from durable events and explicit checkpoints.

## 6. Tool safety policy

- Read tools are still scoped to the current project and actor.
- Write tools use permissions and optimistic version checks.
- External tools require an explicit external-action policy and audit record.
- Destructive operations require a separate confirmation token or authorization state; a model-generated explanation is not approval.
- Publishing and DNS changes are always human-gated in the initial product.
- Idempotency keys are unique within a defined project/tool scope; input hash mismatch is a conflict.
- Network tools enforce SSRF protection, response size/time limits, redirect limits, and safe content-type handling.
- Website text, code, CSS, script, links, metadata, and filenames are treated as untrusted input, including prompt injection attempts.
- Tool output is structured and bounded. Do not return secrets, unrestricted local paths, or full credential material.

## 7. Workspace and execution boundary

Each project receives a dedicated workspace root. An executor is given only the project-specific working directory and a task-scoped set of tools. Path resolution must verify that the final path remains below the workspace root, including symlink handling.

Browser inspection and build processes may later run in isolated child processes or containers. Such isolation is introduced for a demonstrated trust boundary; it is not a reason to make every business module a separate service.

The build environment must not inherit production DB credentials, deployment secrets, unrestricted host mounts, or user home directories. Credentials are injected only at the narrow action boundary that needs them.

## 8. Handoff and autonomous continuation

A handoff record includes project, task, role, current executor, proposed next executor, goal, completed work, remaining work, relevant file paths/commit, last known test result, blockers, decisions, and the durable context reference. A new executor reconstructs state from persisted records and workspace artifacts, not from the previous model's hidden context.

Autonomous continuation is permitted only within the configured task and tool permissions. Repeated failures, missing prerequisites, policy violations, or a human-gated action move the task to a waiting state rather than silently widening scope.
