# STEP4 — EasyAdmin Task Center integration and recovery

Status: 基础串接已实现；端到端任务执行仍需真实 Executor adapter 与授权后的服务入口。

## Implemented

1. [x] Register the sitecreator_agent_run handler during the SiteCreator module factory phase, before EasyAdmin freezes its handler registry.
2. [x] Persist the bounded run.requested event first, then use SubmitWithHooks to create the SiteCreator TaskLink before EasyAdmin enqueues the worker.
3. [x] Bind task_no, kind, and attempt_no from EasyAdmin's execution context and verify them against the TaskLink.
4. [x] Resolve the prompt from the correlation-scoped immutable Agent event, not from an untyped generic task payload or task title.
5. [x] Execute one selected executor through the concurrency/timeout lease and propagate cancellation through the task context.
6. [x] Persist executor and terminal events under the same run correlation ID; transition the TaskLink with an expected-state check.
7. [x] Recover pending/running Agent TaskLinks before EasyAdmin recovers generic task rows.
8. [x] Disable generic Task Center retry until an application-owned retry operation can atomically create a new run event and TaskLink.

## Boundaries and safety

- EasyAdmin owns the generic task scheduler and sys_task row. SiteCreator owns AgentTaskLink, run identity and event history.
- SubmitWithHooks persists the business link before the worker starts; preparation failure invokes rollback.
- Missing or mismatched task context is a hard failure.
- The terminal Agent event is persisted before the TaskLink terminal transition. If either persistence boundary fails, the task returns an error and startup recovery marks an active link interrupted; the run is never blindly replayed.
- Prompt and executor event sizes are bounded. Full prompts, secret configuration and raw event payloads must not be exposed without authorization.
- No ToolInvoker is attached until STEP3 has a real fail-closed policy adapter and durable approval verifier.
- The composition root currently registers no real executor. Submission intentionally rejects an unregistered executor key.

## Remaining work

1. [ ] Register and configure at least one real built-in or third-party Executor adapter before supervisor startup.
2. [ ] Connect authenticated project authorization and a public application/HTTP entry point; do not expose run submission before the policy boundary is installed.
3. [ ] Add an end-to-end test with the real EasyAdmin PersistedCenter and SQLite, including process restart and cancellation through the worker.
4. [ ] Implement an application-owned retry path with a new run ID, request event, TaskLink and task row; generic retry stays disabled.
5. [ ] Define durable checkpoint/result storage for large model outputs.

## Verification

- Repository tests cover event correlation, TaskLink transitions, task submission hooks, executor events and cancellation.
- Root CI must pass formatting, module metadata, module verification, vet, tests, race detector, build and whitespace checks.
- Full STEP4 completion also requires a real Executor and the real Task Center integration tests above.
