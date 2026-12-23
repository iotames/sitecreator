# SiteCreator 主分支执行 TODO 与交接

**项目状态**：进行中。P0 平台基础和 P2 采集/分析/站点实例初版已合并到 main；P1 生产治理继续推进，P2 后续接入 EasyAdmin CMS 与受控管理 API 须在权限、审批和认证入口完成后展开。

新智能体必须从 main 和仓库文档恢复现场，不得依赖聊天记录或已删除分支。

## §0 恢复协议

1. 阅读 `README.md`、`docs/HANDOFF.md`、`docs/STATUS.md`、`docs/BRANCHES.md`、本文件和 `docs/plan/README.md`。
2. 核验当前 main SHA、EasyAdmin 的 `lib.lock` 记录、最新 main CI、远端分支和开放 PR。
3. 阅读 P1 设计/实施配对文档及依赖顺序中的第一个未完成 STEP。
4. 仅在需要隔离时从 main 创建聚焦分支；使用分支时必须带 `docs/plan/README.md` 和最新交接 TODO。可直接在 main 上完成本地验证后推送。
5. 实施并补齐测试，更新 STEP、本 TODO、STATUS 和 WORK_LOG；运行 `make ci` 及全部 lint。
6. 合入 main 前完成 REVIEW、Go 完整门禁和全部 lint；使用 PR 时校验精确 PR HEAD，直接推送时校验本地待推送 HEAD。
7. 合入 main 后验证精确提交的 main CI，更新状态/验收/台账/日志；使用 PR 时确认自动清理工作流删除源分支，直接推送时确认不遗留临时分支。
8. 按下一个依赖 STEP 继续，不得多个分支同时推进同一个切片。

## §1 当前状态

| 项目 | 状态 | 证据/下一步 |
|---|---|---|
| P0 平台基础 | 已合并 | PR #1，Commit `4526848ccaa90e56c763be1cb44233df67db7ccd` |
| 文档/验收/中文化 | 已合并 | PR #6，Commit `e581ba4703e254d7d053388abeb758893194a806` |
| 环境切换交接 | 已合并 | PR #7，Commit `64e8d41b90e93ca9d35691866d0582b2ecc93ae1`；`docs/HANDOFF.md` |
| 历史 main CI（PR #7 后） | 通过 | 运行 [#51027144428](https://github.com/iotames/sitecreator/actions/runs/51027144428)，Go 和三个 lint Job 全部成功 |
| PR #6 真实 Task Center 测试 | 通过 | 精确 PR HEAD CI [#51026078340](https://github.com/iotames/sitecreator/actions/runs/51026078340) |
| 合并分支清理 | 通过 | PR #7 后清理运行 [#51027144399](https://github.com/iotames/sitecreator/actions/runs/51027144399) |
| P2 采集/分析/站点实例初版 | 已合并 | 直接合入 main，合并提交 `d3437836efa0a422f570425d2bdad873f6a81701`；功能分支已删除 |
| 智能体未合并功能分支 | 无 | 原 `feat/p2-capture-analysis-sitegen` 已合并并删除本地与远端分支 |
| SQLite 并发测试锁 | 已修复 | DSN 增加 `_txlock=immediate`；30 次压力复跑与完整 `make ci` 通过 |
| 当前 main CI | 以精确 HEAD 为准 | 推送后在 GitHub Actions 核对 Go 和全部 lint；本轮本地 `make ci` 在 `e6ec319` 通过 |
| P2 参考站点采集 | 已实现 | `lib/capture`，Jianye 实采 20 页/600 资源（598 成功） |
| P2 结构分析与 Blueprint | 已实现初版 | `lib/analysis`，Jianye 20 页、72 区块、7 内容类型 |
| P2 独立站点实例 | 已实现初版 | `lib/rendering`，20 条路由、157 个引用媒体、Go 模板与静态预览 |

## §2 P1 剩余实施顺序

| 顺序 | 工作项 | 状态 | 验收要求 |
|---|---|---|---|
| P1-A | Project/Resource Permission Policy Adapter 和一次性 Approval Verifier | 未实现 | Allow/Deny/Error、Action Digest、Expiry、Replay、并发和审计；Fail-closed |
| P1-B | 真实 PersistedCenter + SQLite 任务集成深化 | 核心场景通过 | 已覆盖提交/执行、TaskLink/Event、同 Session 互斥、跨 Session 并发、取消和中断恢复；补 Timeout、队列饱和、Worker 启停和更多 Crash Window |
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
- 真实 EasyAdmin PersistedCenter + SQLStore + SQLite 集成测试；注意 Executor 仍是 Test Double，不代表真实 Provider 已验收。

## §4 P2–P7 顺序

| 阶段 | 主要工作 | 开始条件 |
|---|---|---|
| P2 采集与结构分析 | 参考站点采集（HTTP + 浏览器渲染，HTML/CSS/JS/图片/字体落盘）、页面/组件/设计令牌/内容模型分析、Blueprint 与站点实例生成链 | P1 验收通过 |
| P3 Blueprint | Schema/Version、Audience/Journey/IA、Design System、集成/质量需求、Diff/Review/Approval | P2 来源覆盖审查完成 |
| P4 CMS | Content Type/Entry/Revision/关系、Asset 权利/来源、本地化、Editorial、Fabric Catalog/Inquiry | P3 Blueprint 获批 |
| P5 Runtime | Runtime Manifest/Route、Go Template 热重载、Component Registry、原生 ESM Editor、共享 Renderer | P4 Content Contract 稳定 |
| P6 Quality/Release | Connector、Webhook/Sync、功能/视觉/无障碍/数据/安全/SEO 验收、不可变 Release、Deploy/Rollback | P5 Preview/Production 一致 |
| P7 Solution Pack | Pack Registry、Jianye B2B Catalog/Inquiry Pack、第二种 Experience、Pack Upgrade | P6 Release 可复现 |

各阶段 STEP 的详细顺序见对应 `Pn_*_IMPL_PLAN.md` 和子目录 STEP 文件。

## §5 Jianye 试点

已完成：`lib/capture` 采集器与 `capture` 子命令（HTTP + 浏览器渲染 + 显式代理）；`lib/analysis` 结构分析与 `blueprint.json`；`lib/rendering` 独立站点实例、Go `html/template` 模板、结构化内容 JSON、CSS/原生 ESM 与 `dist/` 静态预览；Jianye 20 页实采、72 区块分析和 20 条路由生成均已跑通。

未完成：站点实例接入 EasyAdmin CMS 与受控管理 API、内容 Revision/发布、Asset 权利状态流转、模板开发热重载、Visual Editor、浏览器视觉/无障碍验收、不可变 Release 与发布回滚、素材授权和业务事实确认。

不得虚构产品单位、证书有效性、测试结果、商业承诺、性能指标或素材使用权。

## §6 分支规则

- 使用功能分支时必须包含 `docs/plan/README.md` 和最新交接 TODO；同一实施切片只保留一个活动实现分支，不得遗留未合并分支。
- main 允许直接推送；PR 为可选协作方式。
- 合入 main 前执行 REVIEW、Go 完整门禁和全部 lint。
- 合入 main 后验证精确提交的 main CI，更新 STATUS/TODO/WORK_LOG/BRANCHES；使用 PR 时确认清理工作流删除源分支，直接推送时确认不遗留临时分支。
- 自动清理只删除 Merge Commit 已进入默认分支、无开放 PR 引用且 SHA 校验通过的分支；保护 main 和 Dependabot。
- Production Publish、DNS、Secret 披露和破坏性操作必须明确授权。

## §7 进度记录

| 日期（UTC） | 结果 |
|---|---|
| 2026-12-22 | PR #1 平台基础、PR #6 中文/验收、PR #7 环境交接均已合并 main。 |
| 2026-12-22 | PR #6 精确 HEAD Go 和三个 lint Job 通过；真实 PersistedCenter/SQLite 集成测试纳入验收。 |
| 2026-12-22 | PR #7 后 main CI #51027144428 通过；清理 #51027144399 成功，已合并功能分支均已删除。 |
| 2026-12-23 | 实现 `lib/capture` 采集器与 `sitecreator capture`（HTTP、无头浏览器 CDP、资源流补抓、显式代理）；Jianye 首轮实采 20 页、600 资源、598 成功。 |
| 2026-12-23 | 实现 `lib/analysis`、`lib/rendering` 与 `analyze`/`generate` 子命令；Jianye 生成 72 区块、7 内容类型、20 条路由和 157 个引用媒体的独立站点实例与静态预览。 |
| 2026-12-23 | 取消禁止直推 main / 强制 PR 规则；P2 分支以 `d343783` 合入 main；修复 SQLite 集成测试事务锁，更新交接并清理功能分支。 |
