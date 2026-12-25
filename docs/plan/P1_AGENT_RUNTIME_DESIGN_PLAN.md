# P1 — Agent Runtime and Governance Design Plan

Status: 实施中；STEP1（Executor 适配器与生命周期）与 STEP2（Session/Event/Checkpoint/Handoff 持久化）已实施并验收（STEP 文档已删），STEP3/STEP4 部分实施，STEP5 待实施。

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

## Current implementation

The provider-neutral contracts and immutable, startup-frozen executor/tool registries are in `lib/agent`. Executor adapters are registered explicitly, frozen before lifecycle startup, concurrency-bounded by leases, and run with default/max timeout controls. Optional stateful adapters are started in key order, readiness-checked, rolled back on startup failure, and stopped in reverse order.

Durable domain records and repository ports now cover AgentProfile, AgentSession, append-only AgentEvent, AgentCheckpoint and AgentHandoff. SQL, SQLite driver and EasyAdmin imports remain outside `lib/agent`. The SiteCreator application adapter registers namespaced DDL through the framework-managed EasyAdmin DB and uses Context-aware SQL/transactions; it does not open a second DB connection pool.

Session creation/start event, lifecycle transition/event, handoff request/session waiting event, and handoff completion/executor switch event are committed transactionally. Event sequence is assigned inside the repository transaction. A session projection can be rebuilt from a contiguous event stream or a checkpoint plus its event tail.

Tool dispatch now has a central application path: immutable ToolSpec, strict offline JSON Schema validation, platform-bound run scope, fail-closed policy, action-digest approval, pre-execution idempotency reservation and durable policy/execution records. Mutating outcomes that may have escaped to an external system are marked indeterminate and are not automatically replayed. The concrete permission-policy adapter and approval verifier remain a gated integration task; no mutating tools are exposed by default.

## Design decisions

1. SiteCreator owns Agent identity, profile, session, normalized events, task linkage, handoff, permission decisions and tool execution records.
2. Provider session IDs are optional adapter metadata. They are never the only source of memory or state.
3. An execution run is pinned to one executor. Changing executor requires a persisted handoff and a new run.
4. Roles are policy/configuration records, not separate processes.
5. Read, write, external and destructive effects are distinguished. The last two categories have stronger policy requirements.
6. Long-running work is submitted to EasyAdmin's persisted Task Center. SiteCreator stores business task identity and links; it must not fork a second generic scheduler.
7. Tool invocation is idempotent where declared. A reused key with a different input hash is a conflict.
8. HTTP, human UI, MCP and future event adapters call the same application service/dispatcher.
9. Human approval is a separate immutable event bound to the exact action or candidate digest.
10. Session state and lifecycle event writes are transactionally atomic; replay requires contiguous store-assigned sequence.
11. Persistence starts with the verified SQLite deployment baseline; PostgreSQL requires its own integration/concurrency validation before support is declared.

## Data model

P1 aggregates include AgentProfile, AgentSession, AgentEvent, AgentCheckpoint, AgentHandoff, ToolExecution, PolicyDecision and TaskLink.

Constraints:
- event sequence is unique and monotonic within a session;
- event history is append-only;
- checkpoint sequence is bounded by the committed session sequence and increases monotonically;
- idempotency key uniqueness is scoped by project and tool;
- approval is bound to action digest and expiry;
- credentials and sensitive tool arguments are never stored in plaintext audit payloads.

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
