# 已合并功能测试与验收台账

状态日期：2026-12-22  
验收基线：SiteCreator 主分支 `7dec43080a3566d3cfb8fe5438a01dd1af44eaac`  
主分支 CI：[运行 #51015853115](https://github.com/iotames/sitecreator/actions/runs/51015853115)

本文记录已经合并到主分支的功能、实际存在的自动化测试、CI 证据和未覆盖的真实运行场景。不得把“代码已合并”“单测通过”或“CI 全绿”混称为完整功能验收。

## 一、验收状态定义

| 状态 | 含义 |
|---|---|
| 自动化验收通过 | 当前主分支有可重复的自动化测试，且精确主分支 CI 通过 |
| 部分验收 | 已有部分自动化测试或模拟依赖测试，但真实集成/用户流程尚未验证 |
| 未验收 | 尚无充分测试或真实运行证据，不能认定功能通过 |
| 未实现 | 当前主分支没有该功能实现 |
| 不适用 | 经产品边界确认，本功能不属于当前交付范围 |

## 二、统一 CI 证据

主分支运行 [#51015853115](https://github.com/iotames/sitecreator/actions/runs/51015853115) 的精确 Commit 为 `7dec43080a3566d3cfb8fe5438a01dd1af44eaac`，以下 Job 全部成功：

| Job | 结果 | 实际执行范围 |
|---|---|---|
| `go` | 通过 | Submodule 固定版本、gofmt、Go Module tidy/verify、vet、单测、Race Detector、生产构建、提交差异空白检查 |
| `lint (.)` | 通过 | 根 Go Module 的 golangci-lint |
| `lint (lib/agent)` | 通过 | Agent 嵌套 Go Module 的 golangci-lint |
| `lint (lib/experience)` | 通过 | Experience 嵌套 Go Module 的 golangci-lint |

该结果证明上述自动化门禁在指定 Commit 上通过，不证明未纳入测试的外部服务、真实 Provider、浏览器 UI 或生产部署场景已经通过。

EasyAdmin 主分支运行 [#51015860915](https://github.com/iotames/easyadmin/actions/runs/51015860915) 的 Go Job 通过。

## 三、已合并功能验收矩阵

| 功能 | 主要实现位置 | 现有测试/证据 | 当前结论 | 未覆盖项 |
|---|---|---|---|---|
| Factory 模块注册与路由 | `apps/factory/module.go` | `TestFactoryModuleRegistersPlatformRoutes` | 自动化验收通过 | 真实 EasyAdmin 应用启动后的路由/权限集成仍需补充 |
| 平台状态只读接口 | `apps/factory/module.go` | `TestFactoryStatusHandlerIdentifiesGeneralPlatform` | 自动化验收通过 | 运行态状态来源与真实依赖健康信息尚未接入 |
| Agent Tool 目录只读接口 | `apps/factory/module.go`、`lib/agent` | 根 CI、Registry 测试 | 自动化验收通过（目录基础） | 当前默认 Registry 为空；真实生产 Tool 装配未完成 |
| Executor 目录只读接口 | `apps/factory/module.go` | `TestExecutorDiscoveryEndpointReturnsDeclaredCapabilities` | 自动化验收通过（目录基础） | 未注册真实 Provider/Executor；不可声称模型任务已可用 |
| Experience Kind 目录 | `lib/experience`、`apps/factory` | `TestExperienceKindCatalogIncludesNonWebsiteExperiences`、`TestBuiltinCatalogIsDeterministicAndGeneral` | 自动化验收通过 | 只完成种类目录和基础 Blueprint 校验，不代表每种体验均可构建 |
| Blueprint 基础模型 | `lib/experience` | `TestBlueprintValidation`、`TestBlueprintRejectsUnknownOrIncompleteModel` | 自动化验收通过（基础模型） | 完整 Blueprint Schema、版本仓库、差异与审批在 P3 |
| Executor Registry | `lib/agent/executor_registry.go` | Registry 注册、元数据校验、快照隔离、并发与取消测试 | 自动化验收通过（抽象/注册层） | 真实执行器协议、进程/API 边界和供应商故障尚未验收 |
| Executor Lease 与超时/取消 | `lib/agent/executor_runtime.go` | `TestExecutorLeaseRun*` | 自动化验收通过（模拟 Executor） | 真实进程退出、Provider 断连、输出脱敏/限额需实测 |
| Executor 生命周期 Supervisor | `lib/agent/executor_supervisor.go` | 启动顺序、就绪失败回滚、逆序关闭和 Stop 重试测试 | 自动化验收通过（生命周期模拟） | 真实 Provider 的启动、健康检查和关闭仍待验收 |
| Agent Session/Event/Checkpoint/Handoff 持久化 | `internal/agentstore`、`lib/agent` | SQLite 并发追加、重启重开、Replay、Checkpoint、Handoff、事务回滚和项目隔离测试 | 自动化验收通过（SQLite Store） | 与真实应用完整启动/关闭及生产数据库目标的集成仍需验证 |
| Tool Registry 与 JSON Schema 校验 | `lib/agent`、`internal/toolvalidation` | Registry 权限/危险 Tool 测试、Schema 输入和边界测试 | 自动化验收通过（校验层） | 面向真实 Tool 的完整业务契约与模糊测试尚待补充 |
| Tool Dispatcher | `internal/tooldispatch` | Allow/Deny、Scope、Approval、Idempotency、敏感结果和策略故障测试 | 自动化验收通过（注入式依赖） | 真实项目授权策略与一次性 Approval Verifier 尚未接入；策略失败应保持拒绝 |
| Tool Execution / Policy Decision 持久化 | `internal/agentstore` | 幂等 Reservation、结果回放、状态迁移、敏感信息和跨项目隔离测试 | 自动化验收通过（SQLite Repository） | 与真实外部 Tool 的副作用对账、审计检索界面尚未验收 |
| Agent TaskLink 持久化 | `internal/agentstore` | 单 Session 活动任务约束、中断任务恢复及事件写入测试 | 自动化验收通过（Store 层） | 与真实 EasyAdmin Worker 的运行态联动仍待验收 |
| Agent Run → EasyAdmin Task Center 适配 | `internal/agenttask` | Submit Hook、TaskLink 创建、Fake TaskCenter 执行、事件、取消和终态单测 | 部分验收 | 尚无真实 PersistedCenter + SQLite Worker 端到端测试；尚未完成重启/故障注入/状态收敛验收 |
| 单 Session 互斥、不同 Session 并发 | EasyAdmin `MutexKey` + SiteCreator SubmitReq | EasyAdmin PR #5 测试、SiteCreator mutex key 传递断言 | 自动化验收通过（互斥键契约） | 真实多 Worker/压力下的并发、队列饱和和取消竞态需集成测试 |
| 架构依赖方向 | `internal/archtest` | `TestDependencyDirection` 等架构测试、根 CI | 自动化验收通过（静态依赖约束） | 运行态权限与数据边界不能由架构测试替代 |
| CI/CD 主分支质量门禁 | `.github/workflows/ci.yml`、`Makefile` | 精确 main CI #51015853115 | 自动化验收通过 | 仓库 Branch Protection 必需检查仍需管理员核实 |
| 合并分支自动清理 | `.github/workflows/branch-cleanup.yml` | SiteCreator 清理 #51015853093；EasyAdmin 清理 #51015861007；合并后分支列表复核 | 自动化验收通过 | Dependabot 分支由 Bot 管理，不属于清理范围 |
| CMS 内容管理 | 尚未实现 | 无 | 未实现 | P4 |
| Dynamic Template Runtime | 尚未实现 | 无 | 未实现 | P5 |
| 原生 ESM 可视化编辑器 | 尚未实现 | 无 | 未实现 | P5 |
| Website Discovery/Crawler | 尚未实现 | 仅有 Jianye 人工初审 | 未实现 | P2 |
| Jianye 完整仿站和正式发布 | 尚未实现 | 初始审计、路由抽样和候选 Blueprint | 未验收 | P2–P7 完整实施、授权素材和业务事实核验 |

## 四、已存在的测试文件

| 测试文件 | 主要验收范围 |
|---|---|
| `apps/factory/module_test.go` | 模块注册、只读状态、Executor 目录、Experience Kind 目录 |
| `internal/agentstore/store_test.go` | Agent 持久化、并发事件、事务、Replay、Checkpoint、Handoff、Tool Audit、TaskLink |
| `internal/agenttask/service_test.go` | Fake TaskCenter 下的任务提交、TaskLink、执行事件、取消和上下文校验 |
| `internal/archtest/dependencies_test.go` | 依赖方向和组合根约束 |
| `internal/tooldispatch/dispatcher_test.go` | Tool 分发、权限策略、Scope、Approval、幂等和失败处理 |
| `internal/toolvalidation/validator_test.go` | JSON Schema 和输入边界校验 |
| `lib/agent/executor_registry_test.go` | Executor 注册、不可变快照、并发租约和取消 |
| `lib/agent/executor_runtime_test.go` | 超时、取消、Lease 释放和运行约束 |
| `lib/agent/executor_supervisor_test.go` | 生命周期启动、就绪失败回滚、逆序关闭和重试 |
| `lib/agent/registry_test.go` | Tool Registry、权限声明、危险 Effect 和注册冻结 |
| `lib/experience/experience_test.go` | Experience Kind 目录及 Blueprint 基础校验 |

## 五、P1 真实运行验收缺口

以下项目必须在 P1 结束前补齐，不能由 Fake 测试或 CI 静态检查替代：

1. **真实 Task Center 集成**：用真实 EasyAdmin PersistedCenter 和持久化 SQLite 执行任务，验证 Prepare/Rollback、重复提交、不同 Session 并发、取消、超时和队列饱和。
2. **崩溃恢复和一致性**：在 Task 创建、TaskLink 创建、Executor 调用、终态事件写入和 TaskLink 终态迁移之间注入故障；重启后验证 EasyAdmin Task、TaskLink 和 Agent Event 一致，且未知外部副作用不会盲目重放。
3. **真实权限与审批**：接入项目/资源级 Policy Adapter 和持久化一次性 Approval Verifier；测试拒绝、策略不可用、过期、重放、并发批准和 Digest 不匹配。
4. **真实 Executor**：实现并注册一个明确受控的 Provider Adapter，验证进程/API 生命周期、超时、取消、断连、重连、输出上限和脱敏。
5. **认证后的服务入口**：实现项目级身份和 Scope 绑定；HTTP 不得从模型参数接受可信 Project/Actor/Resource 身份。
6. **MCP 一致性**：MCP 与 HTTP 使用同一应用服务和 Dispatcher；验证授权、审计、幂等及 Task 行为一致。

## 六、功能验收签署规则

- 一项功能只有达到其验收层级并保留精确测试/运行证据，才可标记为“验收通过”。
- 单测通过只能证明单元逻辑；Fake 依赖测试只能证明适配逻辑；集成测试必须使用真实被测组件或合同明确的测试环境。
- 功能未实现时写“未实现”，没有运行证据时写“未验收”，不得留空或用模糊“基本完成”替代。
- 每次验收记录仓库 Commit SHA、测试命令、实际结果、环境、未覆盖场景和责任模块。
- 代码变更后以新 Commit 重新运行相关门禁；旧 SHA 的绿色结果不得复用。

下一步实施顺序见 `docs/plan/TODO.md`。本台账是功能事实与验收证据索引，不替代对应阶段的设计、实施和 STEP 文档。
