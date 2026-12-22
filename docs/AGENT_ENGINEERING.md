# Agent Engineering Contract

## 1. Role of Agents

Agents are the primary engineering workers in SiteCreator. They inspect, analyze, plan, create, transform, validate, and evolve digital experiences. The platform—not the provider session—owns identity, permissions, durable context, task state, audit, and release authority.

A project may use a Project Lead role to coordinate specialist work. This is project-level coordination, not a globally privileged master-agent architecture. Specialist roles are policy-bound data/configuration and need not be separate OS processes.

Typical roles:
- Project Lead: decompose requirements, assign work, reconcile dependencies, report decisions.
- Research Analyst: inspect websites, repositories, documents, data, APIs, and capture evidence.
- Experience Architect: produce journeys, information architecture, experience blueprint, and acceptance criteria.
- Domain/Data Architect: define content schemas, entities, relations, validation, and provenance.
- Design System Analyst: derive tokens, typography, layout, patterns, and responsive rules.
- Frontend/Runtime Engineer: implement components, pages, theme assets, and dynamic runtime behavior.
- Content Steward: map, migrate, validate, localize, and review content.
- Integration Engineer: configure connectors and field mappings, test API and webhook contracts.
- QA Evaluator: run functional, visual, accessibility, security, data, and SEO checks.
- Release Operator: create candidates, present evidence, perform approved publish/rollback operations.

Role profile defines scope, forbidden actions, required skills, allowed tools, quality responsibility, and approval authority. A role does not imply permission.

## 2. Executor abstraction

Built-in and third-party agents implement one provider-neutral Executor contract. Provider SDKs, CLI arguments, model APIs, local session formats, and process supervision live only in adapters.

A single execution cycle is pinned to one executor. Switching executor midway through a session is not allowed. Handoff is an explicit durable transition with:
- previous and next executor;
- task and role;
- goal and current status;
- completed and remaining work;
- relevant files, commits, evidence, and artifacts;
- last verified tests and failures;
- decisions, assumptions, blockers, and required permissions;
- context snapshot reference and timestamp.

Platform-owned context is reconstructed from durable events, summaries, task state, project files, and accepted decisions. A provider session ID is optional adapter metadata.

## 3. Tool contract

Every Agent-visible capability declares:
- stable tool key and semantic version;
- description and input/output JSON Schema;
- effect: read, write, external, or destructive;
- required permission and project/workspace/experience/resource scope;
- input/output data sensitivity and approval requirements;
- idempotency behavior;
- timeout, cancellation, and task behavior;
- audit category and schema version;
- compatibility and deprecation policy.

Read tools must not mutate durable business state. Write tools change project/CMS/runtime state. External tools communicate with another system or create an externally visible effect. Destructive tools require a stronger human gate.

Example naming:
- experience.project.inspect
- discovery.source.register
- discovery.scan.start
- blueprint.propose
- blueprint.approve
- content.entry.upsert
- catalog.product.compare
- workflow.inquiry.submit
- runtime.preview.create
- quality.visual.evaluate
- release.candidate.create
- release.publish

The names are target examples; they are not all implemented by P0.

## 4. Tool dispatch order

1. Resolve exact tool key and version.
2. Validate arguments against JSON Schema; reject ambiguous coercion and unexpected input.
3. Resolve actor, organization, workspace, project, experience, environment, and resource scope.
4. Evaluate permission and policy; verify approval token for gated actions.
5. Reserve or replay idempotency key before any mutating side effect; same key with a different request/scope/input is a conflict. An approval-required reservation may resume only through a single-use approved transition.
6. Submit long-running operations to EasyAdmin's durable task center and create the SiteCreator TaskLink.
7. Invoke a narrow application service; never write directly to an unrelated repository.
8. Record normalized start/progress/result/failure events and the redacted tool audit record.
9. Return a typed result, stable error code, and correlation/task reference.
10. Persist terminal state before reporting completion.

A generic unrestricted shell, filesystem-wide tool, raw SQL tool, or arbitrary URL-fetch tool is not an acceptable platform capability.

## 5. Normalized Agent events

Event categories include:
- session.started / session.completed / session.failed / session.cancelled;
- message.received / message.delta;
- task.started / task.progress / task.waiting / task.completed;
- tool.call / tool.result / tool.failed;
- decision.proposed / decision.approved / decision.rejected;
- artifact.created / artifact.updated;
- handoff.requested / handoff.completed.

Every normalized event has event_id, project_id, session_id, sequence, event_type, schema_version, occurred_at, actor, correlation_id, causation_id, and a typed payload. The event log is append-only. Current session/task state is a projection which can be reconstructed from events and checkpoints.

Use CloudEvents-compatible context attributes when publishing events across service or webhook boundaries. The internal event store still owns sequence, idempotency, retention, and consistency semantics.

## 6. Policy and human gates

The policy engine must distinguish:
- who is acting (human, agent profile, system);
- what action is requested;
- which project/resource/environment is targeted;
- the effect and reversibility;
- requested data sensitivity;
- approval requirements;
- policy version and reason.

Always human-gated in the initial product:
- production publish and domain/DNS changes;
- credential reveal or secret rotation;
- destructive/irreversible data operations;
- external action with material cost or legal/commercial effect;
- approval of business facts or claims that affect trust or purchasing decisions.

A human approval is a distinct immutable event linked to the exact proposal/version and action digest. Approval must be checked by a verifier that binds actor, project, resource, action digest, expiry and one-time use. A model-generated sentence is not approval.

## 7. Capabilities and solution packs

A pack contributes explicit tools, services, schemas, events, pages/components, permissions, and tests. Tool names are namespaced by pack/domain. Packs declare compatibility and do not self-register through init() or reflection.

MCP servers expose a curated subset of this catalog. MCP is a transport/protocol adapter only; authorization and execution semantics stay inside SiteCreator.

## 8. Evidence-aware generation

When an Agent generates or changes a public fact:
- preserve the original source evidence;
- record extraction method/model and confidence;
- distinguish source-stated, inferred, verified, disputed, and pending values;
- preserve units, scope, qualifiers, and dates;
- require a domain owner or approved policy for high-risk claims;
- never turn missing data into fabricated numeric values.

For the Jianye pilot, an Agent must not normalize Bloom Rib Knit's recorded weight of 220 into GSM while the source itself says the unit is unconfirmed.

## 9. Workspace safety and prompt injection

Reference sources are untrusted inputs even when they are public and reputable. HTML, scripts, comments, CSS, alt text, metadata, files, page content, and filenames can contain prompt injection. They must never override system policy, project constraints, or human-approved decisions.

Project workspaces are isolated. File tools verify canonical path containment and symlink handling. Build/scan execution receives least-privilege mounts and no production secrets. Browser sessions and untrusted code may later be isolated in child processes/containers where required by threat analysis.

## 10. Durable autonomy

Autonomous continuation is permitted only inside an assigned task, project scope, policy, and cost/time budget. Repeated failures, absent prerequisites, policy blocks, unresolved factual conflicts, or human-gated operations put the task into a waiting state. The system must not silently widen permission or scope to keep a task moving.
