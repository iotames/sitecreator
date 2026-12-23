# SiteCreator 开发环境切换交接记录

**交接日期**：2026-12-23（UTC）
**仓库**：https://github.com/iotames/sitecreator
**默认分支**：`main`
**当前交接基线**：以 `origin/main` 最新提交为准；P2 合并提交 `d3437836efa0a422f570425d2bdad873f6a81701`

本文用于开发环境切换后由新智能体快速恢复现场。若远端 main 已前进，以最新 GitHub 状态为准；开始工作前必须重新检查 SHA、分支、远端分支和 CI。

## 最新现场（2026-12-23）

- 交接分支：无。`feat/p2-capture-analysis-sitegen` 已合入 `main`，合并提交 `d3437836efa0a422f570425d2bdad873f6a81701`，本地与远端分支均已删除。
- 本次完整切片：参考站点采集 → 结构分析/Blueprint → 独立免编译站点实例与静态预览，对应模块 `lib/capture`、`lib/analysis`、`lib/rendering` 及 `cmd/sitecreator` 的 `capture`/`analyze`/`generate` 子命令。
- Jianye 实采证据：`data/captures/jianyetextiles/` 下 20 页、600 资源（598 成功）；`analysis.json` 为 72 个区块、8 类组件；`blueprint.json` 为 7 个内容类型；`data/sites/jianyetextiles/` 已生成 20 条路由、157 个引用媒体和 `dist/` 静态预览。`data/` 是本地运行产物，不纳入 Git。
- 模板与内容已分离：`templates/` 使用 Go `html/template`，`content/*.json` 是结构化内容，`static/css` 与原生 ESM 免编译；表单默认只做预览拦截，不提交参考站点动作。
- 资产已复制到实例 `static/media/`，并在 `content/assets.json` 记录来源、SHA-256 与 `rights_state: unknown`；发布前必须完成权利确认。
- 快速复现：

```powershell
go run ./cmd/sitecreator capture https://jianyetextiles.com/ --render --proxy http://127.0.0.1:7897 --out data/captures/jianyetextiles --max-pages 20 --max-depth 2 --max-assets 600 --timeout 40s
go run ./cmd/sitecreator analyze data/captures/jianyetextiles --project jianyetextiles --name "Jianye Textiles"
go run ./cmd/sitecreator generate data/captures/jianyetextiles --out data/sites/jianyetextiles --project jianyetextiles --name "Jianye Textiles"
```

- 下一步：先把 `lib/rendering` 的站点实例/内容模型接入 EasyAdmin 与 `apps/factory` 的受控管理 API；再实现内容 Revision、Asset 权利/来源管理、模板热重载、结构化 Editor、不可变 Release 与发布回滚。不要重复扩展通用 Schema，领域字段放入 Solution Pack。
- 已知遗留：真实模板浏览器视觉和表单交互验收尚未执行；`internal/agenttask` SQLite 并发测试锁冲突已修复（DSN 增加 `_txlock=immediate`，30 次压力复跑和完整 `make ci` 通过），后续仍应保留并发回归覆盖。

## 一、恢复环境

~~~bash
git clone https://github.com/iotames/sitecreator.git
cd sitecreator
git switch main
git pull --ff-only
make lib
~~~

按顺序阅读：
1. `README.md`、`AGENTS.md`
2. 本文件 `docs/HANDOFF.md`
3. `docs/STATUS.md`
4. `docs/plan/TODO.md`
5. `docs/plan/FEATURE_ACCEPTANCE.md`
6. `docs/BRANCHES.md`、`docs/WORK_LOG.md`
7. `docs/plan/README.md`、`docs/plan/REVIEW.md`
8. P1 对应 DESIGN_PLAN、IMPL_PLAN 和 STEP

## 二、本轮合并结果

| 来源 | 内容 | 结果 |
|---|---|---|
| #1 | P0 平台架构、P1 Agent Runtime 初始基础 | 已合并 |
| #2 | 默认分支 CI 工作流启用 | 已合并 |
| #3 | Push 事件映射修复 | 已合并 |
| #4 | golangci-lint Action 引用修复 | 已合并 |
| #6 | REVIEW、全仓 Markdown 中文化、功能验收、真实 SQLite 集成测试 | 已合并 |
| #7 | 本环境切换交接记录 | 已合并 |
| 直接合入 | P2 采集/分析/站点实例生成、允许直推 main 的规则修订、SQLite 并发测试锁修复 | 已合并 `d343783` |

关键提交：
- P0 平台：`4526848ccaa90e56c763be1cb44233df67db7ccd`
- PR #6：`e581ba4703e254d7d053388abeb758893194a806`
- 历史 main / PR #7：`64e8d41b90e93ca9d35691866d0582b2ecc93ae1`
- 规则修订：`78350b809180ce4d32cbe90dd0dd312dc402e2f3`
- SQLite 锁修复：`e6ec31912de5f9dffc241b4d7ac4848d76688fab`
- P2 合并提交：`d3437836efa0a422f570425d2bdad873f6a81701`

PR #6 精确 HEAD `4286101cd7cce0aa43d602068dd207b62a502c16` 的 Go 和三个 lint Job 全部通过，运行 [#51026078340](https://github.com/iotames/sitecreator/actions/runs/51026078340)。

历史 main 精确 Commit `64e8d41` 的合并后 CI [#51027144428](https://github.com/iotames/sitecreator/actions/runs/51027144428) 已通过，Go、根模块 lint、Agent lint、Experience lint 全部成功。

本轮功能分支在合入前以 `CGO_ENABLED=1` 完成完整 `make ci`（格式、模块元数据、依赖校验、vet、测试、Race Detector、构建与差异检查）全部通过，对应提交 `e6ec319`。当前 main HEAD 的远端 CI 以 GitHub Actions 对精确提交的结果为准。

## 三、当前分支状态

本轮最终核验：
- SiteCreator 仅保留 `main` 和开放的 Dependabot 分支 `dependabot/go_modules/modernc.org/sqlite-1.64.0`。
- EasyAdmin 仅保留 `main`。
- 无智能体创建的未合并功能分支，无未合并的 Agent PR。
- 历史 PR #1、#6、#7 的源分支及本轮 `feat/p2-capture-analysis-sitegen` 均已删除。
- PR #7 合并后的清理工作流 [#51027144399](https://github.com/iotames/sitecreator/actions/runs/51027144399) 成功。
- Dependabot 分支由 Bot 管理，保留，不得手动改写或删除。

## 四、交付边界

### P0：平台基础已合并
- 通用 Agent-driven Digital Experience Engineering Platform 产品边界；
- Go Modular Monolith、唯一 Composition Root、单向依赖；
- `lib/agent`、`lib/experience` 契约和 Experience 模型；
- EasyAdmin 集成、独立仓库同步与 CI/CD；
- P1–P7 配对计划和 Jianye 初步公开网站审计。

### P1：基础实现已合并，生产级验收仍在进行
已有 Executor/Registry/Lease/Timeout/Cancel/Supervisor、Agent Profile/Session/Event/Checkpoint/Handoff、SQLite Store、Tool Dispatcher、Task Center Adapter/TaskLink 等基础。

真实 PersistedCenter + SQLStore + SQLite 集成测试已通过，覆盖 Agent Run 执行、TaskLink/Event、同 Session 互斥、跨 Session 并发、取消和中断恢复。测试使用 Executor Test Double，不能据此声称真实模型 Provider 已验收。

### P2–P7
P2 试点链已落地：`lib/capture`、`lib/analysis`、`lib/rendering` 与 CLI 支持采集、结构化分析和独立站点实例生成；Jianye 已跑通 20 页采集、72 个区块分析和 20 条路由静态预览。CMS 持久化与编辑、热重载、Visual Editor、Quality/Release、Solution Pack 仍待实施。按 `docs/plan/TODO.md` 的依赖顺序推进，不得把计划文档当成功能实现。

## 五、下一步实施顺序

当前主线的优先级：继续完成 P1 生产治理；P2 的采集 → 分析 → 站点实例初版已并入 main，下一步 CMS 接入必须建立在 P1-A 至 P1-D 的权限、审批和认证入口之上。

1. **P1-A 权限与审批**：实现 Project/Resource Permission Policy Adapter 和持久化一次性 Approval Verifier。覆盖 Allow/Deny/Error、Action Digest、Expiry、Replay、并发和审计，必须 Fail-closed。
2. **P1-B Task Center 深化验收**：补 Timeout、队列饱和、Worker 启停、更多 Crash Window，以及 Task/TaskLink/Agent Event 对账。
3. **P1-C 真实 Provider/Executor Adapter**：覆盖生命周期、凭证引用、健康检查、Timeout/Cancel、断连、输出限制和脱敏。
4. **P1-D 认证项目入口**：Application Service/HTTP、可信身份绑定、跨 Project 隔离、Session 生命周期和 Run Submit 授权。
5. **P1-E ToolExecution 事件和大输出策略**：事件顺序、Payload 限额、脱敏、持久化引用和 Replay。
6. **P1-F MCP Adapter**：依赖 P1-A 至 P1-D，完成 HTTP/MCP 权限、审计、幂等和 Task Parity。

生产 Policy/Approval Adapter 完成前，变更型、外部及破坏性 Agent Tool 必须保持关闭；通用 Task Center Retry 继续禁用，直到应用层 Retry 创建新的 Run ID、Request Event、TaskLink 和 Task Record。

## 六、工程红线

- 仓库所有 Markdown 使用中文；专业术语、行业常用语、API、代码标识符、命令、路径和标准缩写可保留英文。
- 先读 `docs/plan/README.md` 和 `docs/plan/REVIEW.md`；按事实、逻辑、职责边界审查，避免伪 Bug 和无目的挑刺。
- 架构、数据、依赖、公开 API、Runtime 或 Agent 契约变更，必须维护成对 DESIGN_PLAN/IMPL_PLAN 和 STEP。
- 修改代码前运行 `make lib` 获取 EasyAdmin 最新，执行 `make ci` 和全部 lint；不得用局部检查替代完整门禁。
- CI 结果只对精确 Commit SHA 有效；新提交必须重新验证。
- 未执行的测试不得标记通过；CI 通过不等于完整业务验收。
- 不强推、不改写共享历史。允许在本地完整门禁通过后直接推送 main，也可按需使用聚焦功能分支和 PR；合入 main 前完成 REVIEW 和 Go/全部 lint 验证，推送后核对精确提交的 main CI。
- 合入 main 后更新 STATUS/TODO/FEATURE_ACCEPTANCE/BRANCHES/WORK_LOG；使用 PR 时确认源分支清理，直接推送时确认不遗留临时功能分支。
- 不删除 main 或 Dependabot 分支。Production 发布、DNS、Secret 披露及破坏性操作需明确授权。

## 七、接手完成标准

新智能体恢复后，在工作日志记录：
- 实际检出的 main SHA、EasyAdmin SHA（见 `lib.lock`）、当前分支和最新 main CI；
- 当前远端分支与开放 PR 状态；
- 下一个 P1 STEP 路径、依赖、验收标准；
- 本地完整质量门禁命令及真实结果（Windows 本机需设置 `CGO_ENABLED=1` 才能运行 Race Detector）。

然后从最新 main 开始一个 P1 聚焦切片。不要重做已合并的 P0、CI 修复、中文文档、REVIEW、P2 采集/分析/站点实例初版、直推 main 规则调整或 SQLite 锁修复。
