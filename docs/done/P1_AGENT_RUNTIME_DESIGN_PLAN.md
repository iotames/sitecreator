# P1 — Agent Runtime and Governance Design Plan

状态：已实施并验收（2026-12-30），归档保留为设计依据。STEP1–5 全部实施并验收，执行期 STEP/IMPL 文档已删除。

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

A real `codex.cli` executor adapter is registered before supervisor startup, with availability probing, lifecycle, timeout/cancellation, normalized events, output bounds and basic redaction. Authenticated project-scoped HTTP routes create profiles/sessions and submit/query/retry runs; actor identity comes from the authenticated principal and the project is bound by the composition root. Application retry creates a new run, request event, TaskLink and task row from the immutable original request, while oversized model output is persisted as an AgentCheckpoint with a bounded terminal event.

Tool dispatch now has a central application path: immutable ToolSpec, strict offline JSON Schema validation, platform-bound run scope, fail-closed policy, action-digest approval, pre-execution idempotency reservation and durable policy/execution records. The concrete policy adapter (`internal/agentpolicy`) resolves EasyAdmin user permissions and denies non-human actors and unpermitted mutating tools; approvals are durable, action-bound, single-use and human-decided (`sc_tool_approval`); tool lifecycle events join the normalized event stream. The dispatcher and run-scoped invoker are wired into the run service; no tools are registered by default, so no mutating capability is exposed.

The MCP transport adapter is exposed at `POST /api/sitecreator/agent/mcp` (`apps/factory/mcp.go`). It speaks JSON-RPC 2.0 over a stateless HTTP transport with a pinned protocol revision (`2026-07-28`), publishes only the frozen Tool Registry through `tools/list`, and maps `tools/call` to the same central dispatcher used by run-scoped executors. Identity comes only from the authenticated EasyAdmin session; project binding comes from the composition root; the target Agent Session must already exist in that project and be active. Unsupported protocol revisions fail explicitly and no hidden or unrestricted capability is exposed.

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

## 验收结论与已知边界（2026-12-30）

STEP1–5 全部实施并验收：

- STEP1：Executor 适配器、生命周期、取消与超时（`lib/agent`）。
- STEP2：Session/Event/Checkpoint/Handoff 持久化（`internal/agentstore`）。
- STEP3：中央 Tool Dispatcher、EasyAdmin 权限策略、一次性持久化审批（`sc_tool_approval`）、严格 Schema 校验与 `tool.call`/`tool.result`/`tool.failed` 事件（`internal/agentpolicy`、`internal/tooldispatch`、`internal/toolvalidation`）。
- STEP4：真实 `codex.cli` Executor、EasyAdmin Task Center 交接、认证后的项目级 Profile/Session/Run/Retry HTTP 入口、应用层重试与大输出 Checkpoint（`internal/agentexecutor`、`internal/agenttask`、`apps/factory`、`cmd/sitecreator`）。
- STEP5：无状态 JSON-RPC 2.0 HTTP MCP 适配器（`POST /api/sitecreator/agent/mcp`，固定协议基线 `2026-07-28`），仅发布冻结 Tool Registry，`tools/call` 进入同一 Dispatcher；HTTP 与 MCP 授权等价由测试覆盖（`apps/factory/mcp.go`、`apps/factory/mcp_test.go`）。

验证证据：

- `go test -count=1 ./...`（根模块）通过，含 `apps/factory` 的 `TestMCPProtocolNegotiationAuthAndCatalogue` 与 `TestMCPToolCallPolicyParityWithRunPath`。
- `go vet ./apps/... ./cmd/... ./internal/...` 通过；`gofmt -l` 无未格式化 Go 文件。
- 所有嵌套模块 `go test -count=1 ./...` 通过：`lib/agent`、`lib/analysis`、`lib/capture`、`lib/codexcli`、`lib/content`、`lib/experience`、`lib/rendering`、`lib/solutionpacks`、`lib/solutionpacks/b2b-catalog`、`lib/quality`、`lib/delivery`。
- `go build ./...` 通过；`cmd/sitecreator` 在 Supervisor 启动前显式注册 `codex.cli` Executor。

已知边界：

- Tool Registry 启动时冻结为空，尚未注册任何生产 Tool；首批受门禁 Tool 落地前 `tools/call` 没有可调用能力。
- 人类审批创建/决策 HTTP 入口尚未实现，计划随首批受门禁 Tool 一并提供；当前审批通过 `agentpolicy.ApprovalService` 创建与决策。
- 仅人类 Actor 拥有平台权限身份；Agent Actor 在建立 Profile 到权限的映射前一律被策略拒绝。
- MCP 只提供无状态 JSON-RPC 2.0 HTTP 方法 `initialize`、`ping`、`tools/list`、`tools/call` 与 `notifications/*`，不含 SSE 流式、服务端主动请求或 OAuth；身份取自 EasyAdmin 会话 Cookie，携带 `Origin`/`Referer` 时必须同源，`Content-Type` 必须为 `application/json`，`tools/call` 必须通过 `_meta.sitecreator.session_id` 绑定当前项目下 active 的 Agent Session，写操作需提供 `idempotency_key`，需审批动作需提供 `approval_token`。
- 持久化仅在 SQLite 基线上验证；PostgreSQL 需要独立的集成与并发验证。
