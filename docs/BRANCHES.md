# 分支与 Pull Request 台账

**状态日期**：2026-12-23（UTC）

## 一、当前远端分支

| 仓库 | 分支 | 用途/状态 | 处理 |
|---|---|---|---|
| SiteCreator | `main` | P0/P1 基础与 P2 采集/分析/站点实例初版；P2 合并提交 `d343783` | 保留 |
| SiteCreator | `dependabot/go_modules/modernc.org/sqlite-1.64.0` | 开放 Dependabot 依赖更新 PR #5 | 保留，由 Bot 管理 |
| EasyAdmin | `main` | 默认集成分支 | 保留 |

当前没有智能体创建的未合并功能分支。开放的 Dependabot PR 是唯一保留的非 main 分支。

## 二、已合并功能分支及清理结果

### SiteCreator
- `architecture/bootstrap`：PR #1，合并提交 `4526848ccaa90e56c763be1cb44233df67db7ccd`，已删除。
- `ci/bootstrap-default-branch-workflow`：PR #2，已删除。
- `ci/fix-push-trigger-map`：PR #3，已删除。
- `ci/fix-golangci-action-reference`：PR #4，已删除。
- `ci/probe-runner`：临时 Runner/Actionlint 诊断分支，按精确 SHA 白名单清理，已删除。
- `docs/chinese-review-acceptance`：PR #6，合并提交 `e581ba4703e254d7d053388abeb758893194a806`，已删除。
- `docs/handoff-2026-12-22`：PR #7，合并提交 `64e8d41b90e93ca9d35691866d0582b2ecc93ae1`，已删除。
- `feat/p2-capture-analysis-sitegen`：直接合入 main，合并提交 `d3437836efa0a422f570425d2bdad873f6a81701`，已删除。

PR #7 合并后的自动清理运行 [#51027144399](https://github.com/iotames/sitecreator/actions/runs/51027144399) 成功。清理后远端只保留 main 和 Dependabot 分支。

P2 功能分支未走 PR，合入 main 后已显式删除远端与本地分支；当前远端仍只保留 main 和 Dependabot 分支。

### EasyAdmin
- `fix/context-aware-module-sql`：PR #4，提交 `17744e75bb63af0292fd1a322dd48d7dd5e29fe2`，已删除。
- `fix/task-center-mutex-key`：PR #5，提交 `ee04335fd9ad7673bcc237fb42617c9942071501`，已删除。

EasyAdmin 的合并分支清理工作流成功；远端只保留 main。

## 三、自动分支生命周期

两个仓库均有 `.github/workflows/branch-cleanup.yml`。main 更新后，该工作流：
1. 获取合并到默认分支的 PR；
2. 确认 Merge Commit 已进入默认分支历史；
3. 若开放 PR 仍引用源分支则跳过；
4. 校验当前 ref 和 40 位 Commit SHA；
5. 使用认证 Git Transport 删除源分支；
6. 对历史上已不存在的分支安全跳过。

SiteCreator 的临时诊断分支通过 `.github/stale-branch-refs.tsv` 按精确 SHA 清理，不按名称前缀批量删除。

## 四、后续分支规则

- 新工作从 main 开始，不依赖聊天记忆恢复。
- 可直接在 main 上完成本地门禁后推送，也可按需创建一个聚焦功能分支；不得遗留未合并的功能分支。
- 使用分支时，每个仍存在的分支必须包含 `docs/plan/README.md` 和最新交接 TODO。
- 合入 main 前执行 REVIEW、Go 完整门禁和全部 lint；使用 PR 时校验精确 PR HEAD，直接推送时校验本地待推送 HEAD。
- 合入 main 后验证精确提交的 main CI，更新 STATUS/TODO/WORK_LOG/BRANCHES；使用 PR 时确认清理工作流删除源分支，直接推送时确认不遗留临时功能分支。
- 不得删除 main、开放 PR 分支或 SHA 与预期不符的分支。
- Dependabot 分支由 Bot 管理，不得手动改写。
