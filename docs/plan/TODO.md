# SiteCreator 执行总纲

> 执行依据：`docs/plan/README.md`（计划目录工作宪法）；状态以代码、测试与 `docs/plan/FEATURE_ACCEPTANCE.md` 为事实源。

**状态日期**：2026-12-30　**项目状态**：进行中

## §1 状态总表

### 已实施与验收（P3/P6/P7 仅领域层已验收，接入待办见 §2；执行期 STEP 文档已删）

- P0 平台基础：唯一组合根、领域契约、EasyAdmin 集成与基础工程门禁。
- P1/STEP1 Executor 适配器与生命周期、P1/STEP2 Session/Event/Checkpoint/Handoff 持久化：`lib/agent`、`internal/agentstore`。
- P1/STEP3 中央 Tool Dispatcher、权限策略与一次性审批（2026-12-30）：`internal/agentpolicy`（EasyAdmin 用户权限解析、fail-closed 策略、非人类 actor 拒绝、写/外部/破坏性工具必须声明权限、破坏性动作强制审批）、`sc_tool_approval` 持久化一次性审批（绑定 run 作用域/Tool 版本/Input Hash/Action Digest，人类决策，过期与并发只消费一次）、工具生命周期事件进入 `sc_agent_event`（`tool.call`/`tool.result`/`tool.failed`）、严格 JSON 与 Schema 边界 fuzz 测试；Dispatcher 与 run 级 ToolInvoker 已在 `apps/factory` 装配（默认不注册任何 Tool）。验证：`go test ./internal/agentpolicy ./internal/agentstore ./internal/tooldispatch ./internal/toolvalidation ./internal/agenttask ./apps/factory` 通过（`docs/plan/FEATURE_ACCEPTANCE.md`）。
- P1/STEP4 EasyAdmin Task Center 交接与恢复（2026-12-30）：注册真实 `codex.cli` Executor（`internal/agentexecutor`：可用性探测、生命周期、超时/取消、事件归一化、输出上限与基础脱敏）；`apps/factory` 提供认证后的项目级 Profile/Session/Run/Retry HTTP 入口（身份来自认证上下文，Project 由组合根绑定，写请求校验 CSRF/同源，写审计）；`agenttask.RunService.Retry` 以新 Run/Event/TaskLink/task row 重试终态失败任务，大模型输出落入 `AgentCheckpoint`；真实 PersistedCenter+SQLite 端到端、提交回滚、取消与重启恢复测试通过。验证：`go test -count=1 ./internal/agentexecutor ./internal/agenttask ./apps/factory` 通过（`docs/plan/FEATURE_ACCEPTANCE.md`）。
- P1/STEP5 MCP Adapter 与统一能力入口（2026-12-30）：`apps/factory/mcp.go` 提供无状态 JSON-RPC 2.0 HTTP `POST /api/sitecreator/agent/mcp`，固定协议基线 `2026-07-28`；`initialize`/`ping`/`tools/list`/`tools/call`/`notifications/*`，仅发布冻结 Tool Registry，`tools/call` 统一进入中央 Dispatcher（Policy/审批/幂等/审计/工具事件），身份只来自 EasyAdmin 会话，Project 由组合根绑定，`_meta.sitecreator.session_id` 必须绑定当前项目 active 的 Agent Session；未知协议/工具/会话显式失败，写操作幂等键与审批令牌规则与 Run 路径一致。验证：`go test -count=1 ./...` 与全部嵌套模块通过，`TestMCPProtocolNegotiationAuthAndCatalogue`、`TestMCPToolCallPolicyParityWithRunPath` 证明 HTTP/MCP 授权等价（`docs/plan/FEATURE_ACCEPTANCE.md`）。P1 已验收归档至 `docs/done/P1_AGENT_RUNTIME_DESIGN_PLAN.md`，执行期 STEP/IMPL 文档已删除。
- P2/STEP2 Web 检查（HTTP + 浏览器采集）与 `lib/analysis` 结构分析初版、P2/STEP5 Jianye 仿站采集与重建基线：`lib/capture`、`lib/analysis`、`lib/rendering`、`tools/mirror/build.py`。
- P2/STEP1 来源登记与采集范围（2026-12-30）：`lib/discovery` 规范化网站 URI、允许域名与采集限额并拒绝凭证/本机/私网字面地址；`internal/discoverystore` 持久化 `sc_reference_source`；`apps/factory` 提供受权限/CSRF 保护的 `GET/POST /api/sitecreator/projects/{project}/sources` 与 `GET .../{sourceKey}`，写审计 `sitecreator.source.create`；`lib/capture` 补齐空路径补 `/` 的 URL 规范化。验证：`cd lib/discovery && go test ./...`、`go test ./internal/discoverystore ./apps/factory`、`cd lib/capture && go test ./...` 通过（`docs/plan/FEATURE_ACCEPTANCE.md`）；执行期 STEP 文档已删除。
- P2/STEP3 不可变证据存储（2026-12-30）：`lib/discovery/evidence.go` 定义不可变 `SourceCapture`、`SourceAsset`、`CrawlEdge`、`EvidenceFinding` 与稳定锚点；`internal/discoverystore` 落 SQLite 四表并通过 EasyAdmin `storage.Local` 内容寻址存储二进制对象（SHA-256 去重、保留期/法律保全/引用保护/项目隔离）；`apps/factory/evidence_http.go` 暴露受权限/CSRF/审计保护的 captures、content、assets、findings、edges 接口。验证：`go test -count=1 ./internal/discoverystore ./apps/factory` 通过（`docs/plan/FEATURE_ACCEPTANCE.md`）；执行期 STEP 文档已删除。
- P2/STEP4 多源适配器（2026-12-30）：`lib/discovery/adapters` 提供 `SourceAdapter`/`EvidenceSink` 契约与文本文档（TXT/Markdown/PDF/DOCX/PPTX）、代码仓库快照、OpenAPI/JSON Schema、CSV/TSV/JSON/JSONL 数据集适配器，统一输出 Capture/Finding/来源特有锚点并保留来源版本与校验和。验证：`cd lib/discovery && go test -count=1 ./... && go vet ./...`、`go test -count=1 ./internal/discoverystore` 通过（`docs/plan/FEATURE_ACCEPTANCE.md`）。P2 已验收归档至 `docs/done/P2_DISCOVERY_DESIGN_PLAN.md`，执行期 IMPL/STEP 文档已删除。
- Jianye 本地 CMS 闭环与内容运维：镜像模板 + 文本块编辑（64 路由、中英双语）、SQLite 版本历史与恢复、CMS API/WebUI、公开运行时与 `dist/` 同步、`sitecreator export` / `import` 内容快照（`docs/DEPLOY.md`）。
- CMS 双入口、结构化内容 CRUD 与品牌资产套装（2026-12-28）：并列菜单“站点装修”`/sitecreator/cms`（旧 `/sitecreator/cms/visual` 302；页面装修 / 品牌与全局 / 素材库 / 站点设置 / 智能助手）与“数据管理”`/sitecreator/data`（产品 / 产品分类 / 文章 / 单页 CRUD，列表缩略图、搜索与 12 条/页正式分页）；页面装修内可视化/表单/JSON 三模式共用草稿与保存，与数据管理共用同一份页面记录并支持深链双向跳转；模板图片槽位扫描与替换、`brand:logo` / `brand:favicon` 品牌套装、素材库上传/去重/引用保护、统一素材选择器（服务端搜索/筛选/排序/分页/键盘/弹窗内上传）；SQLite 组合根 WAL + 单连接 + busy_timeout（`docs/done/CMS_WORKBENCH_DESIGN_PLAN.md`）。集合区块（动态列表收录）：页面装修 → 表单可为产品/产品分类/文章列表页绑定集合，后端自动识别模板列表容器写入成对标记并保留静态回退，渲染时生成卡片，新建/删除条目自动增删列表卡片，可设显示条数、跳转内容管理、取消绑定恢复静态（`apps/cms/collection_blocks.go`、`lib/rendering/collection_block.go`）。
- 管理后台 Codex 智能助手（2026-12-28）：站点装修工作台「智能助手」（`/sitecreator/cms?tab=agent`），本机 `codex` CLI 子进程（`codex exec --json`，`data/` 工作根，`workspace-write`）以自然语言修改 `templates/**`、`static/**` 并通过 `sitecreator export` / `import` 修改 CMS 内容；单并发槽、运行前站点文件与 CMS 快照、变更清单、事件时间线、取消运行与一键回滚；`lib/codexcli`、`internal/agentchatstore`（`sc_chat_*` 三表）、`apps/agentchat`（7 个 API）、`cms/views/agent.js`；真实 Codex 隔离验收文件修改/回滚 10/10、CMS 修改/回滚 10/10（`docs/done/AGENT_WORKBENCH_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`）。
- Windows 桌面启动器（2026-12-29）：独立目录（`sitecreator.exe` + `data/`）一律以 exe 所在目录为运行目录；服务监听就绪 3 秒后自动用系统默认浏览器打开管理后台，存在启用超管时凭一次性本机登录票据（120 秒、单次、仅回环同源）直接进入后台，无超管/未初始化时进入首次初始化页；监听失败不打开。`lib/easyadmin` 新增 `ReadyInfo`/`WithReady` 与 `POST /api/auth/desktop-login`，`webui` 启动时读取并清除 fragment 票据；`docs/done/DESKTOP_LAUNCHER_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`。

- P3 Blueprint 工程规格（2026-12-29）：`lib/experience` 落地 JSON Schema 2020-12（`schema/blueprint.schema.json`）与 `*SchemaError`、规范化 SHA-256 Digest、不可变 `BlueprintVersion` + `BlueprintRepository`/`MemoryRepository`、Audience/Journey/IA（循环/重复 Route/孤儿引用校验）、Design System（Token 分组、ComponentContract 版本/Slots/States/Accessibility/Responsive、组件需求版本解析）、Integration/QualityProfile（九维度）/AcceptanceCase（Journey/Goal 绑定与证据类型）、结构化 `DiffBlueprints`、只追加 `BlueprintGovernance`（仅人类 `blueprint-approver` 可批准，绑定精确版本 + digest）、四个 Fixture（目录/知识库/门户/工作流）；`cd lib/experience && go test ./...` 通过（`docs/plan/P3_BLUEPRINT_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`）。领域层已验收；SQLite Repository/HTTP API 与 P1 Policy/Approval 接入待办。
- P4 通用内容/素材/工作流（2026-12-29）：`lib/content`（ContentType Schema Registry + 兼容性分类 + Migration 预览、Entry/不可变 Revision/乐观并发/Revision Diff/恢复、类型化关系与 Taxonomy、Asset 权利/来源/MIME 嗅探/授权读取/受控 Rendition/软删除审计、Editorial 状态机 + 定时发布、BCP 47 Locale Variant + 显式回退）与 `lib/solutionpacks/b2b-catalog`（FabricProduct/成分/测量/采样策略/认证/询盘 → `sales-manual-followup` 人工任务，无 Order/Payment）；SQLite DDL `db/migrations/sqlite/0001_content_core.sql`；`cd lib/content && go test ./...`、`cd lib/solutionpacks/b2b-catalog && go test ./...` 通过。领域层已验收（接入见下条）。
- P4 内容核心接入（2026-12-30）：`internal/contentstore` 实现 Content Type/Entry/Revision/关系/Taxonomy 的 SQLite 仓储与 Workflow 迁移历史、Locale Variant、Asset 元数据/派生/引用/审计持久化（`TransitionStore`/`VariantStore`/`AssetStore` 端口，素材 Blob 复用 EasyAdmin `storage.Local`）；`apps/factory/content_http.go` 提供 37 条项目级内容 HTTP 路由（权限/CSRF/写审计，401/403/409/422 端到端测试）；`cmd/sitecreator` 组合根装配。验证：`go test -count=1 ./...`（根模块含 `internal/archtest`）、`cd lib/content && go test -count=1 ./...` 通过（`docs/plan/FEATURE_ACCEPTANCE.md`）。P4 已验收归档至 `docs/done/P4_CONTENT_DESIGN_PLAN.md`，执行期 IMPL/STEP 文档已删除。
- P5 Runtime 基础（2026-12-29，STEP1/2/3/5）：`lib/rendering/runtime.go`（RuntimeManifest/EnvironmentBinding/RouteResolver：Environment→Host→Channel→Locale→Route 确定性解析，生产仅不可变 Release，激活即拒绝重复/歧义 Route，Preview 与 Production 隔离）、`assetsource.go`（WorkspaceAssetSource 拒绝 `..`/绝对路径/Symlink 逃逸；ReleaseAssetSource 不可变；TemplateEngine 按内容摘要缓存并热重载、显式失效、Watch 仅限可变工作区、模板函数白名单）、`registry.go`（Component/Section Registry：属性 JSON Schema、版本解析、AllowedComponents/Slots/MaxDepth 校验、Accessibility Hook、确定性 FixtureRenderer）、`seo.go`（canonical/OG/Twitter/JSON-LD、Sitemap+alternates、Robots）；`cd lib/rendering && go test ./...` 通过（`docs/plan/FEATURE_ACCEPTANCE.md`）。STEP4 结构化编辑器已交付：内置 Component/Section Registry 由组合根注入 `apps/cms`（组件目录 API、`composition` 校验与持久化）、共享组合渲染与设计令牌 CSS、结构编辑器（Section/组件树、Slot、JSON Schema 属性面板、素材/页面引用）、修订对比与主题令牌编辑；2026-12-30 补齐并验收：审批工作流、`RouteResolver` 接入 CMS 与 Production 不可变 Release Snapshot 接入（`docs/done/P5_RUNTIME_DESIGN_PLAN.md`）。
- P5 审批发布闭环与 RouteResolver 接入（2026-12-30）：`internal/cmsstore` 新增 `sc_cms_release` 与 `Release` 状态机（pending/approved/rejected/published/archived；幂等登记、被拒重提、发布归档旧版本、回滚激活历史版本）；`apps/cms` 将工作区内容 + 模板 + 静态资源固化为不可变 Release 快照（`releases/<sha256>`、`release-manifest.json` 绑定 Runtime/组件契约/站点版本/页数、编译校验后原子落盘）；`RouteResolver` 接入公开站点（`Hosts:["*"]`、Locale 前缀路由、Production 强制 `immutable_release` + digest），公开站点与 `/static/` 优先读取 active Release，无 Release 时直出工作区（开发直出模式）；保存只写工作区草稿，不影响已发布快照；新增 6 个 `/api/sitecreator/cms/releases*` 接口与 `sitecreator.cms.publish` 权限；WebUI 新增“发布与审批”域。验证：`go test -count=1 ./...` 与全部嵌套模块、`go vet`、`gofmt`、`go build ./...`、`node --check` 通过；Edge+Playwright 隔离实例验收（提交→批准→发布→改草稿公开不变→再发布→回滚，含结构编辑、响应式与键盘）通过（`docs/plan/FEATURE_ACCEPTANCE.md`）。
- P6 质量门禁与不可变发布（2026-12-29，STEP3–5）：`lib/quality`（Profile/Report/Digest、九维度 Fail-closed Runner、人审拒绝 Agent 与摘要不符、浏览器证据包/内容寻址存储、确定性像素与布局 Diff、遮罩审查、SEO/性能预算/链接检查、`cdpcapture` 真实 CDP 单页取证）；`lib/delivery`（可重现 Manifest、确定性 zip Bundle 与激活前校验、人类 Release 审批绑定精确质量摘要、人类授权部署、健康检查、回滚到已审批不可变 Release、只追加审计事件）；SQLite DDL `db/migrations/sqlite/0002_quality_release.sql`；`cd lib/quality && go test ./...`、`cd lib/delivery && go test ./...`、`cd lib/capture && go test ./...` 通过（`docs/plan/P6_QUALITY_RELEASE_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`）。STEP1 Connector Registry/安全与 STEP2 持久化 Sync/Webhook 经评估延期（无真实外部消费方，Jianye 询盘人工跟进）。领域层已验收；SQLite Repository/HTTP API/组合根接入待办。
- P7 Solution Pack 与升级治理（2026-12-29，STEP1/2/4）：`lib/solutionpacks/manifest`（显式 Manifest、语义版本范围、Digest）、`registry`（不可变版本、依赖/optional/冲突/兼容/循环诊断、确定性 ActivationPlan）、`upgrade`（兼容性报告、多跳迁移链、能力 Diff 预览、reversible/compensable/one_way 分类、人类 `pack-approver` 审批、有状态迁移前备份、失败恢复与可逆回滚、只追加事件）；`lib/solutionpacks/b2b-catalog` 拆分通用 `catalog` 核心（Product/Measurement/Catalog/Inquiry/人工跟进）与纺织扩展，提供 `b2b-catalog` / `textile-fabric` 显式 Manifest、干净样例 Fixture 与 `RegisterIn`；SQLite DDL `db/migrations/sqlite/0003_pack_registry.sql`；`cd lib/solutionpacks && go test ./...`、`cd lib/solutionpacks/b2b-catalog && go test ./...` 通过（`docs/plan/P7_SOLUTION_PACKS_DESIGN_PLAN.md`、`docs/plan/FEATURE_ACCEPTANCE.md`）。STEP3 第二种 Experience 经评估延期（无真实第二站点需求）。领域层已验收；SQLite Repository/HTTP API/组合根接入待办。

### 在办 STEP

在办项目：P3_BLUEPRINT、P6_QUALITY_RELEASE、P7_SOLUTION_PACKS 的“接入”（设计文档已回迁 `docs/plan/`）。P4_CONTENT 已验收归档，不再在办。

当前无在办 STEP（P4 已验收归档；P3/P6/P7 接入开始前按 `docs/plan/README.md` 宪法新建 IMPL_PLAN/STEP）。

**已评估延期（不保留 STEP 文档，决定见归档设计计划）**：P6 Connector Registry/凭证边界与持久化 Sync/Webhook（`docs/plan/P6_QUALITY_RELEASE_DESIGN_PLAN.md`，无真实外部消费方）、P7 第二种 Experience 通用性证明（`docs/plan/P7_SOLUTION_PACKS_DESIGN_PLAN.md`，无真实第二站点需求）。

## §2 下一步顺序

1. 下一在办：P3_BLUEPRINT 接入（Blueprint SQLite Repository / HTTP API / P1 Policy-Approval 打通）。P4 已验收归档至 `docs/done/P4_CONTENT_DESIGN_PLAN.md`；P5 已验收归档至 `docs/done/P5_RUNTIME_DESIGN_PLAN.md`；P2 已归档至 `docs/done/P2_DISCOVERY_DESIGN_PLAN.md`。
2. P1 后续（随首批受门禁 Tool）：人类审批创建/决策 HTTP 入口；当前 Tool Registry 默认不注册任何 Tool，审批由 `agentpolicy.ApprovalService` 创建与决策。
3. P4–P7 在 P1 边界稳定后推进：

| 阶段 | 下一工作项 | 完成标准 |
|---|---|---|
| P3 | Blueprint SQLite Repository/HTTP API 接入，并与 P1 Policy/Approval 打通（领域层已落地） | Schema、SQL、API、权限与端到端测试齐备 |
| P6 | 质量门禁、不可变 Release、Deploy 与 Rollback（领域层已落地；剩余：接入 SQLite Repository/HTTP API/组合根与真实站点基线） | 可复现构建、审批、发布、回滚和审计闭环 |
| P7 | Pack Registry、B2B Pack 与 Pack Upgrade 接入 SQLite Repository/HTTP API/组合根（已落地；第二种 Experience 延期） | Pack 版本、兼容性和升级路径可验收 |

## §3 Jianye 试点边界

当前可管理 64 条路由（34 个产品、13 个分类、2 个博客索引、5 篇文章、8 个指南/内容页、1 个作者页和首页）、站点设置、镜像文案文本块（页面 3439 条 + 页头/页脚全局 45 条，含中文翻译）、完整 JSON、图片槽位与品牌套装（`brand:logo`、`brand:favicon`）及素材库，并可在“站点装修”`/sitecreator/cms` 的真实预览中点选文案、替换图片槽位做所见即所得编辑（旧 `/sitecreator/cms/visual` 302 跳转）；非镜像页面支持表单、结构（Component/Section 组合）与 JSON 编辑；页面历史支持恢复与新版本对比。产品、产品分类、文章已在并列菜单“数据管理”`/sitecreator/data` 独立 CRUD（缩略图、搜索、12 条/页分页、结构化字段编辑、新建与删除，单页与导航引用条目受保护）；集合模板层支持商品详情 34 页共用模板、区块停用/恢复与共享文案（数据字段不进入共享文案）；列表页可在页面装修 → 表单 →「集合区块（动态列表）」绑定到集合，绑定后新建/删除条目会自动增删首页、分类或博客列表页上的卡片与链接；未绑定的列表页仍为静态卡片，可一键绑定。P4 内容核心已接入 SQLite 仓储与 HTTP API（`internal/contentstore`、`apps/factory/content_http.go`，已验收归档；WebUI 表单未做）；P6/P7 领域能力已在 lib/quality、lib/delivery、lib/solutionpacks 落地并有自动化测试，但尚未接入站点 HTTP/WebUI 与 SQLite Repository；站点侧已具备“提交发布候选 → 人工审批 → 发布上线 → 回滚”的不可变 Release 闭环（`sc_cms_release` + `releases/<sha256>` 快照），但 Jianye 生产发布尚未执行。

不得虚构产品单位、证书有效性、测试结果、商业承诺、性能指标或素材使用权。

## §4 执行规则

- 以仓库源码、测试和文档为事实源；未验证的能力不得标记为通过。
- 修改代码后同步更新相关文档，不保留已失效的交接记录或流水账。
- 提交前按 `docs/plan/REVIEW.md` 审查，并运行根模块、受影响嵌套模块和前端语法检查。
- `main` 允许直接推送，也可按需使用聚焦分支；提交或推送仅在用户明确要求时执行。
- Production 发布、DNS/域名变更、凭证披露和破坏性操作必须明确授权。
