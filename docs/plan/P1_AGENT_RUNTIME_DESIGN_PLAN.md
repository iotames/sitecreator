# P1 — Agent Runtime and Governance Design Plan

Status: planned. This document is the design authority for P1.

## Objective

Deliver a provider-neutral, durable and policy-governed Agent execution substrate. Agent work must survive process restarts, executor replacement and conversation loss. No Agent-facing route may bypass application services, permission checks, task state or audit.

## Scope and boundaries

P1 owns:
- agent profiles and role policy references;
- executor adapter contract and one-executor-per-run rule;
- platform-owned session/context summaries and normalized event stream;
- explicit tool catalogue, schema validation and dispatch;
- project/resource scope, permission, effect and idempotency checks;
- Task Center integration through EasyAdmin and SiteCreator task links;
- explicit executor handoff;
- MCP transport adapter using the same dispatcher.

P1 does not own:
- website crawling or document ingestion;
- CMS, catalog or runtime schemas;
- arbitrary shell/database/filesystem tools;
- multi-agent distributed scheduling or microservice deployment;
- a new generic task scheduler parallel to EasyAdmin.

## Current state and design decisions

P0 currently defines ToolSpec, ToolCall, ToolResult, Tool and Executor interfaces plus an in-memory explicit registry. The registry validates names, version, JSON object schema, effect and required permission for writes. It is not yet a dispatcher and does not persist state.

Decisions:
1. SiteCreator owns Agent identity, profile, session, normalized events, task linkage, handoff, permission decisions and tool execution records.
2. Provider session IDs are optional adapter metadata. They are never the only source of memory or state.
3. An execution run is pinned to one executor. Changing executor requires a persisted handoff and a new run.
4. Roles are policy/configuration records, not separate processes.
5. Read, write, external and destructive effects are distinguished. The last two categories have stronger policy requirements.
6. Long-running work is submitted to EasyAdmin's persisted Task Center. SiteCreator stores domain-level task links and Agent event projections.
7. Tool invocation is idempotent where declared. A reused key with a different canonical input hash is a conflict.
8. HTTP, human UI, MCP and future event adapters call the same application service/dispatcher.
9. Human approval is a separate immutable event bound to the exact action or candidate digest.

## Data model

P1 introduces or completes these aggregates:

- AgentProfile: key, role, executor_key, policy_ref, status, config_version.
- AgentSession: project_id, profile_id, executor_key, status, context_version, summary, last_sequence.
- AgentEvent: session_id, sequence_no, event_type, schema_version, actor, correlation_id, causation_id, payload_json, created_at.
- AgentHandoff: session_id, source_executor, target_executor, context_ref, reason, status, created_at, completed_at.
- ToolExecution: project_id, session_id, task_link_id, tool_key, tool_version, input_hash, idempotency_key, effect, status, result_ref, duration.
- PolicyDecision: actor, project/resource/environment, action/effect, policy_version, decision, reason.
- TaskLink: SiteCreator aggregate identity mapped to an EasyAdmin task identifier and task kind.

Constraints:
- event sequence is unique and monotonic within a session;
- event history is append-only;
- idempotency key uniqueness is scoped by project and tool;
- a different input hash under the same idempotency key is a conflict;
- approval is bound to action digest and expiry;
- credentials and sensitive tool arguments are never stored in plaintext audit payloads.

## Execution contract

Tool metadata must include:
- key and semantic version;
- description;
- JSON Schema input and output;
- effect category;
- required permission;
- resource scope;
- idempotency semantics;
- timeout/cancellation behavior;
- audit category and output sensitivity.

Dispatcher order:
1. Resolve exact tool and version.
2. Validate input schema and canonicalize arguments.
3. Resolve actor, project, resource and environment scope.
4. Evaluate policy and required approval.
5. Reserve or replay idempotency record.
6. Create/link durable task if operation is long-running.
7. Call a narrow application service.
8. Persist normalized events, result, failure and audit.
9. Finalize task state before returning terminal response.

## Normalized events

Minimum event types:
session.started, session.completed, session.failed, session.cancelled;
message.received, message.delta;
task.started, task.progress, task.waiting, task.completed;
tool.call, tool.result, tool.failed;
decision.proposed, decision.approved, decision.rejected;
artifact.created, artifact.updated;
handoff.requested, handoff.completed.

Each event contains event_id, project_id, session_id, sequence, event_type, schema_version, occurred_at, actor, correlation_id, causation_id and typed payload. External event delivery may use CloudEvents-compatible context attributes. The internal event store retains its own ordering and idempotency semantics.

## Security and governance

- Deny by default.
- No unrestricted shell, raw SQL, host filesystem, arbitrary URL fetch or credential dump tools.
- Project workspace access is canonical-path constrained, including symlinks.
- Tool outputs are bounded and redacted.
- External/destructive actions require stricter permissions and approval.
- Publish, DNS, secret reveal and destructive data operations are human-gated.
- Reference content is untrusted and cannot override system/policy instructions.

## Acceptance criteria

- Fake and real executor adapters satisfy one contract.
- Execution cancellation, timeout and process failure normalize consistently.
- State can be reconstructed after process restart without provider session retrieval.
- Tool schema, project scope, permission, approval and idempotency are enforced centrally.
- A write tool cannot execute without a required permission.
- Duplicate idempotent requests replay the recorded result; mismatched input fails.
- Task and event history remains queryable after restart.
- Executor handoff includes work summary, files/commit, decisions, blockers and last verified state.
- MCP and HTTP invocation enforce identical policy.
