# STEP4 — EasyAdmin Task Center integration and recovery

Status: Task Center 适配器已下沉到 internal 实现层并纳入架构测试；当前 CI 验证进行中。端到端任务执行仍需真实 Executor adapter、授权后的服务入口和真实 PersistedCenter/SQLite 集成测试。

## Code committed — verification pending

The current branch contains the following implementation slices. These are source-level observations, not a claim that their tests have passed:

1. Registers the `sitecreator_agent_run` handler from the SiteCreator factory composition phase.
2. Persists a bounded `run.requested` Agent event, then uses EasyAdmin `SubmitWithHooks` to persist the business TaskLink before the worker can start.
3. Obtains `task_no`, `kind` and `attempt_no` from EasyAdmin's task context and checks them against the TaskLink.
4. Resolves the prompt from the immutable, correlation-scoped Agent event instead of an untyped generic task payload or task title.
5. Acquires one executor lease, passes task cancellation through the execution context, and records normalized executor events under the run correlation ID.
6. Writes the terminal Agent event before the expected-state TaskLink transition.
7. Calls SiteCreator's interrupted-TaskLink recovery before EasyAdmin's generic task recovery.
8. Disables generic Task Center retry until a domain-owned retry can safely create a new run event and TaskLink.

The SQL event query and unit tests are included. The current CI run detected and rejected the original peer-application import; the adapter is now placed in `internal/agenttask` so the Factory composition layer imports only lower-level implementation services.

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

- [ ] Run formatting, module metadata, module verification, vet, all tests, race detector, build and commit/PR whitespace checks on the exact current HEAD after the layering correction.
- [ ] Run adapter tests against the real EasyAdmin PersistedCenter and the persistent SQL store, including submit-hook rollback, cancellation, restart recovery and failure injection.
- [ ] Verify TaskLink state and EasyAdmin task state converge after success, failure, cancellation and process interruption.
- [ ] Register at least one real Executor adapter and expose submission only through an authenticated, project-scoped service boundary.
- Full STEP4 completion requires all verification items above; source code alone is not completion evidence.
