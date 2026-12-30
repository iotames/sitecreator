# Experience 与 Capability 模型

## 一、核心术语

| 术语 | 含义 | 不应混淆为 |
|---|---|---|
| Digital Experience | 通过一个或多个 Channel 提供的一组连贯用户/机器旅程 | 单个 Page、Theme 或 CMS Record |
| Experience Kind | 主导产品形态，如 Product Catalog、Customer Portal | 功能清单 |
| Channel | Web、Email、API、Kiosk、Embedded UI 等交付载体 | 设备断点 |
| Capability | Search、Content、Form、Identity、Localization 等可复用能力 | 完整解决方案 |
| Capability Pack | 带版本、可安装的能力和契约集合 | 网站模板 |
| Solution Pack | 面向行业/场景组合的能力、领域模型、流程和模板 | 平台分叉 |
| Blueprint | 描述构建范围和成功衡量方式的版本化工程规格 | 非结构化 Prompt |
| Experience Instance | 绑定精确 Blueprint/Pack/Runtime 版本的配置实例 | Project Workspace |
| Runtime | 渲染并提供已发布体验的执行引擎 | Agent Control Plane |

## 二、Experience Kind

| Kind | 示例 | 常见能力 |
|---|---|---|
| content_site | 编辑/信息网站 | Content、Search、Localization、Navigation |
| brand_experience | 品牌故事和客户互动 | Content、Media、Campaign、Analytics |
| product_catalog | 不含 Checkout 的 B2B 目录 | Catalog、Filter、Comparison、Inquiry、Media |
| commerce_storefront | 交易型电商 | Catalog、Cart、Pricing、Inventory、Payment、Order |
| customer_portal | 登录客户自助服务 | Identity、Account、Content、Workflow、Support |
| partner_portal | 供应商/分销商工作区 | Identity、Catalog、Pricing、Document、Workflow |
| knowledge_base | 可搜索的知识库 | Content、Search、Taxonomy、Feedback |
| documentation | 产品/开发者文档 | Versioned Content、Search、API Reference |
| campaign | 获客/转化活动 | Landing Page、Form、Consent、Analytics |
| event_experience | 活动发现和报名 | Event、Schedule、Registration、Notification |
| community | 成员和讨论 | Identity、Profile、Moderation、Content |
| data_experience | Dashboard 和决策支持 | Data Connector、Visualization、Authorization |
| workflow_experience | 表单、Case、审批和自助流程 | Form、Workflow、File、Notification、Audit |
| embedded_experience | 嵌入宿主应用 | Embed Contract、隔离展示、Host Integration |
| api_experience | API 产品/开发者门户 | API Contract、Identity、Rate Policy、Documentation |

一个 Project 可以组合多种 Kind。Jianye 主要是 `product_catalog`，同时组合品牌、内容和询盘工作流能力。

## 三、Channel

规范值：`web`、`mobile_web`、`native_mobile`、`email`、`messaging`、`kiosk`、`embedded`、`api`。

Responsive Layout 是 Channel 内展示行为，不是单独 Channel。只有业务需要时才新增 Channel Adapter。

## 四、Capability 领域

| 领域 | 可复用能力 | 主要归属 |
|---|---|---|
| Identity & Access | Account、认证、授权、成员、Consent | Platform/Solution Pack |
| Content | Type、Entry、Revision、本地化、Editorial、定时发布 | Content Service |
| Asset | Upload、Metadata、Derivative、License、Provenance、Rendition | Asset Service |
| Experience Composition | Route、Page、Section、Component Registry、Theme Token | Experience/Runtime |
| Discovery | Search、Filter、Taxonomy、Navigation、Recommendation | Domain Service/Solution Pack |
| Forms/Workflow | Form Schema、Submission、State Machine、Approval、Notification | Workflow Service |
| Product/Catalog | Product、Variant、Attribute、Classification | Catalog Solution Pack |
| Commerce | Cart、Checkout、Price、Tax、Payment、Order、Refund | Commerce Solution Pack |
| Integration | API Connector、Webhook、Import/Export、Mapping、Sync | Integration Service |
| Personalization | Audience Rule、Contextual Content、Experiment | 可选 Pack |
| Analytics | Event、Funnel、Conversion、Dashboard、Telemetry | Analytics Service |
| Governance | Permission、Audit、Approval、Retention、Policy | Platform |
| Delivery | Preview、Build、Release、Deploy、Rollback | Delivery Service |

不是每种体验都使用全部能力；Pack 必须声明 Required、Optional、Incompatible 依赖。平台不默认安装未使用能力。

## 五、Blueprint 最小内容

带版本的 Experience Blueprint 至少包含：
1. Identity：Project、Experience Key/Name/Kind、Channel、Environment；
2. Purpose：问题、业务目标、成功指标、约束；
3. Audience：群体、需求、访问类别、Locale；
4. Journey：Actor、Trigger、步骤、决策、成功和失败路径；
5. IA：Route、Resource、Navigation、Search；
6. Domain Model：Content Type、Entity、Relation、Owner、事实源；
7. Design System：Token、Typography、Breakpoint、Component、交互；
8. Integration：外部系统、API/Webhook、信任与失败行为；
9. Quality：无障碍、性能、安全、隐私、SEO、本地化；
10. Acceptance：测试、证据、阈值和审批人。

Blueprint 必须可审查、可 Diff，不能是黑箱 JSON；领域 Schema 和 Component 引用必须带版本。

## 六、Capability Pack 契约

Manifest 至少包含 Pack Key/Version/Owner/Description/License、支持的 Kind/Channel、Runtime/API 兼容范围、依赖、Service/Tool/Event/Route/Permission、Schema/Migration 版本、UI Asset/Component、Secret 要求、测试和升级/回滚说明。

注册必须显式执行；禁止目录扫描或任意脚本发现。

## 七、Jianye 方案

首个试点为 B2B 纺织品发现与询盘，组合 `product_catalog`、`brand_experience`、`content_site` 和 `workflow_experience`，以及素材管理、分类、规格、服装应用指南、线索表单、联系方式和人工销售跟进。

没有真实需求证据前，排除 Cart、Checkout、Payment、Tax、Inventory Reservation、Order Fulfillment 和 ERP；这些属于独立 Commerce/Operations 边界。

## 八、Blueprint 工程规格（P3 落地）

`lib/experience` 现状（2026-12-29）：

- `Blueprint` 信封（`schema_version=1`）：Project/Experience 标识、Kind、Channels、Locales、Environments、Goals、Audiences、Journeys、Capabilities、Constraints、Components 需求、InformationArchitecture、DesignSystem、Integrations、Quality、Acceptance、Evidence。
- 结构校验：`schema/blueprint.schema.json`（JSON Schema 2020-12，内嵌），`ValidateBlueprintJSON` / `Blueprint.ValidateSchema` 返回 `*SchemaError`；业务完整性由 `Blueprint.Validate(catalog)` 返回普通 error；`Blueprint.Report(catalog)` 把错误与警告（如 `GOAL_WITHOUT_ACCEPTANCE`、`AUDIENCE_WITHOUT_EVIDENCE`）分开。
- 规范化与摘要：`Normalize` 对实体/集合排序（保留 Journey.Steps 与验收步骤顺序），`CanonicalJSON`、`Blueprint.Digest()` 为 SHA-256；`BlueprintVersion` 不可变、带 digest 与 `candidate` 状态，`BlueprintRepository`/`MemoryRepository` 为版本仓储端口与内存实现（相同最新 digest 拒绝重复候选）。
- Audience/Journey/IA：Audience 含 Needs/Constraints/AccessClass/Locales/Evidence；Journey 含 Actor/Trigger/Steps/AudienceKeys/Channels/StepBindings/DecisionPoints/Alternatives/FailurePaths/Outcomes/Evidence；IA 含 Routes/Resources/Navigation/SearchSurfaces/ExternalTargets，校验唯一 Key、重复 Route、父级循环、孤儿引用、Locales 范围；提供 IA 时每个 Journey 至少一条步骤绑定且至少一条失败或替代路径。
- Design System：`DesignSystem{Version, Tokens, Components, Evidence}`；Token 分组 color/typography/spacing/size/border/z_index/motion/breakpoint；`ComponentContract` 含版本、Slots、Variants、Properties、States、Defaults（组件局部默认值）、TokenRefs、Accessibility（Name/Role/Keyboard/Focus）、Responsive；Blueprint 的 `Components` 需求按版本（精确或主版本）解析到组件 Manifest。
- 集成/质量/验收：`IntegrationRequirement`（方向/外部系统/操作/数据类别/AuthScopes/信任级别/限速/失败模式/Capability 引用，禁止嵌入秘密字段）；`QualityProfile` 必须覆盖 functional、visual、accessibility、performance、discoverability、content_data、security_privacy、localization、resilience 九个基础维度（`BaseQualityProfile()`）；`AcceptanceCase` 绑定 Journey/Goal、步骤、预期、证据类型（screenshot/dom/network/accessibility/performance/seo/content/manual_review/log）与 automated/manual 模式，提供 Acceptance 时每个 Journey 必须被至少一个用例覆盖；`Blueprint.ImplementationPlan()` 推导实施工作项。
- 审查与审批：`DiffBlueprints` 生成结构化章节差异（envelope/goals/audiences/journeys/routes/resources/navigation/search_surfaces/external_targets/design_tokens/design_components/integrations/quality/acceptance/evidence）；`BlueprintGovernance.Review` 只追加记录，`approve` 仅允许 `kind=human` 且具备 `blueprint-approver` 角色，审批绑定版本号与精确 digest（`ErrDigestMismatch`），新候选不继承旧审批，`IsApproved` 只认精确版本 + digest；`Summary` 分开未解决假设、缺失证据与审批历史。
- Fixture：`experience.Fixtures()` 提供目录（Jianye B2B 产品目录）、知识库、客户门户、工作流四个完整 Blueprint。
## 九、Runtime、AssetSource、Component/Section Registry（P5 落地，2026-12-29）

- Runtime：`rendering.RuntimeManifest`（runtime_version、channels、component_contracts、template_capabilities）+ `rendering.EnvironmentBinding`（environment、hosts、locales、default_locale、pack_set_digest、runtime_version、content_snapshot_policy、release_digest、immutable）。`rendering.NewRouteResolver` 在激活时校验 Runtime 版本、生产绑定必须 `immutable_release` + `immutable` + `release_digest`，并拒绝重复/歧义 Route Pattern；`Resolve` 按 Environment → Host → Channel → Locale（显式 Locale > 路径 Locale 前缀 > 默认 Locale）→ Route Pattern 顺序解析，返回参数、模板、Release Digest 与 Immutable 标记；Preview 可解析可变工作区，公开生产只解析不可变 Release。`apps/cms` 已将公开站点路由交给 `RouteResolver`（`Hosts: ["*"]`，Production 绑定 active Release 的 digest），公开站点优先读取不可变快照。
- AssetSource：`rendering.AssetSource`（Read/Version/Immutable）有两种实现：`WorkspaceAssetSource`（规范化根目录内，拒绝绝对路径、`..`、Symlink 逃逸）与 `ReleaseAssetSource`（内存不可变快照）。`TemplateEngine` 缓存已解析 Go html/template，按内容摘要跟踪版本，源版本变化时自动重解析单个模板（无需重启）；`Invalidate`/`InvalidateAll` 显式失效，`Watch` 轮询监听仅用于可变工作区，不可变 Release 拒绝监听。模板函数经白名单 `FilterTemplateFuncs` 过滤。
- Component/Section Registry：`rendering.ComponentRegistry` 显式登记 `ComponentManifest`（Key、语义版本、Description、Slots、Variants、PropertySchema JSON Schema、AssetRefs、Accessibility（Name/Role/Keyboard/Focus）、Responsive）与 `SectionSchema`（AllowedComponents、MaxDepth、Slots）；`ResolveComponent` 精确版本优先、否则按主版本取最高兼容版本；`ValidateSection`/`ValidateComposition` 拒绝未知组件、不兼容版本、非法 Props、不在允许列表的组件、空必需 Slot、超出嵌套深度；`AccessibilityContract` 提供无障碍测试 Hook；`FixtureRenderer` 提供确定性测试渲染输出。组件身份与 Route/Page Type 无关。
- 共享 Renderer SEO：`rendering.BuildSEOMetadata` 从已解析页面/站点数据生成 Title/Description/Canonical/og/twitter/JSON-LD（无数据不输出，不虚构结构化声明）；`InjectSEOHead` 在 `</head>` 前插入且已存在 canonical 时幂等；`SitemapXML` 输出含 hreflang 的 Sitemap，`RobotsTxt` 指向 sitemap。
## 十、Solution Pack Manifest、Registry 与升级治理（P7 领域层 2026-12-29，接入归档 2026-12-30）

- Manifest 契约在 `lib/solutionpacks/manifest`：`key`、语义版本、`kind`（capability/solution）、Owner、License、Description、可选弃用标记、`compatibility`（ExperienceKinds、Channels、SiteCreatorAPI 范围、Runtime 范围）、`requires/optional/conflicts` 依赖、`provides`（services/tools/events/routes/schemas/migrations/components/permissions/acceptance_suites）。`Validate` 拒绝非法 key/版本/种类/自依赖/非法范围，`Digest` 为规范化 SHA-256。
- 版本范围语法：`>= > <= < = ^ ~` 与逗号/空格合取、`*`；解析不使用外部依赖。
- Registry 在 `lib/solutionpacks/registry`：显式 `Register`（同 key+version 内容不同被拒绝，重复注册幂等）、`Versions`（语义版本降序）、`Resolve` 返回确定性 `ActivationPlan`（依赖优先拓扑序 + Digest）。解析会校验 required/optional 依赖、区间冲突、ExperienceKind/Channel 兼容、宿主 API/Runtime 兼容、与已激活 Pack 或选中 Pack 的 conflicts，以及依赖环；失败返回带可操作诊断的 `ResolutionError`。
- B2B Catalog Pack 显式拆分为通用核心 `lib/solutionpacks/b2b-catalog/catalog`（Product、带 Unit/Basis/Scope/Range/Verification/Evidence 的 Measurement、Catalog 检索、Contact、Inquiry、人工 `sales-manual-followup` 跟进任务；无 Order/Payment）与 `b2b-catalog` 根包的纺织扩展 `FabricProduct`。`Manifest()` 声明通用 Solution Pack（`b2b-catalog@1.0.0`），`TextileManifest()` 声明依赖前者的 `textile-fabric@1.0.0` Capability Pack；`RegisterIn(reg)` 显式注册。`SampleCatalog()`/`SampleInquiry()` 是虚构干净样例，不含 Jianye 数据。
- 升级治理在 `lib/solutionpacks/upgrade`：`PlanUpgrade` 生成兼容性报告、迁移链（支持多跳）、能力新增/移除、受影响数据、是否可逆与是否必须先备份的 Preview，并绑定 Digest；目标弃用、License 不在白名单、宿主不兼容、无迁移路径均失败并给出诊断；迁移分为 reversible / compensable / one_way。
- `Service.Apply` 要求人类 `pack-approver` 绑定精确 Plan Digest，有状态迁移必须先经 `DataMigrator.Backup` 取得 Checkpoint；迁移失败对可逆路径自动 Restore。`Rollback` 仅允许全部迁移可逆的升级；单向/补偿型返回 `ErrRollbackUnsupported` 并要求从 Checkpoint 恢复。事件只追加，Registry 保留旧版本使历史 Release 可继续解析。
- 当前边界：Registry/Upgrade 已通过 `Repository`/`Store` 端口接入 `internal/packsstore` SQLite 仓储（`db/migrations/sqlite/0003_pack_registry.sql` 四表）并支持重启恢复；`apps/factory/pack_http.go` 提供项目级 HTTP API，`cmd/sitecreator` 显式注册 `b2b-catalog`/`textile-fabric` 并装配 `SnapshotMigrator`（EasyAdmin 内容寻址检查点）；第二种 Experience（原 P7 STEP3）经评估延期，当前无真实第二站点需求。
