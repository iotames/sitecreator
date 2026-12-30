# P6 — 集成、质量、Release 与运维设计方案

状态：已验收归档（2026-12-30）。STEP3–5 领域层（2026-12-29）与 SQLite Repository/HTTP API/组合根接入（`internal/releasestore`、`apps/factory/release_http.go`、`cmd/sitecreator`）均已验收，见文末「验收结论与已知边界」；STEP1 Connector Registry/安全与 STEP2 持久化 Sync/Webhook 经评估延期（无真实外部消费方，Jianye 询盘由人工销售跟进，待批准具体集成需求后再实施）。

## 一、目标

通过安全集成、可重复的质量评估、不可变 Release Candidate、明确审批、部署、可观测性和回滚，闭合工程交付链路。

## 二、范围

- 带版本的 Connector 定义和 Project Connection。
- Secret Reference 和受限凭证。
- Import/Export/Sync Mapping、Checkpoint、Webhook Subscription 和持久化投递。
- 质量配置及 Runner，覆盖功能、视觉、无障碍、性能、SEO、内容/数据完整性、安全/隐私、本地化和韧性。
- 可重复 Build Manifest 和不可变 Release Artifact。
- Approval、Deploy、Health Check、Observe 和 Rollback。
- 运维 Trace/Metric/Log 关联及持久化审计。

## 三、设计决策

1. Connector 声明支持的操作、认证 Schema、Scope、速率限制、幂等性和失败行为。
2. Secret Value 保留在凭证设施中；Connector 只保存引用。
3. Sync 和 Webhook 处理必须持久化、可重放且幂等；不得宣称 Exactly-once Delivery。
4. Quality Profile 定义必需测试、证据、阈值和人工审查。
5. Critical/High 级策略失败阻止 Release；Agent 不得批准自己的 Release。
6. Release 绑定 Source Commit、Pack Set Digest、Runtime/Component 版本、Content Snapshot、Config Digest、Quality Report 和 Approver。
7. 草稿保存、内容发布、Build、QA、审批、环境切换和回滚是独立状态迁移。
8. OpenTelemetry 用于运维可观测性，不是审计账本。
9. Production Publish、DNS、凭证披露和破坏性操作仍需人工授权。

## 四、验收标准

- Connector Scope 和 Secret 不会泄露到 Agent 输出或浏览器资源。
- Sync 可在进程重启后恢复，不产生重复业务副作用。
- Quality Finding 可复现并绑定到精确 Artifact/Input。
- Release 可重现、可追溯。
- Production Deployment 需要授权，并能回滚到已有不可变 Release。

## 五、验收结论与已知边界

验收日期：2026-12-30。

- 已实施并通过自动化验收：`internal/releasestore` SQLite 仓储（质量报告/发现项/人工审查、Release Manifest/Artifact/人工审批/只追加事件、部署事实/事件、环境激活态适配器、Bundle 映射；DDL `0002_quality_release.sql` + 新增 `0005_delivery_runtime.sql`）；`lib/quality/runner` 新增 `Store` 端口与 `Service`（Evaluate/Get/List/Findings/Review）；`lib/delivery/release` 新增 `Store`/`BundleStore` 与 `NewRegistryWithStore`（写穿 + 重启恢复）；`lib/delivery/deploy` 新增 `Repository` 端口、按环境查询与持久化部署 ID；`apps/factory/release_http.go` 提供项目级质量评估/人工审查、Release 创建/人工审批、部署/回滚/环境视图 HTTP API（权限 `sitecreator.quality.review`、`sitecreator.release.approve`、`sitecreator.release.deploy`、`sitecreator.release.deploy.production`，CSRF 与写审计）；`cmd/sitecreator` 注入 EasyAdmin `storage.Local` 保存不可变 Bundle。
- 验证证据：`go test -count=1 ./...`（含 `internal/releasestore` 重启恢复测试与 `apps/factory` 的 `TestQualityReleaseDeployRollbackHTTPFlow`）、`cd lib/quality && go test -count=1 ./...`、`cd lib/delivery && go test -count=1 ./...`、`go vet`、`gofmt -l`、`go build ./...`、`go mod tidy -diff` 均通过（详见 `docs/plan/FEATURE_ACCEPTANCE.md`）。
- 已知边界（本期不做）：无质量/Release WebUI；真实 Jianye 质量基线与 Production 发布属需人工授权的运维操作，尚未执行（设计决策 9）；P6 STEP1 Connector Registry/凭证与 STEP2 持久化 Sync/Webhook 经评估延期（无真实外部消费方）；`deploy` 的 SQLite 适配器健康检查为激活态读回校验，未对接真实 CDN/容器编排。