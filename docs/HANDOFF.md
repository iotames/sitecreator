# SiteCreator 工作交接记录

**交接日期**：2026-12-22（UTC）
**仓库**：https://github.com/iotames/sitecreator
**默认分支**：`main`
**交接基线**：`e581ba4703e254d7d053388abeb758893194a806`
**用途**：开发环境切换后，由新智能体从本文件恢复现场。本文记录远端核验结果；如远端已有更新，以最新 GitHub 状态为准。

## 1. 立即恢复现场

新智能体先执行：

```bash
git clone --recurse-submodules https://github.com/iotames/sitecreator.git
cd sitecreator
git switch main
git pull --ff-only
git submodule update --init --recursive
```

然后按顺序阅读：

1. `README.md`
2. `AGENTS.md`
3. `docs/STATUS.md`
4. `docs/plan/TODO.md`
5. `docs/plan/FEATURE_ACCEPTANCE.md`
6. `docs/BRANCHES.md`
7. `docs/WORK_LOG.md`
8. `docs/plan/README.md`、`docs/plan/REVIEW.md)
9. P1 对应的 DESIGN_PLAN、IMPL_PLAN 和 STEP 文件

本交接记录是 2026-12-22 本轮收尾的补充事实记录。若上述旧台账仍将 PR #6 标为开放或待合并，以本文件和 GitHub 当前状态为准，并在下一次文档整理时同步修正。

## 2. 本轮分支与 PR 收尾结果

| PR | 内容 | 结果 |
|---|---|---|
| #1 | P0 平台架构、P1 Agent Runtime 基础 | 已合并 |
| #2 | 默认分支 CI 工作流启用 | 已合并 |
| #3 | Push 事件映射修复 | 已合并 |
| #4 | golangci-lint Action 引用修复 | 已合并 |
| #6 | REVIEW、全仓 Markdown 中文化、功能验收和真实 SQLite 集成测试 | 已合并 |

PR #6：
- 源分支：`docs/chinese-review-acceptance`
- HEAD：`4286101cd7cce0aa43d602068dd207b62a502c16`
- 合并提交：`e581ba4703e254d7d053388abeb758893194a806`
- GitHub 状态：closed / merged
- 精确 PR HEAD 的 Go、根模块 lint、lib/agent lint、lib/experience lint 四项检查均为 success。
- 合并后 main 的分支清理工作流为 success，源功能分支已由自动清理流程处理。

本轮已合并功能分支包括 `architecture/bootstrap`、`ci/bootstrap-default-branch-workflow`、`ci/fix-push-trigger-map`、`ci/fix-golangci-action-reference` 和 `docs/chinese-review-acceptance`。不得重建这些已完成分支继续开发；新工作一律从最新 main 建立新分支。

## 3. 当前远端分支与 CI

本轮核验时：
- `main` 指向 `e581ba4703e254d7d053388abeb758893194a806`。
- `dependabot/go_modules/modernc.org/sqlite-1.64.0` 是 Dependabot 管理分支，保留，不手动改写或删除。
- 未发现其他待收尾的人工功能分支或开放 PR。
- PR #6 合并后的 main CI 已启动；核验时 Go 与三个 lint Job 仍在运行，不能提前记为通过。
- 同一 main Commit 上的 “Delete merged feature branches” 检查已成功。
- 仓库 main 当前未启用 Branch Protection，Required Checks 未配置。后续由仓库管理员决定是否将 Go 和全部 lint 设为必需检查。

新智能体接手第一件事：重新查询 main 最新 SHA、开放 PR、分支列表和该 SHA 的 Check Runs；若 main 已前进，按新 SHA 更新判断。不得沿用本文件中“运行中”的旧状态。

## 4. 已完成内容边界

### P0：平台基础已合并
- Agent-driven Digital Experience Engineering Platform 的通用产品边界。
- Go Modular Monolith、单一 Composition Root、单向依赖。
- 独立 `lib/agent`、`lib/experience` Go Modules 与版本化契约。
- Experience Kind、Delivery Channel、Capability 模型及 Factory 只读接口。
- EasyAdmin 集成、Submodule 固定版本、CI/CD。
- P1–P7 配对计划和 Jianye 初步公开网站审计。

### P1：基础代码已合并，但生产级端到端能力尚未完成
已有 Executor/Registry/Lease/Timeout/Cancel/Supervisor、Agent Profile/Session/Event/Checkpoint/Handoff、SQLite Store、Tool Dispatcher、Fail-closed Policy Port、Task Center Adapter/TaskLink 等基础实现。

PR #6 新增真实 EasyAdmin PersistedCenter + SQLStore + SQLite 集成测试，覆盖 Run 执行、TaskLink/Event、同 Session 互斥、跨 Session 并发、取消和中断恢复。测试覆盖不等于生产级集成全部完成。

### P2–P7
Discovery、Blueprint、CMS、No-build Runtime/Editor、Quality/Release、Solution Pack 均仍属于后续阶段，按 `docs/plan/TODO.md` 的依赖顺序实施，不得在交接时描述为已实现。

## 5. 下一步执行顺序

当前继续 P1，不要跳到 P2：

1. **P1-A：权限与审批** — 实现 Project/Resource Permission Policy Adapter 和持久化一次性 Approval Verifier；覆盖 Allow/Deny/Error、Action Digest、Expiry、Replay、并发和审计，必须 Fail-closed。
2. **P1-B：Task Center 深化验收** — 补充 Timeout、队列饱和、Worker 启停、更多 Crash Window 和 Task/TaskLink/Agent Event 最终状态对账。
3. **P1-C：真实 Provider/Executor Adapter** — 覆盖生命周期、凭证引用、健康检查、超时/取消、断连、输出限制和脱敏。
4. **P1-D：认证后的项目级入口** — Application Service/HTTP 入口、身份绑定、跨 Project 隔离、Session 生命周期和 Run Submit 授权。
5. **P1-E：ToolExecution 事件及大输出策略** — 事件顺序、Payload 限额、脱敏、持久化引用和重启 Replay。
6. **P1-F：MCP Adapter** — 依赖 P1-A 至 P1-D，完成 HTTP/MCP 权限、审计、幂等和 Task Parity。

在生产 Policy/Approval Adapter 完成前，变更型、外部及破坏性 Agent Tool 必须保持关闭；通用 Task Center Retry 继续禁用，直到应用层 Retry 能创建新的 Run ID、Request Event、TaskLink 和 Task Record。

## 6. 工程执行红线

- 仓库所有 Markdown 使用中文；标准名称、技术术语、API、代码标识符、命令和路径可保留英文。
- 先读 `docs/plan/README.md` 与 `docs/plan/REVIEW.md`；遵循事实、逻辑、职责边界审查，不制造伪 Bug。
- 架构、数据、依赖、公开 API、Runtime 或 Agent 契约变更，必须提供成对 DESIGN_PLAN / IMPL_PLAN 和 STEP。
- 修改代码前初始化递归 Submodule；按仓库约定运行 `make ci` 和全部 lint。不得以局部测试替代完整门禁。
- CI 结果只对精确 Commit SHA 有效；新提交必须重新验证。
- 未执行的测试不得标记通过；CI 通过不得等同于完整业务验收。
- 不直接推送 main，不强推、不改写共享历史。使用单一聚焦功能分支和 PR。
- PR 合并后核验 main CI、更新 STATUS/TODO/FEATURE_ACCEPTANCE/BRANCHES/WORK_LOG，并确认源分支清理。
- 不得删除 main 或 Dependabot 分支。生产发布、DNS、Secret 披露及破坏性操作须有明确授权。

## 7. 交接完成定义

新智能体完成恢复后，应在工作日志记录：
- 实际检出的 main SHA 和 Submodule SHA；
- 当前开放 PR、远端分支及最新 main CI 结果；
- P1 下一项 STEP 的路径、验收标准和依赖；
- 本地执行的完整质量门禁命令及逐项结果。

随后从最新 main 开始一个 P1 聚焦切片。不要重做本轮已合并的 P0、CI 修复、中文文档和 REVIEW 工作。
