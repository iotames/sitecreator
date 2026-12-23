# 已合并功能测试与验收台账

**状态日期**：2026-12-23
**当前 main 验收基线**：以 `origin/main` 最新提交为准；P2 合并提交 `d3437836efa0a422f570425d2bdad873f6a81701`
**PR #6 测试代码 HEAD**：`4286101cd7cce0aa43d602068dd207b62a502c16`
**PR #6 CI**：[运行 #51026078340](https://github.com/iotames/sitecreator/actions/runs/51026078340)，Go 和三个 lint Job 全部通过。
**历史 main CI（PR #7 后）**：[运行 #51027144428](https://github.com/iotames/sitecreator/actions/runs/51027144428)，Go 和三个 lint Job 全部通过。
**本轮本地完整门禁**：`e6ec31912de5f9dffc241b4d7ac4848d76688fab` 上以 `CGO_ENABLED=1` 执行 `make ci` 全部通过；远端 main CI 以 GitHub Actions 对当前精确提交的结果为准。

本文区分自动化门禁、单元测试、模拟依赖测试、真实集成测试和业务/生产验收。不能把“代码合并”“CI 全绿”直接等同于完整功能交付。

## 一、状态定义

| 状态 | 含义 |
|---|---|
| 自动化验收通过 | 有可重复测试，精确 Commit 的 CI 通过 |
| 部分验收 | 有部分测试或模拟依赖测试，真实集成/业务流程仍不完整 |
| 未验收 | 缺少充分测试或真实运行证据 |
| 未实现 | 当前代码中没有对应实现 |
| 不适用 | 已确认不属于当前产品范围 |

## 二、统一 CI 证据

历史 main `64e8d41b90e93ca9d35691866d0582b2ecc93ae1` 的 CI #51027144428 全部成功（保留为历史证据）：

| Job | 结果 | 覆盖 |
|---|---|---|
| `go` | 通过 | gofmt、Go Module tidy/verify、vet、所有单测/集成测试、Race Detector、生产构建、差异空白检查（当时另含 EasyAdmin 版本门禁，现已改为独立克隆 + `make lib`） |
| `lint (.)` | 通过 | 根 Go Module |
| `lint (lib/agent)` | 通过 | Agent 嵌套 Go Module |
| `lint (lib/experience)` | 通过 | Experience 嵌套 Go Module |

PR #6 的精确测试代码 HEAD `4286101` 亦通过 Go 和全部 lint，CI 为 #51026078340。P2 分支 `e6ec319` 在合入 main 前已完成完整本地 `make ci`（格式、模块元数据、依赖校验、vet、测试、Race Detector、构建和差异检查）。每次新提交必须重新执行当前 SHA 的门禁，旧 SHA 绿色结果不能复用。

## 三、功能验收矩阵

| 功能 | 主要实现 | 测试/证据 | 结论 | 未覆盖项 |
|---|---|---|---|---|
| Factory 模块注册/路由 | `apps/factory/module.go` | `TestFactoryModuleRegistersPlatformRoutes` | 自动化通过 | 完整应用启动后的路由/权限集成 |
| 平台状态只读接口 | Factory | `TestFactoryStatusHandlerIdentifiesGeneralPlatform` | 自动化通过 | 实际依赖健康信息尚未接入 |
| Agent Tool 目录 | Factory、`lib/agent` | Registry 测试 | 自动化通过（目录基础） | 默认 Registry 为空，生产 Tool 未装配 |
| Executor 目录 | Factory | `TestExecutorDiscoveryEndpointReturnsDeclaredCapabilities` | 自动化通过（目录基础） | 未注册真实 Provider |
| Experience Kind 目录 | `lib/experience` | Catalog/Determinism 测试 | 自动化通过 | 不代表所有体验形态都已可构建 |
| Blueprint 基础模型 | `lib/experience` | Validation/Unknown Model 测试 | 自动化通过（基础模型） | 完整 Schema/版本/Diff/Approval 属于 P3 |
| Executor Registry/Lease | `lib/agent` | 注册、并发、取消、Timeout 测试 | 自动化通过（模拟 Executor） | 真实 Provider/进程边界 |
| Executor Supervisor | `lib/agent` | 启动回滚、Ready、逆序关闭测试 | 自动化通过（生命周期模拟） | 真实 Provider 启停/健康检查 |
| Agent Session/Event/Checkpoint/Handoff | `internal/agentstore` | SQLite 并发追加、重开/Replay、事务回滚、Checkpoint/Handoff | 自动化通过（SQLite Store） | 完整生产数据库和应用生命周期 |
| Tool Registry/JSON Schema | `lib/agent`、`internal/toolvalidation` | 权限声明、危险 Effect、Schema 边界测试 | 自动化通过（校验层） | 真实 Tool 契约、Fuzz/Property |
| Tool Dispatcher | `internal/tooldispatch` | Allow/Deny、Scope、Approval Contract、Idempotency、Policy 故障 | 自动化通过（注入式依赖） | 真实 Policy/Approval Adapter 尚未连接 |
| Tool/Policy 持久化 | `internal/agentstore` | Reservation、Replay、状态迁移、敏感信息和项目隔离 | 自动化通过（SQLite Repository） | 真实外部副作用对账、审计 UI |
| TaskLink Repository | `internal/agentstore` | 同 Session 活动约束、中断任务恢复 | 自动化通过（Store 层） | 与真实生产 Provider 联动 |
| Fake Task Center 适配测试 | `internal/agenttask/service_test.go` | Submit Hook、TaskLink、执行事件、取消和上下文校验 | 自动化通过（模拟依赖） | 不能单独证明真实 Task Center |
| 真实 Agent Run/Task Center | `internal/agenttask/persisted_integration_test.go` | EasyAdmin PersistedCenter + SQLStore + 持久化 SQLite；真实 Worker 执行 | 自动化集成验收通过 | 真实 Provider、队列饱和和更多 Crash Window |
| TaskLink/Event 状态收敛 | 同上 | 成功、取消、中断恢复后读取 Task、TaskLink 和 Event | 所覆盖场景通过 | Timeout、Worker 关闭窗口和更广故障注入 |
| 同 Session 互斥/跨 Session 并发 | SiteCreator + EasyAdmin MutexKey | 真实集成测试：同 Session 第二次提交拒绝，不同 Session 同时启动 | 自动化集成验收通过 | 多 Worker 压力和队列饱和 |
| 架构依赖方向 | `internal/archtest` | `TestDependencyDirection` 等 | 自动化通过 | 不代替运行态授权和数据边界 |
| CI 质量门禁 | Workflow/Makefile | 历史 main CI #51027144428；P2 收尾本地完整 `make ci` 与 GitHub Actions 主线检查 | 自动化通过 | 强推保护仍需管理员确认；main 允许直接推送，PR 可选 |
| 合并分支自动清理 | `.github/workflows/branch-cleanup.yml` | SiteCreator #51027144399、EasyAdmin 清理运行；P2 功能分支人工核验删除 | 自动化通过 | Dependabot 不属于清理目标；直推 main 不留临时功能分支 |
| CMS | 尚未实现 | 无 | 未实现 | P4 |
| Dynamic Template Runtime | 尚未实现 | 无 | 未实现 | P5 |
| 原生 ESM Visual Editor | 尚未实现 | 无 | 未实现 | P5 |
| 参考站点采集器 | `lib/capture`、`cmd/sitecreator capture` | HTTP/浏览器 Fixture、WebSocket 帧、CLI 参数测试；Jianye 实采 20 页/600 资源（598 成功） | 自动化与实采通过 | 采集范围仍由限额决定 | P2 |
| 结构分析与 Blueprint 初版 | `lib/analysis`、`cmd/sitecreator analyze` | Fixture 单测；Jianye 20 页、72 区块、8 类组件、7 个内容类型 | 自动化与实采通过 | Audience/Journey/Diff/Approval 未实现 | P2–P3 |
| 独立站点实例生成 | `lib/rendering`、`cmd/sitecreator generate` | Fixture 生成/渲染测试；Jianye 20 条路由、157 个媒体、`dist/` 静态预览 | 自动化与实采通过 | 未接入 CMS、热重载、Visual Editor 或 Release | P5 初版 |
| Jianye 完整仿站/正式发布 | 尚未实现 | 已跑通采集 → 分析 → 站点实例；CMS/Editor/质量与发布未接入 | 未验收 | CMS 内容编辑、素材授权、业务事实确认和 Production Release | P2–P7 |

## 四、真实 Task Center 集成测试覆盖

文件：`internal/agenttask/persisted_integration_test.go`。

测试环境使用真实 EasyAdmin：
- `db.Open("sqlite", ...)` 创建持久化 SQLite 文件数据库；
- 应用 EasyAdmin Task/Task Log DDL；
- 使用真实 `easytasks.SQLStore`；
- 创建真实 `easytasks.PersistedCenter`；
- 注册 SiteCreator Agent Run Handler；
- 使用 Executor Test Double 验证 Task Center 与 Agent 业务状态的集成。

已覆盖 Run 提交/真实 Worker 执行、Task/TaskLink/Event 终态、同 Session 重复提交拒绝及无孤立 Task、不同 Session 并发、取消，以及 Pending/Running Task 和 TaskLink 中断恢复。2026-12-23 修复 SQLite 并发集成测试的延迟事务锁升级冲突：DSN 增加 `_txlock=immediate`，目标用例连续 30 次复跑及完整 `make ci` 通过。

这是**真实 Task Center/数据库集成测试**，但 Executor 仍是测试替身，不能宣称真实模型 Provider 已通过。

## 五、P1 仍未完成的生产验收

1. **Policy/Approval**：接入真实 Project/Resource Permission Adapter 和一次性 Approval Verifier；测试策略拒绝、不可用、过期、重放、并发批准和 Digest 不匹配。
2. **Provider Executor**：实现受控真实 Adapter；测试进程/API 生命周期、断连、重连、Timeout、Cancel、输出上限和 Secret Redaction。
3. **认证入口**：建立可信 Project/Actor/Resource Scope，不从模型参数接受身份。
4. **故障窗口**：在 Task 创建、TaskLink Prepare、Executor 调用、终态 Event、TaskLink 迁移和 Worker 关闭窗口注入故障。
5. **恢复一致性**：重启后核对 EasyAdmin Task、SiteCreator TaskLink 和 Agent Event；未知外部副作用禁止盲目重放。
6. **MCP Parity**：MCP/HTTP 共用 Application Service/Dispatcher，验证权限、审计、幂等和 Task 行为一致。
7. **真实浏览器体验**：CMS、Editor、Preview 和发布 UI 必须具备浏览器功能、视觉、响应式和无障碍测试；API/DOM 单测不能替代交互验收。

## 六、验收记录规则

- 每项通过均绑定精确 Commit SHA、命令、环境和实际结果。
- 单元测试只证明单元逻辑；Fake 依赖只证明适配逻辑；集成测试必须使用真实被测组件或明确测试环境。
- 未实现写“未实现”，无证据写“未验收”，不得使用“基本完成”代替。
- 新 Commit 必须重新执行门禁；旧 SHA 绿色结果不能复用。
- 本台账是功能事实与验收证据索引，不替代各阶段 DESIGN_PLAN/IMPL_PLAN/STEP。
