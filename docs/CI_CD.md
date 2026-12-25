# CI/CD 工程契约

## 一、必须执行的事件

- 针对 main 的 Pull Request 必须运行 Go 完整质量门禁和 lint 矩阵。
- main 收到合并提交后运行同一套验证。
- `merge_group` 事件用于 GitHub Merge Queue 所需检查。
- `workflow_dispatch` 用于有意发起的手工验证。
- 使用 Pull Request 的功能分支通过 PR 工作流验证，不对每个功能提交重复启动第二套 push 工作流。
- 同一 PR/分支的新 Commit 会取消过期运行。
- 必需 PR 工作流不设置路径过滤，纯文档 PR 和仅修改工作流的 PR 同样必须接受检查。

## 二、本地质量门禁

修改 Go 代码、Module 依赖、嵌套模块或 EasyAdmin 集成后执行：

```bash
make lib
make ci
```

修复格式和模块元数据时执行：

```bash
make fmt
make tidy
make ci
```

有序的 `make ci` 门禁依次验证 gofmt、`go mod tidy -diff`、依赖校验和、vet、单元/集成测试、Race Detector、生产构建以及提交差异空白。独立 lint 矩阵覆盖根模块、`lib/agent`、`lib/analysis`、`lib/capture`、`lib/experience` 和 `lib/rendering`。

## 三、工作流与依赖安全

- EasyAdmin 以独立仓库克隆在 `lib/easyadmin`，持续跟随远程 `main` 最新；父仓库通过 `lib.lock` 记录同步基线，不再使用 Git Submodule。
- 修改 EasyAdmin 后先在 `lib/easyadmin` 内验证并提交，再回到父仓库执行 `make lib` 与 `make ci`。
- GitHub Actions 使用带发布说明注释的完整不可变 Commit SHA。
- `.github/dependabot.yml` 每周检查根模块、`lib/agent`、`lib/experience` 的 Go 依赖与 GitHub Actions；更新以 PR 形式提交并通过同一质量门禁。
- CI 使用只读仓库内容权限，不保留 Checkout 凭证。
- 失败时根据首个失败步骤和完整日志定位根因，不得对未变化代码盲目重跑。
- 合入 main 前必须确认待合入提交的 Go 和所有 lint Job 通过：使用 PR 时校验精确 PR HEAD，直接推送时先完成本地完整门禁；旧 SHA 的绿色状态不能继承。推送 main 后仍须核对精确提交的 main CI。
- 禁止跳过失败门禁或强推共享历史。

## 四、分支生命周期

SiteCreator 与 EasyAdmin 都有 `.github/workflows/branch-cleanup.yml`。main 更新后，工作流只处理合并到默认分支且 Merge Commit 已可达的 PR 源分支；若有开放 PR 引用、源分支不存在或 SHA 不匹配，则安全跳过。SiteCreator 的无 PR 临时 Probe 使用 `.github/stale-branch-refs.tsv` 精确 SHA 白名单。

每个智能体创建的功能分支必须包含 `docs/plan/README.md` 和最新交接 TODO。合并后更新 main 的状态、TODO、工作日志和分支台账，再由自动清理工作流删除源分支。

## 五、分支保护

main 允许直接推送，PR 为可选协作方式。仓库管理员应保留强推保护，可按需将 `go` 和所有 `lint` 检查设为 PR 或 Merge Queue 的合并门禁；直接推送前必须完成本地完整门禁，推送后核对精确提交的 main CI。当前 GitHub 集成未开放仓库 Ruleset/Branch Protection 管理接口，该项需要管理员核实。

## 六、发行边界

CI 只验证源码质量与可构建性。打包签名、Staging 部署、Production 发布和回滚属于独立发行阶段；不得把 CI 成功自动视为生产发布许可。
