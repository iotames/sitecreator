# SiteCreator 当前项目状态

**状态日期**：2026-12-22（UTC）  
**默认分支**：`main`  
**P0 平台合并提交**：`4526848ccaa90e56c763be1cb44233df67db7ccd`  
**当前 main**：`7dec43080a3566d3cfb8fe5438a01dd1af44eaac`  
**当前阶段**：P1 — Agent Runtime 与治理

## 一、总体结论

SiteCreator P0 平台基础已合并到 `main`。平台实现、Agent Runtime 基础代码、测试、Jianye 初步审计和分期计划均已进入主分支，不再依赖已删除的 `architecture/bootstrap` 分支。

P1 已具备有价值的实现基础：Provider-neutral Executor 契约、Agent 持久化记录/Store/Replay/Checkpoint/Handoff、集中式 Tool Dispatcher，以及 EasyAdmin Task Center 适配器。

**P1 尚未完成端到端验收。** 具体缺口包括：生产级 Policy/Approval Adapter、真实 Provider Executor、真实 PersistedCenter/SQLite 任务执行与崩溃恢复、认证后的项目级提交服务、MCP 适配及跨层一致性验收。

## 二、合并与 CI 证据

### SiteCreator 平台合并

- [x] [PR #1](https://github.com/iotames/sitecreator/pull/1) 已于 2026-12-22 合并。
- 合并提交：`4526848ccaa90e56c763be1cb44233df67db7ccd`。
- PR 精确 HEAD 检查 [#51014077675](https://github.com/iotames/sitecreator/actions/runs/51014077675)：Go 和三个 lint Job 全部通过。
- 合并后 main CI [#51014615749](https://github.com/iotames/sitecreator/actions/runs/51014615749)：通过。
- 当前记录的最新 main CI [#51015853115](https://github.com/iotames/sitecreator/actions/runs/51015853115)：在 `7dec430` 上通过，Go、根模块 lint、Agent lint、Experience lint 均成功。

### EasyAdmin 地基变更

- [x] [EasyAdmin PR #4](https://github.com/iotames/easyadmin/pull/4) 合并，提交 `17744e75bb63af0292fd1a322dd48d7dd5e29fe2`：Context-aware DB/Task Hook 和模块 SQL 注册。
- [x] [EasyAdmin PR #5](https://github.com/iotames/easyadmin/pull/5) 合并，提交 `ee04335fd9ad7673bcc237fb42617c9942071501`：增加每次提交独立 MutexKey，并保持旧调用回退行为。
- [x] SiteCreator 的 `lib/easyadmin` 固定到 `ee04335fd9ad7673bcc237fb42617c9942071501`。
- [x] EasyAdmin main CI [#51015860915](https://github.com/iotames/easyadmin/actions/runs/51015860915) 通过。

## 三、P0 平台基础已完成

- [x] 通用 Agent-driven Digital Experience Engineering Platform 产品边界。
- [x] Go Modular Monolith 和唯一组合根。
- [x] 单向依赖分层及架构依赖测试。
- [x] 独立 `lib/agent`、`lib/experience` Go Module 和版本化公开契约。
- [x] Experience Kind、Channel、Capability 模型及 Factory 只读接口。
- [x] EasyAdmin 集成和不可变 Submodule 固定版本。
- [x] 工程标准、数据模型、API 契约、质量模型、路线图、P1–P7 成对计划。
- [x] Jianye 初步公开网页审计、抽样 Sitemap、主要购买旅程、领域数据要求和候选 Experience Blueprint。

## 四、P1 Agent Runtime 当前状态

### 已集成且通过自动化门禁的实现切片

- [x] Provider-neutral Executor 契约、Registry、注册冻结、并发 Lease、超时/取消标准化和生命周期 Supervisor。
- [x] Agent Profile、Session、追加式 Event、Checkpoint、Handoff 领域契约。
- [x] SQLite Schema/Store、项目范围查询、事务化事件序号分配和生命周期事件写入。
- [x] Checkpoint 持久化、Event Replay Projection、显式 Executor Handoff。
- [x] 集中式 Tool Dispatcher、严格 JSON Schema 校验、平台绑定 Run Scope、Fail-closed Policy Port、幂等 Reservation、Policy/Tool Execution 持久化及敏感信息处理。
- [x] EasyAdmin Task Center 适配器 `internal/agenttask`：Run Request Event、TaskLink Prepare/Rollback Hook、持久化 Task Context 校验、Executor Event Sink、取消和终态处理。
- [x] 项目+Session 互斥键，允许不同 Session 并发，禁止同一 Session 任务重叠。
- [x] 当前主分支 Go 与三个 lint Job 全部通过。

### P1 验收前仍必须完成

- [ ] 实现项目/资源级 Permission Policy Adapter 和持久化一次性 Approval Verifier。接入前保持所有变更型 Tool 关闭。
- [ ] 使用真实 EasyAdmin PersistedCenter 和持久化 SQLite 执行 Worker 集成测试：Submit Hook Rollback、任务上下文校验、取消、进程重启、故障注入和状态收敛。
- [ ] 证明 EasyAdmin Task、SiteCreator TaskLink 和 Agent 终态事件在成功、失败、取消和进程中断后保持一致。
- [ ] 实现并注册至少一个受控 Provider/Executor Adapter。
- [ ] 增加认证后的项目级应用服务，保证运行提交和 Session 生命周期受可信身份及项目权限约束。
- [ ] 将 Tool Execution 生命周期纳入标准化 Agent Event，并确定大输出/Checkpoint 的持久化策略。
- [ ] 在上述统一策略路径完成后实现 MCP Adapter，并通过 HTTP/MCP 授权、审计和幂等一致性测试。

## 五、后续阶段

| 阶段 | 重点 | 状态 | 开始条件 |
|---|---|---|---|
| P2 | 多源 Discovery、安全网站扫描和不可变 Evidence | 待实施 | P1 验收通过 |
| P3 | 版本化 Experience Blueprint、Journey、IA 和 Design System | 待实施 | P2 来源覆盖审查完成 |
| P4 | 结构化 CMS、媒体权利/来源、目录与询盘工作流 | 待实施 | P3 Blueprint 获批 |
| P5 | 免构建动态模板 Runtime、组件 Registry 和可视化编辑 | 待实施 | P4 内容契约稳定 |
| P6 | 集成、质量 Runner、视觉/性能证据、Release 和 Rollback | 待实施 | P5 预览/正式 Renderer 一致性通过 |
| P7 | Solution Pack Registry、Jianye B2B Pack 和第二种体验验证 | 待实施 | P6 Release 生命周期可复现 |

## 六、Jianye 实战状态

已完成：初步公开站审计、抽样路由、主要购买旅程、第一版领域模型和候选 Blueprint。

未完成：完整路由/分页扫描、桌面/移动截图、完整交互与表单状态、产品/媒体来源清单、业务方对单位/测量依据/MOQ/寄样政策/宣传声明/证书的确认、素材授权、正式 Blueprint/Design System、CMS/目录/询盘实现、Runtime/Editor、无障碍/安全/SEO/性能验收、不可变 Release 和 Rollback。

不得虚构产品单位、检测结果、证书有效性、业务承诺或参考站素材使用权。

## 七、分支与交接状态

- [x] 所有已合并 SiteCreator 功能分支和临时 CI/Probe 分支已通过自动清理工作流删除。
- [x] SiteCreator 远端当前保留 `main` 和一个开放 Dependabot 分支。
- [x] EasyAdmin 远端当前只保留 `main`。
- [x] 开放 Dependabot 分支已保留，不属于智能体创建的功能分支。
- [x] 当前保留的 SiteCreator 分支均有 `docs/plan/README.md`。
- [x] `main` 已包含代码及完整工程交接文档，新智能体应从 main 开始。

## 八、后续需要人类提供的输入

- Jianye 业务方确认产品单位、测量依据、MOQ、寄样规则、业务声明和证书。
- 确认原始照片、Logo、文章文字和证书的使用权。
- Production 发布、DNS/域名变更、凭证披露和破坏性数据操作需要明确授权。
- 主分支保护规则应要求 `go` 和全部 `lint` 检查；当前集成权限不包含仓库管理设置的修改能力。
