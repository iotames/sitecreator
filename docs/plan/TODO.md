# SiteCreator 主分支执行 TODO 与交接

**项目状态**：进行中。P0 平台基础已合并；当前实施重点为 P1 Agent Runtime 与治理验收。

新智能体必须从 main 和仓库文档恢复现场，不得依赖聊天记录或已删除分支。

## §0 恢复协议

1. 阅读 `docs/STATUS.md`、`docs/BRANCHES.md`、本文件和 `docs/plan/README.md`。
2. 核验当前 main SHA、Submodule SHA、最新 main CI 和开放 PR。
3. 阅读 P1 设计/实施配对文档及依赖顺序中的第一个未完成 STEP。
4. 仅在一个连贯实施切片需要隔离时，从 main 创建一个聚焦分支；每个新分支必须带 `docs/plan/README.md` 和最新交接 TODO。
5. 实施并补齐测试，更新 STEP、本 TODO、STATUS 和 WORK_LOG；运行 `make ci` 及全部 lint。
6. 仅合并精确 HEAD 通过 Go/全部 lint 并完成 REVIEW 的 PR。
7. 合并后验证 main CI，更新状态/验收/台账/日志，确认自动清理工作流删除源分支。
8. 按下一个依赖 STEP 继续，不得多个分支同时推进同一个切片。

## §1 当前状态

| 项目 | 状态 | 证据/下一步 |
|---|---|---|
| P0 平台基础 | 已合并 | PR #1，Commit `4526848ccaa90e56c763be1cb44233df67db7ccd` |
| EasyAdmin 地基 PR #4/#5 | 已合并 | `17744e75` / `ee04335`，SiteCreator Submodule 固定版本 |
| Agent Runtime 基础 | 已合并 | Executor/Session/Event/Checkpoint/Handoff/Tool Dispatcher/TaskLink |
| 真实 Task Center 集成测试 | 已实现，初轮通过 | PR #6 的 `internal/agenttask/persisted_integration_test.go`，真实 PersistedCenter + SQLite |
| 中文文档与 REVIEW | PR #6 中 | 架构、数据模型、Jianye 审计和各阶段计划统一中文；`docs/plan/REVIEW.md` 为审查准则 |
| 功能验收台账 | PR #6 中 | `docs/plan/FEATURE_ACCEPTANCE.md` |
| PR #6 基准 CI | 通过 | HEAD `36bdf2ccac9a7c615c7d75167e62f014aa58e425`，运行 #51024349341；后续文档提交须在最新 HEAD 重新验证 |
| 自动分支清理 | 已启用 | SiteCreator/EasyAdmin 均有 `.github/workflows/branch-cleanup.yml` |

## §2 P1 剩余实施顺序

| 顺序 | 工作项 | 状态 | 验收要求 |
|---|---|---|---|
| P1-A | Project/Resource Permission Policy Adapter 和一次性 Approval Verifier | 未实现 | Allow/Deny/Error、Action Digest、Expiry、Replay、并发和审计；Fail-closed |
| P1-B | 真实 PersistedCenter + SQLite 任务集成 | 已有核心集成覆盖 | 已覆盖提交/执行、TaskLink/Event、同 Session 互斥、跨 Session 并发、取消和中断恢复；补充 Timeout、队列饱和、更多 Crash Window 和 Worker 启停集成 |
| P1-C | 真实 Provider/Executor Adapter | 未实现 | 进程/API 生命周期、凭证引用、健康检查、超时/取消、断连、输出限制和脱敏 |
| P1-D | 认证后的项目级 Application Service/HTTP 入口 | 未实现 | 身份绑定、跨 Project 隔离、Session 生命周期和 Run Submit 授权 |
| P1-E | ToolExecution 标准 Event 和大输出/Checkpoint 策略 | 部分设计 | 事件顺序、Payload 限额、脱敏、持久化引用和重启 Replay |
| P1-F | MCP Adapter | 待实施 | 依赖 P1-A 至 P1-D；HTTP/MCP 权限、审计、幂等和 Task Parity |

真实 Policy/Approval Adapter 接入前，所有变更型、外部及破坏性 Agent Tool 必须关闭。通用 Task Center Retry 继续禁用，直到应用层 Retry 创建新的 Run ID、Request Event、TaskLink 和 Task Record。

## §3 P1 已实现的代码基础

- Provider-neutral Executor/Registry/Lease/Timeout/Cancel/Lifecycle Supervisor。
- Agent Profile、Session、Event、Checkpoint、Handoff。
- SQLite Store、事务化 Event Sequence、Replay、Checkpoint 和 Handoff。
- Tool Dispatcher、严格 JSON Schema、可信 Run Scope、Fail-closed Policy Port、幂等预留及 Tool/Policy 持久化。
- EasyAdmin Task Center Adapter、TaskLink、Task Context 校验、取消、Event Sink 和终态迁移。
- 项目+Session MutexKey；不同 Session 可并发，同一 Session 不可重叠。

## §4 P2–P7 顺序

| 阶段 | 主要工作 | 开始条件 |
|---|---|---|
| P2 Discovery | Source Registry、SSRF/DNS/Redirect 安全、受限 Crawl、浏览器采集、不可变 Evidence、Jianye 全量审计 | P1 验收通过 |
| P3 Blueprint | Schema/Version、Audience/Journey/IA、Design System、集成/质量需求、Diff/Review/Approval | P2 来源覆盖审查完成 |
| P4 CMS | Content Type/Entry/Revision/关系、Asset 权利/来源、本地化、Editorial、Fabric Catalog/Inquiry | P3 Blueprint 获批 |
| P5 Runtime | Runtime Manifest/Route、Go Template 热重载、Component Registry、原生 ESM Editor、共享 Renderer | P4 Content Contract 稳定 |
| P6 Quality/Release | Connector、Webhook/Sync、功能/视觉/无障碍/数据/安全/SEO 验收、不可变 Release、Deploy/Rollback | P5 Preview/Production 一致 |
| P7 Solution Pack | Pack Registry、Jianye B2B Catalog/Inquiry Pack、第二种 Experience、Pack Upgrade | P6 Release 可复现 |

各阶段 STEP 的详细顺序见对应 `Pn_*_IMPL_PLAN.md` 和子目录 STEP 文件。

## §5 Jianye 试点

已完成：初步公开页面审计、抽样路由、主要采购旅程、第一版领域数据需求和候选 Blueprint。

未完成：全量 Route/Pagination Crawl、桌面/移动截图、交互/表单状态、完整产品/素材清单、业务方确认单位/测量依据/MOQ/寄样政策/声明/证书、素材权利、批准后的 Blueprint/Design System、CMS/目录/询盘、Runtime/Editor、功能/视觉/无障碍/安全/SEO/性能验收、不可变 Release 和 Rollback。

不得虚构产品单位、证书有效性、测试结果、商业承诺、性能指标或素材使用权。

## §6 分支规则

- 每个智能体创建的功能分支必须包含 `docs/plan/README.md` 和最新交接 TODO。
- 同一实施切片只保留一个活动实现分支。
- 合并前执行 REVIEW、Go 完整门禁和全部 lint。
- 合并后验证 main CI，更新 STATUS/TODO/WORK_LOG/BRANCHES；确认清理工作流删除源分支。
- 自动清理只删除 Merge Commit 已进入默认分支、无开放 PR 引用且 SHA 校验通过的分支；保护 main 和 Dependabot。
- Production Publish、DNS、Secret 披露和破坏性操作必须明确授权。

## §7 进度记录

| 日期（UTC） | 结果 |
|---|---|
| 2026-12-22 | P0/P1 基础已合并；SiteCreator/EasyAdmin 合并分支清理自动化通过。 |
| 2026-12-22 | 增加真实 PersistedCenter + SQLite 集成测试；HEAD `36bdf2c` 的 Go 和三个 lint Job 通过。 |
| 2026-12-22 | 全仓 Markdown 中文化、REVIEW 规范和功能验收台账进入 PR #6；文档更新后须用最新 HEAD 复验。 |
