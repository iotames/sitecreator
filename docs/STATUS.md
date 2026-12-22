# SiteCreator 当前项目状态

**状态日期**：2026-12-22（UTC）
**默认分支**：`main`
**P0 平台合并提交**：`4526848ccaa90e56c763be1cb44233df67db7ccd`
**当前整理 PR**：[#6 — 中文文档、REVIEW 与功能验收](https://github.com/iotames/sitecreator/pull/6)
**当前阶段**：P1 — Agent Runtime 与治理

## 一、总体结论

P0 平台基础已进入 main。Agent Runtime 基础实现也已合并，包括 Provider-neutral Executor、Agent 持久化、Tool Dispatcher 和 EasyAdmin Task Center Adapter。

P1 尚未完成生产级端到端验收。PR #6 增加真实 EasyAdmin PersistedCenter + SQLite 集成测试、功能验收台账、代码审查准则和全仓 Markdown 中文化。

## 二、合并与 CI 证据

### SiteCreator P0
- [x] PR #1 已合并，提交 `4526848ccaa90e56c763be1cb44233df67db7ccd`。
- [x] 精确 PR HEAD 的 Go 和三个 lint Job 全部通过。
- [x] 合并后 main CI 通过。
- [x] SiteCreator 已合并功能分支由清理工作流删除。

### EasyAdmin 基础设施
- [x] PR #4 合并：Context-aware DB/Task Hook 和模块 SQL 注册，提交 `17744e75bb63af0292fd1a322dd48d7dd5e29fe2`。
- [x] PR #5 合并：每次提交独立 MutexKey，提交 `ee04335fd9ad7673bcc237fb42617c9942071501`。
- [x] SiteCreator `lib/easyadmin` 固定到 PR #5 合并版本。
- [x] EasyAdmin main CI 和合并分支清理工作流通过。

### PR #6 功能验收及文档整理
- 当前 PR HEAD 已加入 `internal/agenttask/persisted_integration_test.go`。
- 真实 EasyAdmin PersistedCenter、SQLStore 和 SQLite 已用于集成测试。
- 基准 HEAD `36bdf2ccac9a7c615c7d75167e62f014aa58e425` 的 CI #51024349341 全部通过。
- 后续中文化文档提交会产生新 HEAD，必须重新检查最新 HEAD 的 Go 和三个 lint Job，旧结果不能复用。

## 三、P0 已完成

- [x] 通用 Agent-driven Digital Experience Engineering Platform 产品边界。
- [x] Go Modular Monolith 和唯一 Composition Root。
- [x] 单向依赖分层及架构依赖测试。
- [x] 独立 `lib/agent`、`lib/experience` Go Module 和版本化契约。
- [x] Experience Kind/Channel/Capability 模型和 Factory 只读接口。
- [x] EasyAdmin 集成、不可变 Submodule 固定版本和 CI/CD。
- [x] 平台工程文档、路线图、P1–P7 配对计划。
- [x] Jianye 初步公开网站审计和候选 Blueprint。

## 四、P1 当前实现与缺口

已实现并有自动化覆盖：
- Executor/Registry/Lease/Timeout/Cancel/Supervisor；
- Agent Profile/Session/Event/Checkpoint/Handoff；
- SQLite Store、事务化 Event Sequence、Replay、Checkpoint/Handoff；
- Tool Registry、JSON Schema、Dispatcher、Scope、Fail-closed Policy Port、Idempotency 和 Audit；
- Task Center Adapter、TaskLink、Context 校验、Submit Hook、Event Sink、Cancel 和终态处理；
- 真实 PersistedCenter/SQLite 的执行、同 Session 互斥、不同 Session 并发、取消和中断恢复测试。

仍需完成：
- [ ] 生产级 Project/Resource Permission Policy Adapter。
- [ ] 持久化一次性 Approval Verifier。
- [ ] 至少一个真实 Provider/Executor Adapter。
- [ ] 认证后的项目级 Run Submit/Application Service。
- [ ] 更完整的 Task Center Timeout、队列饱和、Worker 启停和 Crash Window 测试。
- [ ] Task/TaskLink/Agent Event 最终状态对账。
- [ ] ToolExecution 标准 Event 和大输出/Checkpoint 策略。
- [ ] MCP Adapter 及 HTTP/MCP Parity 测试。

生产 Policy/Approval 接入前，变更型、外部和破坏性 Tool 必须保持关闭。

## 五、P2–P7 状态

| 阶段 | 范围 | 状态 |
|---|---|---|
| P2 | 多源 Discovery、安全网站扫描、不可变 Evidence | 有计划，未实现 |
| P3 | Blueprint、Journey、IA、Design System 和审批 | 有计划，未实现 |
| P4 | CMS、Content Revision、Asset 权利/来源、Catalog/Inquiry | 有计划，未实现 |
| P5 | No-build Runtime、Component Registry、原生 ESM Editor | 有计划，未实现 |
| P6 | Connector、质量评估、Release、Deploy、Rollback | 有计划，未实现 |
| P7 | Solution Pack、Jianye B2B Pack、第二种 Experience | 有计划，未实现 |

## 六、后续智能体恢复顺序

README → STATUS → FEATURE_ACCEPTANCE → BRANCHES → WORK_LOG → TODO → 计划目录宪法 → REVIEW → P1 对应 DESIGN/IMPL/STEP。

新工作从 main 开始。PR 合并后必须复验 main CI、更新交接文档并确认自动清理源分支。

## 七、需要人类提供的输入

- Jianye 业务方确认产品单位、测量依据、MOQ、寄样规则、声明和证书。
- 确认照片、Logo、文章和证书素材的复用权利。
- Production 发布、DNS/域名变更、凭证披露和破坏性操作需要明确授权。
- 仓库管理员确认 main Branch Protection 将 `go` 和全部 `lint` 设为 Required Checks。
