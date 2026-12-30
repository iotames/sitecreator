# SiteCreator — 平台实施总计划

**状态**：阶段总顺序。当前执行状态以 `docs/plan/TODO.md` 为准。

## 一、实施策略

采用 Go Modular Monolith 和唯一 Composition Root。可复用 Service 是 `lib/` 下的独立 Go Module，由根项目显式固定并联合验证。不得为假想未来功能提前创建空模块。

## 二、阶段顺序

| 阶段 | 交付内容 | 详细计划 |
|---|---|---|
| P0 | 仓库基础、EasyAdmin、Agent 基础契约、通用 Experience 模型、CI 和 Jianye 证据基线 | 初始平台基线，已合并 |
| P1 | 持久化 Agent Runtime、Event/Task 生命周期、Tool Dispatcher、Policy、MCP | `docs/done/P1_AGENT_RUNTIME_DESIGN_PLAN.md`（已验收归档） |
| P2 | 多源 Discovery、安全扫描器、不可变 Evidence 和 Finding | `docs/done/P2_DISCOVERY_DESIGN_PLAN.md`（已验收归档） |
| P3 | 版本化 Blueprint、Journey、IA、Design System 和人工审批 | `docs/done/P3_BLUEPRINT_DESIGN_PLAN.md`（领域层已验收，接入待办） |
| P4 | 结构化 Content、Asset、权利/来源、Editorial Workflow 和 Inquiry | `docs/done/P4_CONTENT_DESIGN_PLAN.md`（领域层已验收，接入待办） |
| P5 | 免前端构建 Runtime、版本化 Component、原生 ESM Editor 和共享 Renderer | `docs/done/P5_RUNTIME_DESIGN_PLAN.md`（已验收归档） |
| P6 | Integration、Quality Evaluation、不可变 Release、Deploy 和 Rollback | `docs/done/P6_QUALITY_RELEASE_DESIGN_PLAN.md`（领域层已验收，接入待办） |
| P7 | Solution Pack Registry、B2B Catalog/Inquiry Pack、第二种 Experience 验证和 Pack Upgrade | `docs/done/P7_SOLUTION_PACKS_DESIGN_PLAN.md`（领域层已验收，接入待办） |

## 三、全局实施约束

- 每个 STEP 开始前阅读该阶段 DESIGN_PLAN 和 IMPL_PLAN。
- 按依赖顺序执行，当前状态写入 TODO。
- API、JSON Schema、数据字典、Agent Tool/Event、Migration 和测试必须同步。
- 不要求 npm、Node.js、Bundler、Transpiler 或前端 Build。
- 复用 EasyAdmin Task Center、Storage、Audit、Auth、Config 和 Database 契约。
- 不在长数据库事务内执行网络/模型/浏览器操作。
- 区分来源证据、推断、已验证事实和人工审批。
- Production Publish、DNS、凭证披露和破坏性操作需人工授权。
- 计划存在不代表功能完成；必须具备实际测试、浏览器证据和验收结论。

## 四、验证基线

每个变更 Go Module：`go mod tidy`、`go test ./...`、`go vet ./...`、gofmt。

根应用：`go build ./cmd/sitecreator`、架构依赖测试、模块集成测试。

后续还需 SSRF/安全矩阵、Migration/Restart/Recovery 集成测试、浏览器功能/视觉/响应式/无障碍测试、内容/数据完整性验证和 Release/Rollback 测试。

## 五、变更治理

可直接在 main 上完成本地门禁后推送，也可按需使用聚焦分支和 PR；不强推、不改写共享历史。回滚所需旧 Pack/Runtime/Release Version 必须保留。破坏性 Migration 和 Production 外部动作需要审批。合入 main 后验证精确提交的 main CI、更新状态/交接文档；使用 PR 时清理合并分支。
