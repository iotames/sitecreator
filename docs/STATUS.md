# SiteCreator 当前项目状态

**状态日期**：2026-12-23（UTC）
**默认分支**：`main`
**当前 main**：以 `origin/main` 最新提交为准（本次交接提交基于 P2 合并提交 `d3437836efa0a422f570425d2bdad873f6a81701`）
**P0 平台合并提交**：`4526848ccaa90e56c763be1cb44233df67db7ccd`
**PR #6 文档与验收合并提交**：`e581ba4703e254d7d053388abeb758893194a806`
**PR #7 环境交接合并提交**：`64e8d41b90e93ca9d35691866d0582b2ecc93ae1`
**P2 合并提交**：`d3437836efa0a422f570425d2bdad873f6a81701`
**当前阶段**：P2 参考站点采集/分析/站点实例生成链收敛；P1 生产治理继续推进

## 一、总体结论

P0 平台基础、P1 Agent Runtime 初始实现、中文工程文档、REVIEW 规范、功能验收台账、环境切换交接记录和 P2 采集/分析/站点实例初版均已合并到 main。当前仓库不依赖任何智能体功能分支才能恢复工程现场。

P1 尚未完成生产级端到端验收。真实 EasyAdmin PersistedCenter + SQLite 集成测试已补充并通过，但测试执行器仍是 Test Double；生产 Policy/Approval、真实 Provider Executor、认证项目级入口、MCP 和更完整的故障恢复仍需实施。

2026-12-23 已实现并实跑 P2 首条可验证链路：`lib/capture` 采集参考站点，`lib/analysis` 生成 `analysis.json`/`blueprint.json`，`lib/rendering` 生成独立 `templates/content/static/dist` 站点实例。Jianye 采集目录产出 20 页、72 个区块、8 类结构组件；站点实例生成 20 条路由、157 个引用媒体并完成静态预览。该链路已合入 main，CMS 内容持久化、模板热重载、编辑器、质量门禁与发布回滚仍未实现。

仓库规则已调整为允许本地完整门禁通过后直接推送 main，PR 作为可选协作方式；强推保护、REVIEW、完整 `make ci`/lint 和推送后 main CI 核对继续保留。SQLite 并发集成测试锁冲突已通过 DSN `_txlock=immediate` 修复。

## 二、合并与 CI 证据

### SiteCreator
- [x] [PR #1](https://github.com/iotames/sitecreator/pull/1) — 平台基础及 Agent Runtime 初始实现；合并提交 `4526848ccaa90e56c763be1cb44233df67db7ccd`。
- [x] [PR #6](https://github.com/iotames/sitecreator/pull/6) — REVIEW、全仓 Markdown 中文化、功能验收台账和真实 Task Center/SQLite 集成测试；合并提交 `e581ba4703e254d7d053388abeb758893194a806`。
- [x] [PR #7](https://github.com/iotames/sitecreator/pull/7) — 环境切换交接记录 `docs/HANDOFF.md`；合并提交 `64e8d41b90e93ca9d35691866d0582b2ecc93ae1`。
- [x] PR #6 精确 HEAD `4286101cd7cce0aa43d602068dd207b62a502c16` 的 Go 和三个 lint Job 全部通过：[CI #51026078340](https://github.com/iotames/sitecreator/actions/runs/51026078340)。
- [x] PR #6 合并后 main CI 通过：[运行 #51026611325](https://github.com/iotames/sitecreator/actions/runs/51026611325)。
- [x] PR #7 合并后 main CI 通过：[运行 #51027144428](https://github.com/iotames/sitecreator/actions/runs/51027144428)，Go、根模块 lint、Agent lint、Experience lint 全部成功。
- [x] PR #6、#7 源分支已由自动清理工作流删除；PR #7 后的清理运行成功：[运行 #51027144399](https://github.com/iotames/sitecreator/actions/runs/51027144399)。
- [x] P2 采集/分析/站点实例生成链直接合入 main：合并提交 `d3437836efa0a422f570425d2bdad873f6a81701`；规则修订与 SQLite 测试锁修复一并合入，功能分支已删除。
- [x] 本轮本地完整 `make ci`（`CGO_ENABLED=1`）在 `e6ec31912de5f9dffc241b4d7ac4848d76688fab` 通过；远端 main CI 以 GitHub Actions 对当前精确提交的结果为准。

### EasyAdmin 基础设施
- [x] [PR #4](https://github.com/iotames/easyadmin/pull/4)：Context-aware DB/Task Hook 和模块 SQL 注册，合并提交 `17744e75bb63af0292fd1a322dd48d7dd5e29fe2`。
- [x] [PR #5](https://github.com/iotames/easyadmin/pull/5)：每次任务提交独立 MutexKey，合并提交 `ee04335fd9ad7673bcc237fb42617c9942071501`。
- [x] SiteCreator `lib/easyadmin` 固定到 PR #5 合并版本。
- [x] EasyAdmin main CI 和合并分支清理工作流通过。

## 三、P0 已完成

- [x] 通用 Agent-driven Digital Experience Engineering Platform 产品边界。
- [x] Go Modular Monolith 和唯一 Composition Root。
- [x] 单向依赖分层及架构依赖测试。
- [x] 独立 `lib/agent`、`lib/experience` Go Module 和版本化契约。
- [x] Experience Kind/Channel/Capability 模型和 Factory 只读接口。
- [x] EasyAdmin 集成、独立仓库同步、`lib.lock` 基线和 CI/CD。
- [x] 平台工程文档、路线图、P1–P7 配对计划。
- [x] Jianye 初步公开网站审计和候选 Blueprint。
- [x] `docs/plan/REVIEW.md`、`docs/plan/FEATURE_ACCEPTANCE.md` 和 `docs/HANDOFF.md` 已进入 main。

## 四、P1 当前实现与缺口

已实现并通过自动化门禁：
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
| P2 | 参考站点采集（HTTP/浏览器渲染）、结构分析、站点实例生成 | 初版已合入 main：采集、分析、通用 Blueprint 初版、独立站点实例与静态预览已实跑 Jianye；CMS 与编辑器未接入 |
| P3 | Blueprint、Journey、IA、Design System 和审批 | `lib/analysis` 已输出路由/组件/设计令牌/内容类型 Blueprint 初版；Audience/Journey/Diff/Approval 未实现 |
| P4 | CMS、Content Revision、Asset 权利/来源、Catalog/Inquiry | 有计划，未实现 |
| P5 | No-build Runtime、Component Registry、原生 ESM Editor | `lib/rendering` 已实现免编译 Go 模板渲染与静态输出；热重载、Component Registry 和 Editor 未实现 |
| P6 | Connector、质量评估、Release、Deploy、Rollback | 有计划，未实现 |
| P7 | Solution Pack、Jianye B2B Pack、第二种 Experience | 有计划，未实现 |

## 六、交接入口

新智能体从 main 恢复现场，按顺序阅读：
1. `README.md`
2. `docs/HANDOFF.md`
3. `docs/STATUS.md`
4. `docs/plan/TODO.md`
5. `docs/plan/FEATURE_ACCEPTANCE.md`
6. `docs/BRANCHES.md`
7. `docs/WORK_LOG.md`
8. `docs/plan/README.md` 和 `docs/plan/REVIEW.md`
9. P1 对应 DESIGN_PLAN/IMPL_PLAN/STEP

新工作从最新 main 开始。合入 main 后必须复验精确提交的 main CI、更新交接文档；使用 PR 时确认自动清理源分支，直接推送时确认不遗留临时功能分支。

## 七、需要人类提供的输入

- Jianye 业务方确认产品单位、测量依据、MOQ、寄样规则、声明和证书。
- 确认照片、Logo、文章和证书素材的复用权利。
- Production 发布、DNS/域名变更、凭证披露和破坏性操作需要明确授权。
- 仓库管理员确认 main 的强推保护和 CI 检查策略；main 允许直接推送，PR 为可选方式。
