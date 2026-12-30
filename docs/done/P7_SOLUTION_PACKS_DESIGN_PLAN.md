# P7 — Solution Pack 与平台通用性验证设计方案

状态：已验收归档（2026-12-30）。领域层（原 STEP1/2/4）与 SQLite Repository/HTTP API/组合根接入均已完成并验收；第二种 Experience 验证（原 STEP3）经评估延期（当前无真实第二站点需求，出现真实需求后再实施）。

## 一、目标

通过将 Jianye B2B 目录/询盘方案提取为受治理的 Pack，并在不复制试点代码或内容的情况下验证一种明显不同的 Experience Kind，证明 SiteCreator 是可复用平台。

## 二、范围

- Pack Manifest、Owner/License、Kind、版本、兼容性和依赖规则。
- Pack Registry、解析和激活。
- Pack Service、Tool、Event、Schema、Migration、Component、Template、Permission 和 Acceptance Fixture。
- 从 Jianye 试点提取 B2B Catalog/Inquiry Pack。
- 第二个独立 Experience 证明，例如知识/文档门户或客户门户。
- Pack Upgrade、Migration Preview、兼容性检查、弃用和回滚。

## 三、设计决策

1. Pack 源码在 Git 中版本化；客户专属配置和数据属于 Instance State。
2. Pack 必须显式注册；不使用 init Hook、反射或目录扫描。
3. 激活前解析 required/optional/conflicting 依赖。
4. Pack 声明与 SiteCreator API、Runtime、Component 和 Schema 版本的兼容关系。
5. Pack Migration 必须显式且可预览；历史 Release 引用的旧 Pack 版本必须保留。
6. Jianye 品牌、内容、图片、产品记录、声明和凭证不得进入可复用 Pack 源码。
7. 第二个验证项目必须在领域数据和用户旅程上明显不同；再做一个相似企业官网不能证明平台通用性。
8. Commerce 是独立 Solution Pack，不是 B2B Catalog 试点的必需能力。

## 四、验收标准

- 全新 Project 无需复制 Jianye 数据/代码即可安装和配置 B2B Catalog/Inquiry Pack。
- 明显不同的 Experience 复用平台基础设施，不导入 Jianye 专属代码。
- Pack 兼容性和升级过程可审查、可测试。
- 低层平台包不得反向导入具体 Solution Pack。

## 五、验收结论与已知边界

验收日期：2026-12-30。

- 已实施并通过自动化验收：`lib/solutionpacks/registry` 与 `upgrade` 新增持久化端口并支持重启恢复；`internal/packsstore` 实现 `sc_pack_version`、`sc_pack_activation`、`sc_pack_upgrade`、`sc_pack_event` 的 SQLite 仓储、幂等/冲突检查和写穿恢复；`SnapshotMigrator` 基于 EasyAdmin 内容寻址存储写入升级前激活快照并在回滚时校验恢复；`apps/factory/pack_http.go` 提供项目级注册、版本/激活查询、依赖解析激活、升级预览/应用/回滚、升级记录与事件查询接口，写操作复用 CSRF/同源校验和审计，应用/回滚同时要求 `sitecreator.pack.upgrade` 与 `sitecreator.pack.approve`；`cmd/sitecreator` 组合根显式注入 Pack 存储并注册 `b2b-catalog` / `textile-fabric`。
- 验证证据：`go test -count=1 ./...`（根模块全量，含 `internal/packsstore`、`apps/factory` 的 `TestSolutionPackRegistryUpgradeHTTPFlow` 与 `internal/archtest`）；`cd lib/solutionpacks && go test -count=1 ./...`、`cd lib/solutionpacks/b2b-catalog && go test -count=1 ./...`；全部嵌套模块测试、根与嵌套模块 `go vet`、`gofmt -l`、`git diff --check`、`go mod tidy -diff`、`go build ./...`；`CGO_ENABLED=1 go test -race -count=1 ./internal/packsstore ./apps/factory -run 'TestPackRegistryActivationPersistsAcrossRestart|TestUpgradeStorePersistsAndRestoresCheckpoint|TestFailedUpgradePersistsStatusAndEvent|TestSolutionPackRegistryUpgradeHTTPFlow'` 均通过。覆盖注册冲突、依赖解析与激活幂等、重启恢复、升级成功/失败/回滚、检查点恢复、401/403/404/CSRF/409/422、权限隔离、审批人绑定、事件与审计。
- 启动路由回归（2026-12-30）：`apps/factory` 路由注册测试接入真实 `http.ServeMux`，暴露并修复 `packs/{key}/versions` 与激活/升级路径的匹配冲突；激活与升级接口分别迁至 `pack-activations` 与 `pack-upgrades` 命名空间，现有 HTTP 流程测试及 `bin/sitecreator.exe` 启动冒烟通过。
- 设计验收标准核对：全新 Project 不依赖 Jianye 数据即可注册/解析 `b2b-catalog`/`textile-fabric`（自动化通过）；兼容性、升级链、人工审批、备份检查点与回滚可审查可测试（自动化通过）；低层 `lib/solutionpacks` 不反向导入具体 Solution Pack（`internal/archtest` 通过）。第二种显著不同的 Experience 复用验证（原 STEP3）延期，因此不宣称平台通用性已由第二 Experience 实证。
- 已知边界（本期不做/延期）：无 Pack 管理 WebUI；第二种 Experience 验证因当前无真实第二站点需求延期；`SnapshotMigrator` 当前持久化并恢复激活计划快照、校验迁移声明，具体领域数据变换在出现真实 Pack 数据迁移需求时通过 `DataMigrator` 扩展；历史 Pack 版本不可变保留，升级不会删除旧版本。
