# 分支与 Pull Request 台账

状态日期：2026-12-22（UTC）

## 一、当前远端分支

### SiteCreator — `iotames/sitecreator`

| 分支 | 当前 Commit | 用途/状态 | 处理 |
|---|---|---|---|
| `main` | `7dec43080a3566d3cfb8fe5438a01dd1af44eaac` | 默认集成分支；P0 已合并，P1 进行中 | 保留 |
| `dependabot/go_modules/modernc.org/sqlite-1.64.0` | `b92c50d30978ed43ee6b1d0f928677c7e0bda1a7` | 开放的 Dependabot 依赖更新 PR | 保留，由 Bot 管理 |

### EasyAdmin — `iotames/easyadmin`

| 分支 | 当前 Commit | 用途/状态 | 处理 |
|---|---|---|---|
| `main` | `0ffec8981a948e04581c9543d1af146e61644e08` | 默认集成分支 | 保留 |

当前两个仓库均没有智能体创建的未合并实现分支。

## 二、已合并并确认删除的分支

### SiteCreator

- `architecture/bootstrap`：PR #1，合并提交 `4526848ccaa90e56c763be1cb44233df67db7ccd`。
- `ci/bootstrap-default-branch-workflow`：PR #2。
- `ci/fix-push-trigger-map`：PR #3。
- `ci/fix-golangci-action-reference`：PR #4。
- `ci/probe-runner`：临时 Runner/Actionlint 诊断分支，无产品 PR；已按精确 SHA 白名单删除。

清理工作流 [#51015853093](https://github.com/iotames/sitecreator/actions/runs/51015853093) 通过。随后重新读取远端分支列表，确认只剩 `main` 和开放的 Dependabot 分支。

### EasyAdmin

- `fix/context-aware-module-sql`：PR #4，合并提交 `17744e75bb63af0292fd1a322dd48d7dd5e29fe2`。
- `fix/task-center-mutex-key`：PR #5，合并提交 `ee04335fd9ad7673bcc237fb42617c9942071501`。

清理工作流 [#51015861007](https://github.com/iotames/easyadmin/actions/runs/51015861007) 通过。随后重新读取远端分支列表，确认只剩 `main`。

## 三、自动分支生命周期

两个仓库均有 `.github/workflows/branch-cleanup.yml`。每次 main 更新后：

1. 获取合并到默认分支的 PR。
2. 确认 PR Merge Commit 已包含在默认分支历史中。
3. 若仍有开放 PR 引用源分支，则跳过。
4. 确认分支引用仍存在且当前 SHA 合法、未发生变化。
5. 使用认证 Git Transport 删除源分支。
6. 对历史上已经不存在的分支只记录并跳过，不中断后续清理。

SiteCreator 还使用 `.github/stale-branch-refs.tsv` 按精确 SHA 清理没有 PR 的临时诊断分支。该机制是一次性精确白名单，不是按分支名前缀批量删除。

## 四、后续智能体分支规则

- 从 main 开始，不从聊天记录里记住的分支名恢复工作。
- 每个活动实施切片只建立一个聚焦功能分支；避免连续修复散落在多个并行分支。
- 每个智能体创建的分支必须包含 `docs/plan/README.md` 和最新的 `docs/plan/TODO.md` 交接状态。
- 合并前要求当前精确 PR HEAD 的 Go 与全部 lint 检查通过，并完成源码/计划审查。
- 合并后验证 main CI，更新 STATUS、TODO、WORK_LOG、BRANCHES，再确认清理工作流删除源分支。
- 不得删除 main、开放 PR 分支或 SHA 与预期 Merge/Allowlist SHA 不一致的分支。
- Dependabot 分支由依赖 Bot 管理，不得手动改写。
