# SiteCreator 执行总纲

> 执行依据：`docs/plan/README.md`（计划目录工作宪法）；状态以代码、测试与 `docs/plan/FEATURE_ACCEPTANCE.md` 为事实源。

**状态日期**：2026-12-29　**项目状态**：进行中

## §1 状态总表

### 已实施并验收（执行期 STEP 文档已删）

- P0 平台基础：唯一组合根、领域契约、EasyAdmin 集成与基础工程门禁。
- P1/STEP1 Executor 适配器与生命周期、P1/STEP2 Session/Event/Checkpoint/Handoff 持久化：`lib/agent`、`internal/agentstore`。
- P2/STEP2 Web 检查（HTTP + 浏览器采集）与 `lib/analysis` 结构分析初版、P2/STEP5 Jianye 仿站采集与重建基线：`lib/capture`、`lib/analysis`、`lib/rendering`、`tools/mirror/build.py`。
- Jianye 本地 CMS 闭环与内容运维：镜像模板 + 文本块编辑（64 路由、中英双语）、SQLite 版本历史与恢复、CMS API/WebUI、公开运行时与 `dist/` 同步、`sitecreator export` / `import` 内容快照（`docs/DEPLOY.md`）。
- CMS 双入口、结构化内容 CRUD 与品牌资产套装（2026-12-28）：并列菜单“站点装修”`/sitecreator/cms`（旧 `/sitecreator/cms/visual` 302；页面装修 / 品牌与全局 / 素材库 / 站点设置 / 智能助手）与“数据管理”`/sitecreator/data`（产品 / 产品分类 / 文章 / 单页 CRUD，列表缩略图、搜索与 12 条/页正式分页）；页面装修内可视化/表单/JSON 三模式共用草稿与保存，与数据管理共用同一份页面记录并支持深链双向跳转；模板图片槽位扫描与替换、`brand:logo` / `brand:favicon` 品牌套装、素材库上传/去重/引用保护、统一素材选择器（服务端搜索/筛选/排序/分页/键盘/弹窗内上传）；SQLite 组合根 WAL + 单连接 + busy_timeout（`docs/done/CMS_WORKBENCH_DESIGN_PLAN.md`、）。集合区块（动态列表收录）：页面装修 → 表单可为产品/产品分类/文章列表页绑定集合，后端自动识别模板列表容器写入成对标记并保留静态回退，渲染时生成卡片，新建/删除条目自动增删列表卡片，可设显示条数、跳转内容管理、取消绑定恢复静态（`apps/cms/collection_blocks.go`、`lib/rendering/collection_block.go`）。
- 管理后台 Codex 智能助手（2026-12-28）：站点装修工作台「智能助手」（`/sitecreator/cms?tab=agent`），本机 `codex` CLI 子进程（`codex exec --json`，`data/` 工作根，`workspace-write`）以自然语言修改 `templates/**`、`static/**` 并通过 `sitecreator export` / `import` 修改 CMS 内容；单并发槽、运行前站点文件与 CMS 快照、变更清单、事件时间线、取消运行与一键回滚；`lib/codexcli`、`internal/agentchatstore`（`sc_chat_*` 三表）、`apps/agentchat`（7 个 API）、`cms/views/agent.js`；真实 Codex 隔离验收文件修改/回滚 10/10、CMS 修改/回滚 10/10（`docs/done/AGENT_WORKBENCH_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`）。
- Windows 桌面启动器（2026-12-29）：独立目录（`sitecreator.exe` + `data/`）一律以 exe 所在目录为运行目录；服务监听就绪 3 秒后自动用系统默认浏览器打开管理后台，存在启用超管时凭一次性本机登录票据（120 秒、单次、仅回环同源）直接进入后台，无超管/未初始化时进入首次初始化页；监听失败不打开。`lib/easyadmin` 新增 `ReadyInfo`/`WithReady` 与 `POST /api/auth/desktop-login`，`webui` 启动时读取并清除 fragment 票据；`docs/done/DESKTOP_LAUNCHER_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`。

- P3 Blueprint 工程规格（2026-12-29）：`lib/experience` 落地 JSON Schema 2020-12（`schema/blueprint.schema.json`）与 `*SchemaError`、规范化 SHA-256 Digest、不可变 `BlueprintVersion` + `BlueprintRepository`/`MemoryRepository`、Audience/Journey/IA（循环/重复 Route/孤儿引用校验）、Design System（Token 分组、ComponentContract 版本/Slots/States/Accessibility/Responsive、组件需求版本解析）、Integration/QualityProfile（九维度）/AcceptanceCase（Journey/Goal 绑定与证据类型）、结构化 `DiffBlueprints`、只追加 `BlueprintGovernance`（仅人类 `blueprint-approver` 可批准，绑定精确版本 + digest）、四个 Fixture（目录/知识库/门户/工作流）；`cd lib/experience && go test ./...` 通过（`docs/done/P3_BLUEPRINT_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`）。
- P4 通用内容/素材/工作流（2026-12-29）：`lib/content`（ContentType Schema Registry + 兼容性分类 + Migration 预览、Entry/不可变 Revision/乐观并发/Revision Diff/恢复、类型化关系与 Taxonomy、Asset 权利/来源/MIME 嗅探/授权读取/受控 Rendition/软删除审计、Editorial 状态机 + 定时发布、BCP 47 Locale Variant + 显式回退）与 `lib/solutionpacks/b2b-catalog`（FabricProduct/成分/测量/采样策略/认证/询盘 → `sales-manual-followup` 人工任务，无 Order/Payment）；SQLite DDL `db/migrations/sqlite/0001_content_core.sql`；`cd lib/content && go test ./...`、`cd lib/solutionpacks/b2b-catalog && go test ./...` 通过（`docs/done/P4_CONTENT_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`）。
- P5 Runtime 基础（2026-12-29，STEP1/2/3/5）：`lib/rendering/runtime.go`（RuntimeManifest/EnvironmentBinding/RouteResolver：Environment→Host→Channel→Locale→Route 确定性解析，生产仅不可变 Release，激活即拒绝重复/歧义 Route，Preview 与 Production 隔离）、`assetsource.go`（WorkspaceAssetSource 拒绝 `..`/绝对路径/Symlink 逃逸；ReleaseAssetSource 不可变；TemplateEngine 按内容摘要缓存并热重载、显式失效、Watch 仅限可变工作区、模板函数白名单）、`registry.go`（Component/Section Registry：属性 JSON Schema、版本解析、AllowedComponents/Slots/MaxDepth 校验、Accessibility Hook、确定性 FixtureRenderer）、`seo.go`（canonical/OG/Twitter/JSON-LD、Sitemap+alternates、Robots）；`cd lib/rendering && go test ./...` 通过（`docs/plan/FEATURE_ACCEPTANCE.md`）。STEP4 结构化编辑器 UI 仍待实施。
- P6 质量门禁与不可变发布（2026-12-29，STEP3–5）：`lib/quality`（Profile/Report/Digest、九维度 Fail-closed Runner、人审拒绝 Agent 与摘要不符、浏览器证据包/内容寻址存储、确定性像素与布局 Diff、遮罩审查、SEO/性能预算/链接检查、`cdpcapture` 真实 CDP 单页取证）；`lib/delivery`（可重现 Manifest、确定性 zip Bundle 与激活前校验、人类 Release 审批绑定精确质量摘要、人类授权部署、健康检查、回滚到已审批不可变 Release、只追加审计事件）；SQLite DDL `db/migrations/sqlite/0002_quality_release.sql`；`cd lib/quality && go test ./...`、`cd lib/delivery && go test ./...`、`cd lib/capture && go test ./...` 通过（`docs/done/P6_QUALITY_RELEASE_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`）。STEP1 Connector Registry/安全与 STEP2 持久化 Sync/Webhook 经评估延期（无真实外部消费方，Jianye 询盘人工跟进）。
- P7 Solution Pack 与升级治理（2026-12-29，STEP1/2/4）：`lib/solutionpacks/manifest`（显式 Manifest、语义版本范围、Digest）、`registry`（不可变版本、依赖/optional/冲突/兼容/循环诊断、确定性 ActivationPlan）、`upgrade`（兼容性报告、多跳迁移链、能力 Diff 预览、reversible/compensable/one_way 分类、人类 `pack-approver` 审批、有状态迁移前备份、失败恢复与可逆回滚、只追加事件）；`lib/solutionpacks/b2b-catalog` 拆分通用 `catalog` 核心（Product/Measurement/Catalog/Inquiry/人工跟进）与纺织扩展，提供 `b2b-catalog` / `textile-fabric` 显式 Manifest、干净样例 Fixture 与 `RegisterIn`；SQLite DDL `db/migrations/sqlite/0003_pack_registry.sql`；`cd lib/solutionpacks && go test ./...`、`cd lib/solutionpacks/b2b-catalog && go test ./...` 通过（`docs/done/P7_SOLUTION_PACKS_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`）。STEP3 第二种 Experience 经评估延期（无真实第二站点需求）。

### 在办 STEP

| # | STEP | 内容 | 依赖 | 状态 |
|---|---|---|---|---|
| 1 | P1_AGENT_RUNTIME/STEP3_TOOL_DISPATCH_POLICY.md | 中央 Tool Dispatcher、Schema 校验与 Policy | STEP1–2 | 实施中(核心路径、严格 JSON Schema、幂等预留、Policy 决定与 ToolExecution 持久化已实现；真实 Policy 适配器、Approval Verifier、ToolExecution 事件流与 fuzz 测试待补；管理后台「智能助手」是独立的 Codex CLI 站点装修适配器，不改变本行状态) |
| 2 | P1_AGENT_RUNTIME/STEP4_TASK_CENTER_HANDOFF.md | EasyAdmin Task Center 交接与恢复 | STEP2–3 | 实施中(适配器已下沉 `internal/agenttask` 并纳入架构测试；真实 PersistedCenter/SQLite 端到端、重启与取消验证待补) |
| 3 | P1_AGENT_RUNTIME/STEP5_MCP_ADAPTER.md | MCP Adapter 与统一能力入口 | STEP3–4 | 待实施 |
| 4 | P2_DISCOVERY/STEP1_SOURCE_REGISTRY_SSRF.md | 来源登记与采集范围 | — | 实施中(`lib/capture` 已承载采集参数与范围规则；来源登记持久化待接入) |
| 5 | P2_DISCOVERY/STEP3_EVIDENCE_STORAGE.md | 不可变采集件与证据存储 | STEP1–2 | 待实施 |
| 6 | P2_DISCOVERY/STEP4_MULTI_SOURCE_ADAPTERS.md | 文档/仓库/数据集/API 多源适配器 | STEP3 | 待实施 |
| 20 | P5_RUNTIME/STEP4_NATIVE_VISUAL_EDITOR.md | 原生 ESM Visual Editor 与结构化页面编辑 | P4 | 部分实施（单一工作台内镜像页面可视化装修已交付：真实预览点选文案、翻译/SEO/全局文案、图片槽位/品牌套装、素材库、实时回显与乐观锁保存；结构化 Component/Section 编辑待实施） |
| 22 | P6_QUALITY_RELEASE/STEP1_CONNECTOR_REGISTRY_SECURITY.md | Connector Registry 与凭证边界 | P1 | 延期（无真实外部消费方，Jianye 询盘人工跟进；批准具体集成需求后再实施） |
| 23 | P6_QUALITY_RELEASE/STEP2_WEBHOOK_SYNC_ENGINE.md | 持久化 Sync/Webhook 与对账 | P6 STEP1 | 延期（同 STEP1） |
| 29 | P7_SOLUTION_PACKS/STEP3_SECOND_EXPERIENCE_PROOF.md | 第二种 Experience 通用性证明 | P1–P6 | 延期（当前无第二个真实 Experience 需求，通用性由 Pack 装载/依赖/升级测试覆盖；出现真实第二站点需求时再实施） |

## §2 下一步顺序

### P1：生产治理（优先）

1. 实现真实 Project/Resource Permission Policy Adapter 与一次性 Approval Verifier，覆盖 Allow/Deny、过期、重放、并发和审计，保持 Fail-closed（STEP3）。
2. 接入至少一个真实 Provider/Executor Adapter，覆盖凭证引用、健康检查、超时/取消、断连、输出上限和脱敏。
3. 提供认证后的项目级 Run Submit/Application Service，确保身份只来自认证上下文。
4. 补齐 Task Center 的 Timeout、队列饱和、Worker 启停、故障窗口和重启对账；实现 MCP Adapter 与 HTTP Parity（STEP4、STEP5）。

### P4–P7：在 P1 边界稳定后推进

| 阶段 | 下一工作项 | 完成标准 |
|---|---|---|
| P4 | 通用内容类型/条目/关系、Asset 权利与来源、本地化、Editorial、Jianye Catalog/Inquiry | Schema、SQL、API、权限、迁移与端到端测试齐备 |
| P5 | Component Registry、主题令牌、结构化 Component/Section 编辑与 Preview/QA/Production 共享 Renderer（镜像页面文本块/SEO/图片槽位/品牌套装可视化装修已完成） | 结构化编辑 Round-trip、模板/资源热更新与浏览器验收通过 |
| P6 | 质量门禁、不可变 Release、Deploy 与 Rollback（领域层已落地；剩余：接入 SQLite Repository/HTTP API/组合根与真实站点基线） | 可复现构建、审批、发布、回滚和审计闭环 |
| P7 | Pack Registry、B2B Pack 与 Pack Upgrade（已落地；第二种 Experience 延期） | Pack 版本、兼容性和升级路径可验收 |

## §3 Jianye 试点边界

当前可管理 64 条路由（34 个产品、13 个分类、2 个博客索引、5 篇文章、8 个指南/内容页、1 个作者页和首页）、站点设置、镜像文案文本块（页面 3439 条 + 页头/页脚全局 45 条，含中文翻译）、完整 JSON、图片槽位与品牌套装（`brand:logo`、`brand:favicon`）及素材库，并可在“站点装修”`/sitecreator/cms` 的真实预览中点选文案、替换图片槽位做所见即所得编辑（旧 `/sitecreator/cms/visual` 302 跳转）；非镜像页面仍保留区块/卡片/按钮编辑；页面历史支持恢复为新版本。产品、产品分类、文章已在并列菜单“数据管理”`/sitecreator/data` 独立 CRUD（缩略图、搜索、12 条/页分页、结构化字段编辑、新建与删除，单页与导航引用条目受保护）；集合模板层支持商品详情 34 页共用模板、区块停用/恢复与共享文案（数据字段不进入共享文案）；列表页可在页面装修 → 表单 →「集合区块（动态列表）」绑定到集合，绑定后新建/删除条目会自动增删首页、分类或博客列表页上的卡片与链接；未绑定的列表页仍为静态卡片，可一键绑定。当前 P4/P6/P7 领域能力已在 lib/content、lib/quality、lib/delivery、lib/solutionpacks 落地并有自动化测试，但尚未接入站点 HTTP/WebUI 与 SQLite Repository；Jianye 生产发布尚未执行。

不得虚构产品单位、证书有效性、测试结果、商业承诺、性能指标或素材使用权。

## §4 执行规则

- 以仓库源码、测试和文档为事实源；未验证的能力不得标记为通过。
- 修改代码后同步更新相关文档，不保留已失效的交接记录或流水账。
- 提交前按 `docs/plan/REVIEW.md` 审查，并运行根模块、受影响嵌套模块和前端语法检查。
- `main` 允许直接推送，也可按需使用聚焦分支；提交或推送仅在用户明确要求时执行。
- Production 发布、DNS/域名变更、凭证披露和破坏性操作必须明确授权。
