# 分支与 Pull Request 台账

**状态日期**：2026-12-22（UTC）

## 一、当前远端分支

| 仓库 | 分支 | 用途/状态 | 处理 |
|---|---|---|---|
| SiteCreator | `main` | P0/P1 基础集成分支 | 保留 |
| SiteCreator | `docs/chinese-review-acceptance` | PR #6：全仓中文文档、REVIEW、功能验收和真实 SQLite 集成测试 | PR 合并后自动删除 |
| SiteCreator | `dependabot/go_modules/modernc.org/sqlite-1.64.0` | 开放 Dependabot 依赖更新 | 保留，由 Bot 管理 |
| EasyAdmin | `main` | 默认集成分支 | 保留 |

PR #6 的基准 HEAD `36bdf2ccac9a7c615c7d75167e62f014aa58e425` 全部 CI 通过；此后新增文档提交必须重新验证当前精确 HEAD。

## 二、已合并且确认删除的分支

### SiteCreator
- `architecture/bootstrap`：PR #1，合并提交 `4526848ccaa90e56c763be1cb44233df67db7ccd`。
- `ci/bootstrap-default-branch-workflow`：PR #2。
- `ci/fix-push-trigger-map`：PR #3。
- `ci/fix-golangci-action-reference`：PR #4。
- `ci/probe-runner`：临时 Runner/Actionlint 诊断分支，按精确 SHA 白名单删除。

### EasyAdmin
- `fix/context-aware-module-sql`：PR #4，提交 `17744e75bb63af0292fd1a322dd48d7dd5e29fe2`。
- `fix/task-center-mutex-key`：PR #5，提交 `ee04335fd9ad7673bcc237fb42617c9942071501`。

上述合并分支均由自动清理工作流删除，并在删除后重新读取远端分支列表验证。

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
- 同一实施切片只保留一个聚焦功能分支。
- 每个智能体创建的分支必须包含 `docs/plan/README.md` 和最新交接 TODO。
- 合并前要求精确 PR HEAD 的 Go 和全部 lint 检查通过，并完成 REVIEW。
- 合并后验证 main CI，更新 STATUS/TODO/WORK_LOG/BRANCHES，并确认清理工作流已删除源分支。
- 不得删除 main、开放 PR 分支或 SHA 与预期不符的分支。
- Dependabot 分支由 Bot 管理，不得手动改写。
