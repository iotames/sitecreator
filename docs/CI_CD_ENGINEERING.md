# CI/CD 工程实施说明

## 一、统一质量门禁

本仓库以根目录 `Makefile` 的 `make ci` 作为唯一有序质量门禁，本地开发与 GitHub Actions 必须调用同一入口。避免本地和远端各有一套不同命令，造成“本地通过、CI 失败”。

门禁顺序：
1. 检查 Go 源码格式。
2. 检查各 Go Module 的 `go mod tidy -diff`。
3. 验证下载的依赖校验和。
4. 对全部 Go Module 运行 `go vet`。
5. 对全部 Go Module 运行单元/集成测试。
6. 对全部 Go Module 运行 Race Detector。
7. 构建生产二进制。
8. 检查当前 Commit 和相对 main 的差异空白。

独立 lint 矩阵覆盖根模块、`lib/agent`、`lib/experience`。

## 二、GitHub 事件策略

- PR 指向 main：运行完整 Go 和 lint 检查。
- main Push：直接推送或 PR 合并后再次运行完整检查。
- Merge Queue：按配置运行合并队列检查。
- 手工触发：供维护者有意验证使用。
- 功能分支不重复运行独立 push 检查，以免一次提交在 Push 和 PR 两条流水线重复消耗 Runner。
- 新 Commit 会取消同一 PR/分支的旧检查，避免旧结果被误认为当前结果。

## 三、依赖维护

Dependabot 定期检查根模块、嵌套 Go Module 和 Actions 依赖。更新必须通过 Pull Request，并通过相同质量门禁。Actions 引用完整不可变 SHA，同时保留可读版本注释。

## 四、仓库设置要求

main 允许直接推送，PR 为可选协作方式。仓库管理员可按需设置：
- 将 `go` 和全部 `lint` 检查设置为 PR 或 Merge Queue 的 Required Checks；
- 保持强推保护；
- 若启用 Merge Queue，则要求合并组提交也通过对应检查。

直接推送 main 前必须完成本地完整门禁，推送后核对精确提交的 main CI。

当前集成无法修改仓库管理设置，必须由管理员检查上述规则是否已生效。

## 五、发行边界

CI 负责源码质量和构建验证。制品签名、SBOM、Staging 部署、Production 发布和回滚属于独立 Release 阶段，不与 CI 成功自动绑定。
