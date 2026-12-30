# SiteCreator 数据模型

**状态**：平台级逻辑模型。精确 SQL Schema 随对应阶段实施，并同步数据字典、Migration 和测试。

## 一、存储规则

- EasyAdmin 在公开契约范围内提供身份、权限、审计、配置、Task、SQL、日志和文件存储。
- SiteCreator 管理数字体验工程与交付的业务实体。
- 使用 SQL-first Repository 和显式 DDL。领域库不得建立数据库连接或导入 DB Driver。
- 初期使用已验证 SQLite 基线；PostgreSQL 必须通过集成、并发和恢复测试后才可声明支持。
- 内部可用数值 ID 关联；公开资源使用稳定且非连续的 Resource Key。
- 可变实体维护 created/updated 时间和操作者；Event、Audit、Approval、Release History 采用追加式记录，不做软删除。
- 时间持久化为 UTC，接口传输 RFC3339。
- 稳定关系使用关系字段；JSON 用于带版本 Schema、灵活 Payload、Blueprint 和 Snapshot。
- 每个 Project 查询均验证 Project/Experience Scope，并在 Repository/Service 边界验证租户隔离。

## 二、主要聚合

### 平台与项目

| 实体 | 主要字段 | 关系 |
|---|---|---|
| Organization | id、org_key、name、status | Workspace、成员和策略 |
| Workspace | id、org_id、workspace_key、name、status | Project、Repository、Environment Policy |
| Project | id、workspace_id、project_key、name、status、owner、workspace_root | 来源、Blueprint、Agent、Experience、Task |
| Environment | id、project_id、env_key、kind、config_ref、policy_ref | Dev/Preview/Staging/Production |
| Experience | id、project_id、experience_key、name、primary_kind、status | Channel、Blueprint、Instance、Content、Release |
| ExperienceChannel | id、experience_id、channel、locale_scope、route_domain | 多 Channel |
| ExperienceInstance | id、experience_id、environment_id、pack_set_digest、runtime_version、state | 不可变版本绑定 |

### Discovery 与 Evidence

| 实体 | 主要字段 | 关系 |
|---|---|---|
| ReferenceSource | id、project_id、source_key、source_type、uri、authorization_state | 网站、仓库、文档、API、上传或人工来源 |
| InspectionRun | id、project_id、source_id、status、started_at、completed_at、policy_version | 检查历史 |
| SourceCapture | id、run_id、locator、captured_at、content_type、object_key、checksum | HTML、截图、PDF、API 响应、图片或文本快照 |
| EvidenceFinding | id、run_id、finding_type、subject_key、evidence_refs、confidence、status | 观察、推断、冲突、缺口 |
| SourceAsset | id、source_id、asset_key、media_type、object_key、checksum、rights_status | 来源素材 |
| CrawlEdge | id、run_id、from_locator、to_locator、relation_type、status | 链接/导航关系图 |

Capture 创建后不可修改；Finding 可以修订，但必须保留原始证据和分析器/模型来源。

### Experience Design

| 实体 | 主要字段 | 关系 |
|---|---|---|
| Blueprint | id、experience_id、version、schema_version、status、document_json | Candidate/Approved 版本 |
| Audience | id、blueprint_id、audience_key、name、needs_json | 用户群体 |
| Journey | id、blueprint_id、journey_key、actor、trigger、outcome、steps_json | 用户/机器旅程 |
| InformationNode | id、blueprint_id、node_key、parent_id、node_type、route_pattern | Route/Resource/Navigation |
| DesignSystemRef | id、blueprint_id、pack_key、version、token_digest | Design System 版本引用 |
| IntegrationRequirement | id、blueprint_id、key、direction、contract_ref、trust_level | 集成要求 |
| AcceptanceCase | id、blueprint_id、case_key、profile、steps_json、expected_json | 自动/人工验收 |
| BlueprintApproval | id、blueprint_id、version、actor_id、decision、comment、created_at | 追加式设计审批 |

Blueprint 主文档带版本并可 Diff；主要可查询实体仍需规范化建模，不能用单个不透明 JSON 冒充完整数据模型。

### Capability 与 Solution Pack

| 实体 | 主要字段 | 关系 |
|---|---|---|
| Pack | id、pack_key、pack_kind、owner、license、status | Capability/Solution Pack |
| PackVersion | id、pack_id、version、manifest_json、source_commit、compatibility | 不可变版本 |
| PackDependency | id、pack_version_id、dependency_key、version_range、dependency_kind | Required/Optional/Conflicting 依赖 |
| ProjectPackBinding | id、project_id、pack_version_id、config_json、status | Project 选用的 Pack |
| PackMigration | id、pack_version_id、from_version、to_version、migration_ref | 升级关系 |

Pack 激活显式执行；Release 记录不可变 Pack Set Digest。

### Content 与 Asset

| 实体 | 主要字段 | 关系 |
|---|---|---|
| ContentType | id、project_id、pack_version_id、type_key、schema_version、schema_json | 内容类型 |
| ContentEntry | id、project_id、content_type_id、entry_key、slug、status、current_revision | 可复用内容实体 |
| ContentRevision | id、entry_id、revision_no、data_json、provenance_json、author、created_at | 不可变内容历史 |
| ContentRelation | id、from_entry_id、relation_type、to_entry_id | 类型化关系 |
| Taxonomy / TaxonomyTerm | id、project_id、taxonomy_key、term_key、parent_id、name | 分类和层级分类项 |
| Asset | id、project_id、object_key、media_type、checksum、rights_status、provenance_json | 素材元数据 |
| AssetRendition | id、asset_id、rendition_key、object_key、width、height、format | 派生素材 |
| LocaleVariant | id、owner_type、owner_id、locale、revision_id、translation_state | 本地化版本 |
| EditorialTransition | id、subject_type、subject_id、from_state、to_state、actor、reason、created_at | 编辑状态迁移 |

Page Composition 与复用内容分离：Page 有序引用 Section，Section 引用 Component Manifest 和 ContentEntry，不能在多个页面重复复制同一产品事实。

### 当前已落地的 Jianye CMS 表

当前 CMS 闭环使用 SQLite 的七个显式表，DDL 位于 `internal/cmsstore/sqlite/sitecreator/`：

| 表 | 字段与约束 | 说明 |
|---|---|---|
| `sc_cms_site` | `project_key TEXT PRIMARY KEY`、`name TEXT NOT NULL`、`version INTEGER NOT NULL CHECK (version >= 1)`、`document_json TEXT NOT NULL`、`updated_at TEXT NOT NULL`、`updated_by TEXT NOT NULL DEFAULT ''` | 每个项目一行当前站点设置；`document_json` 存版本化 `SiteContent`，名称同时提升为可查询列。 |
| `sc_cms_page` | `project_key`、`route` 联合主键；`title`、`template`、`version`、`document_json`、`updated_at`、`updated_by` 均非空（`updated_by` 默认空串）；`FOREIGN KEY (project_key)` 关联 `sc_cms_site` 并级联删除；索引 `(project_key, title)` | 每个项目每个规范化路由一行当前页面文档；`document_json` 存版本化 `PageContent`。 |
| `sc_cms_site_revision` | `id INTEGER PRIMARY KEY AUTOINCREMENT`、`project_key`、`version`、`document_json`、`created_at`、`created_by`；唯一键 `(project_key, version)` | 站点设置的追加式历史快照。 |
| `sc_cms_page_revision` | `id INTEGER PRIMARY KEY AUTOINCREMENT`、`project_key`、`route`、`version`、`document_json`、`created_at`、`created_by`；唯一键 `(project_key, route, version)`；索引 `(project_key, route, version DESC)` | 页面的追加式历史快照；查询历史按版本倒序，最多返回 50 条。 |
| `sc_cms_asset` | `id INTEGER PRIMARY KEY AUTOINCREMENT`、`project_key`、`sha256`、`filename`、`mime`、`size`、`width`、`height`、`url`、`created_at`、`created_by`；唯一键 `(project_key, sha256)`；索引 `(project_key, created_at DESC)` | 素材库元数据；同一项目相同内容（SHA-256）只存一条。不设外键到站点文档，绑定关系存于 `SiteContent.asset_slots` 并以素材 `url` 关联。 |
| `sc_cms_created_page` | `project_key`、`route` 联合主键；`created_at`、`created_by`（默认空串） | 标记通过“内容管理”新建的页面条目，用于条目列表“新建”标签与删除后清理；条目本体仍是 `sc_cms_page` 同一行记录，删除单页或导航引用条目时同时移除标记。 |
| `sc_cms_release` | `id INTEGER PRIMARY KEY AUTOINCREMENT`、`project_key`、`digest`（SHA-256）、`status`（`pending`/`approved`/`rejected`/`published`/`archived`）、`site_version`、`page_count`、`created_by`/`created_at`、`decided_by`/`decided_at`/`decision_note`、`published_at`；唯一键 `(project_key, digest)`，索引 `(project_key, status, id DESC)` | 不可变内容快照的审批与发布状态机；快照目录为 `<siteDir>/releases/<digest>/`（含 `runtime-manifest.json`、`content/site.json`、`content/pages.json`、`templates/**`、`static/**` 与 `release-manifest.json`） |

CMS 版本与流转规则：

- 首次启动会为不存在的站点写入 `site.json`、为不存在的页面写入 `pages.json` 并记录 v1 历史；已有站点与页面不会被覆盖，缺失页面会补齐。之后数据库是当前内容事实源，重启不会覆盖已有修改。
- 更新时在单个事务内校验 `base_version`、递增当前版本、写回 `document_json` 并追加同版本历史；并发更新返回 409。
- 历史恢复读取指定历史版本，将其文档作为新版本写回当前表并追加新历史，不删除或改写旧版本。
- 数据库提交后再执行 `rendering.ExportContent` 与 `RenderStatic`：原子写回 `site.json`、`pages.json`、`runtime-manifest.json`、派生集合和 `dist/`。导出失败不回滚已提交内容，API 返回 `preview_updated=false`，公开站点继续从数据库动态读取。
- 页面文档至少校验路由一致、标题/模板非空、标题不超过 300 字符、摘要不超过 1000 字符、区块不超过 500 个、页面翻译仅支持 `en-US`/`zh-CN`；站点名称不超过 200 字符、语言代码不超过 32 字符。站点实际启用语言受 `SITECREATOR_ENABLED_LOCALES` 策略约束（默认仅 `en-US`）：未允许语言必须 `enabled=false`，默认语言必须落在允许集合内，否则站点校验返回 422；停用语言的 `translations` 原样保留，后续开启即可复用。
- 镜像页面在 `PageContent.mirror` 保存 `{template, text_blocks[], collection_blocks[]}`：`text_blocks` 的 `key` 形如 `p:<slug>:<hash>`，每条含 `label`、`original`（源站原文）、`value`（默认语言文本）与 `translations`（`zh-CN` 等）；`SiteContent.mirror_blocks` 存页头/页脚的 45 条全局文案（key 形如 `g:<hash>`）。校验要求 `mirror.template` 非空、key 唯一非空、每页不超过 5000 条、单条文本不超过 20000 字符。`collection_blocks` 为可选的集合区块绑定数组，元素 `{key, collection, limit, title}`，`collection` 取 `products` / `product-categories` / `articles`，`limit` 0 表示不限制（默认 12，最大 48）；`PageContent.collection` 是渲染前的运行时归属标注，不落库。
- 结构化页面：`PageContent.composition` 为可选 `PageComposition`（`page_key`、`sections[]`），Section 节点为 `{key, component_key, component_version, props, slots}`，`props` 按组件 Registry 中的 JSON Schema 校验。`cmsstore` 限制 `page_key` ≤ 300 字符、顶层 Section ≤ 500、递归节点总数 ≤ 2000；组件类型、版本、Slot 允许项与深度由 `lib/rendering` 的 Component/Section Registry 校验。`SiteContent.design_tokens` 保存设计令牌（`colors`、`font_families`、`css_variables`、`breakpoints`），渲染时转为 `:root` CSS 变量。
- 站点文档 `SiteContent.template_groups[]` 保存集合模板层配置：`{collection, blocks: [{key, anchors: [elementor锚点id...], disabled}], text_blocks: [{key(原文10位摘要), label, original, value, translations}]}`；集合取 `products` / `product-categories` / `articles`，随 `sc_cms_site` 版本、修订与快照同源存储，不新增表；模板文件本身不被改写，渲染时按停用区块锚点原始字节区间移除元素，文案按“单页覆盖 ＞ 模板共享 ＞ 页面原文”生效，条目数据字段（产品名称与 TH/TD 规格）不进入模板共享文案。
- 镜像模板文件位于 `templates/mirror/<slug>.html`，由 `runtime-manifest.json` 的 `mirror_templates`（模板名 → 相对路径）登记；模板文本占位为 `@@CMS:<key>@@`，另有 `@@CMS:title@@`、`@@CMS:description@@`、`@@CMS:locale-switcher@@`，渲染时替换并做 HTML 转义，未匹配的占位会被清除。
- 图片槽位存于 `SiteContent.asset_slots`（JSON 对象，键为槽位 key，值为素材 URL）。普通槽位 key 是模板中的原始图片路径；`brand:logo`、`brand:favicon` 为品牌聚合槽位。`ScanImageSlots` 扫描 `templates/mirror/` 中的 `<img src/srcset>`、`<link rel="icon">` 与内联 `url(/static/…)`；渲染时命中槽位的图片改写 `src` 并移除旧的 `srcset`/`sizes`，单独槽位优先于品牌槽位。槽位绑定通过 `SetAssetSlot` 事务写入站点文档、递增站点版本并追加 `sc_cms_site_revision`，与站点设置共用乐观锁与历史。
- 内容集合归属按页面路由推导，不新增第二份内容表：`/product/*` → `products`；`/product-category/*` → `product-categories`；`/blog/*` 或博客索引模板（`mirror-blog`）链接到的文章路由 → `articles`；其余 → `pages`。条目结构化字段直接来自 `PageContent.mirror.text_blocks`（产品取 `TH`/`TD` 成对文本块，标题与摘要取页面 `Title`/`Description`；列表用模板首个非 SVG/Logo 内容图作缩略图并应用槽位绑定）；新建条目克隆同集合模板与文本块并重写 key 前缀（`p:<route-slug>:<hash>`），模板写入 `templates/mirror/<slug>.html`，路由写入 `runtime-manifest.json`。
- 上传的素材文件写入 `<siteDir>/static/uploads/<sha256>.<ext>`，仅接受 PNG/JPEG/WebP/GIF（按内容嗅探 MIME），单文件不超过 8 MB，不接受 SVG；文件名去路径后只作展示。
- 发布版本（`sc_cms_release`）记录不可变快照：快照先写临时目录，经 `rendering.LoadWithComponents` 编译校验并计算目录 SHA-256 后原子移动到 `<siteDir>/releases/<digest>/`；同一 `(project_key, digest)` 幂等登记，被拒绝（`rejected`）后重新提交会重置为 `pending`。状态流转：`pending → approved → published`（旧的 `published` 转 `archived`）、`pending → rejected`；只有曾 `published` 的版本可以 `rollback` 重新激活。公开站点优先读取 active `published` 快照，无 active Release 时直出工作区。删除素材前由应用服务检查 `asset_slots` 是否引用其 `url`：仍被引用时返回 409 且不删文件与记录；未引用时删除记录并清理磁盘文件（仅限 `<sha256>.<ext>` 命名）。

**内容快照（格式版本 1）**：`sitecreator export` / `sitecreator import` 通过单个 JSON 文件迁移 CMS 当前内容，顶层结构为 `{format, format_version, exported_at, project_key, site_version, site, pages}`，其中 `format` 固定为 `sitecreator.cms.snapshot`、`format_version` 当前为 `1`，`site` 是 `SiteContent`、`pages` 是 `PageContent` 数组。快照只包含当前站点与页面文档（含 `site.asset_slots` 绑定），不包含账号、审计、任务、修订历史、素材元数据记录和媒体文件；跨环境恢复槽位绑定时需另行迁移 `<siteDir>/static/uploads/` 文件。`DecodeSnapshot` 严格拒绝未知字段和尾随 JSON；导入时复用站点/页面校验（含规范化路由和重复路由检查）。目标项目不存在时导入为 v1；已存在且未传 `replace` 时整个导入回滚；`replace=true` 时为站点和同路由页面追加新版本，移除快照中不存在的当前页面但保留其历史修订，重新导入同一路由时版本号接在历史最大版本之后。

### Agent 与执行

| 实体 | 主要字段 | 关系 |
|---|---|---|
| AgentProfile | id、project_id、profile_key、role、executor_key、policy_ref、status、config_json、config_version | 项目级 Agent 配置 |
| AgentSession | id、project_id、profile_id、executor_key、status、context_version、summary、last_sequence | 平台持有的 Session |
| AgentEvent | event_id、project_id、session_id、sequence_no、event_type、schema_version、actor、correlation/causation、payload、occurred_at | 追加式事件流 |
| AgentCheckpoint | id、project_id、session_id、sequence_no、schema_version、summary、state_json | 已提交事件序列上的状态快照 |
| AgentHandoff | id、project_id、session_id、from_executor、to_executor、reason、actor、status、context_json、时间 | 显式 Executor 交接 |
| ToolExecution | id、project_id、session_id、task_id、tool_key、version、input_hash、idempotency_key、status | Tool 调用审计 |
| PolicyDecision | id、actor、project_id、resource、action、decision、policy_version、reason | 权限判定 |
| ToolApproval | id、project_id、session_id、run_id、actor、tool、version、input_hash、action_digest、token_hash、status(pending/approved/rejected/consumed)、requested_by、decided_by、expires_at、consumed_at | 人类一次性动作审批；只存 token 摘要 |
| TaskLink | id、project_id、session_id、run_id、easyadmin_task_no、task_kind、attempt_no、state | Agent Run 与 EasyAdmin Task 关联 |

`lib/agent` 只包含领域模型和 Repository Port；SQLite SQL Adapter 位于 `internal/agentstore`。Session 状态与生命周期 Event 必须事务原子提交。Event 在 Session 内按唯一、单调 Sequence 追加；Checkpoint 不得超出已提交序列，Replay 必须拒绝事件缺口和错误 Scope。

EasyAdmin 是唯一通用 Task Engine；SiteCreator 只持有 AgentTaskLink 和业务状态，不另建 Scheduler。

**工具审批（`sc_tool_approval`）**：绑定精确 run 作用域、Tool 名/版本、`input_hash` 与 `action_digest`。`token_hash` 唯一，原始 token 只在签发时返回一次；状态机 `pending → approved/rejected → consumed`，由条件 UPDATE 保证只有一次 `approved → consumed`，且过期后不可消费。审批人必须是人类（`EventActorHuman`）。决策保留 `decided_by`/`decided_at`，消费记录 `consumed_at`。

### 管理后台智能助手对话表

`internal/agentchatstore` 在同一个 SQLite 数据库上幂等创建三张表（DDL 位于 `internal/agentchatstore/sqlite/sitecreator/`），与 `sc_agent_*` 通用 Agent 表相互独立：

| 表 | 字段与约束 | 说明 |
|---|---|---|
| `sc_chat_session` | `id TEXT PRIMARY KEY`、`project_key`、`title`、`created_by`、`created_at`、`updated_at`；索引 `(project_key, updated_at DESC)` | 一次智能助手对话会话；标题为空时默认“新的对话”，首条消息会截断更新标题。 |
| `sc_chat_message` | `id TEXT PRIMARY KEY`、`session_id`、`seq INTEGER`、`role CHECK IN ('user','assistant')`、`content`、`run_id`、`created_at`；唯一索引 `(session_id, seq)` | 会话消息流，按 `seq` 升序；保存用户消息、助手最终回复与回滚提示。 |
| `sc_chat_run` | `id TEXT PRIMARY KEY`、`session_id`、`status CHECK IN ('running','succeeded','failed','cancelled')`、`prompt`、`context_json`、`thread_id`、`events_json`、`changes_json`、`reply`、`error`、`snapshot_dir`、`rollback_ready INTEGER`、`rollback_reason`、`created_by`、`started_at`、`finished_at`；索引 `(session_id, started_at DESC)` | 一次 Codex 执行记录：`events_json` 是事件时间线（最多 500 条），`changes_json` 是文件变更清单（`{path, action: add\|modify\|delete, size, backup}`），`snapshot_dir` 指向 `data/agent-chat/snapshots/<runID>/`。`cms_rollback_ready` 不落库，读取会话详情时按同目录 `cms.json` 是否存在计算。 |

智能助手快照与回滚语义：

- 运行前对 `templates/**`、`static/**`（备份排除大体积 `static/source/**`）与 `runtime-manifest.json` 生成指纹清单，并把可回滚文件复制到 `data/agent-chat/snapshots/<runID>/before/`；同时用 `sitecreator export` 导出 CMS 快照到同目录 `cms.json`。
- 运行结束后按前后清单计算 `changes_json`；若有改动或删除位于 `static/source/**`、缺少运行前备份、单文件超过 20 MB 或本次改动总量超过 200 MB，则该次运行仍可查看，但 `rollback_ready=false` 且回滚返回 409 并给出原因。
- 回滚先按变更清单恢复/删除文件（`modify`/`delete` 写回备份，`add` 删除新增文件），再通过 `sitecreator import --replace` 恢复 CMS 并重建 `dist/`、同步站点内容文件；路径一律经 `safeJoin` 校验不得越出站点目录。
- 服务启动时 `FailInterruptedRuns` 把残留的 `running` 记录标记为 `failed`（“服务重启，运行已中断”），避免界面永久等待。

### Runtime、Quality、Release 与 Integration

| 实体 | 主要字段 | 关系 |
|---|---|---|
| RuntimeManifest | runtime_version、compatibility、manifest_json | Runtime 能力 |
| ComponentManifest | pack_version、component_key、version、schema_json、template_ref | 组件契约 |
| RouteDefinition / PageComposition | route_key、pattern、content_ref、sections_json、version | 路由和页面结构 |
| PreviewSession | instance_id、workspace_revision、expires_at、status | 可变预览 |
| Build / QualityRun | source_commit、content_snapshot、pack_digest、artifact_key、profile、report | 构建和质量证据 |
| Release | experience_id、release_no、build_id、status、approver | 不可变 Release |
| Deployment / RollbackEvent | release_id、environment_id、target、result、actor、reason | 部署和回滚 |
| ConnectorDefinition / Connection | connector_key、version、credential_ref、config_json | 外部连接 |
| ExternalMapping / SyncRun | local/external type、mapping、direction、cursor、status | 数据映射/同步 |
| WebhookEndpoint / Delivery | project_id、event_filter、secret_ref、event_id、attempts、next_retry_at | 持久化投递 |

## 三、关键关系与不变量

~~~text
Organization -> Workspace -> Project
Project -> ReferenceSource -> InspectionRun -> Capture/Finding
Project -> Experience -> Blueprint -> Audience/Journey/IA
Experience -> PackVersion -> Component/Schema/Tool
Experience -> ContentType -> Entry -> Revision/Relation
Experience -> Route -> PageComposition -> Section -> Component
ExperienceInstance -> Build -> QualityRun -> Release -> Deployment
Project -> AgentProfile -> Session -> Event/ToolExecution/Handoff
Project -> Connection -> Mapping/Sync/Webhook
TaskLink -> EasyAdmin Task Center
~~~

- Project/Experience/Pack/Content Type/Entry/Route Key 在声明范围内唯一。
- Route 在 Experience/Channel/Locale 范围内唯一。
- 每个 Content Revision 绑定 Schema Version 和 Provenance。
- Component 必须与 Pack/Runtime 版本兼容。
- Release 后 PackVersion/RuntimeManifest 不可变。
- 已批准 Blueprint 不可原地修改。
- Tool Idempotency Key 按 Project/Tool 作用域限定；不同 Input Hash 必须冲突。
- AgentEvent Sequence 在 Session 内唯一且单调。
- 外部调用不能跨越长时间数据库事务。
- Release 绑定 Source Commit、Pack Digest、Runtime、Content Snapshot、Config、Quality 和 Approval。
- 跨 Project/Organization 访问必须由 Service/Repository 验证。
- 未知单位、不确定来源值和未核实声明必须保持未确认。

## 四、数据流与事务规则

1. Project Service 创建 Project/Workspace 并登记来源。
2. Discovery Worker 保存不可变 Capture 和 Provenance。
3. Analysis 生成 Finding，不改写来源快照。
4. Blueprint Service 创建 Candidate，审批独立记录。
5. Pack Composition 解析兼容版本。
6. Content Service 创建绑定 Schema 的 Entry/Revision。
7. Runtime 通过版本化 Component 渲染 Preview 或 Release Snapshot。
8. Quality Worker 生成可复现报告。
9. Delivery Service 审批、切换环境并记录结果。
10. Integration Service 独立持久化 Sync/Webhook 状态。

事务只覆盖必须原子化的本地操作。不得在数据库事务中执行模型调用、Browser Session、HTTP、文件上传或长时间 Build。Tool 外部执行前先提交幂等记录/Task；Webhook 发送前先持久化 Pending Delivery；Release 必须先完成 Artifact 和 Quality 再审批和切换环境。

具体聚合按阶段增量实施。每个切片必须同时具备 DDL、索引/约束、Migration、Repository、API/Tool Schema 和测试；不得提前创建所有未来表。

### Discovery 来源登记（P2/STEP1 落地，2026-12-30）

- 模块：`lib/discovery/source.go`、`internal/discoverystore`、`apps/factory/discovery_http.go`。
- SQLite 表 `sc_reference_source`：`id`、`project_id`、`source_key`、`source_type`、`uri`、`authorization_state`、`capture_mode`、`allowed_hosts_json`、`limits_json`、`notes`、`created_at`、`updated_at`；`(project_id, source_key)` 唯一，并按 `(project_id, source_type, source_key)` 建索引；索引脚本 `internal/discoverystore/sqlite/sitecreator/reference_source*`。
- `ReferenceSource` 持久化规范化后的 URI、允许域名与采集限额；网站来源禁止 URL 内嵌凭证和本机/私网字面地址，执行采集时仍由 `lib/capture` 在解析与连接前拒绝私网目标。来源登记创建后不可变。

### Discovery 不可变证据存储（P2/STEP3 落地，2026-12-30）

- 模块：`lib/discovery/evidence.go`、`internal/discoverystore/evidence.go`、`internal/discoverystore/object_store.go`、`apps/factory/evidence_http.go`。二进制内容通过 EasyAdmin `storage.Local` 按 SHA-256 内容寻址保存（对象键 `<sha256 前两位>/<sha256>`），同项目同内容去重。
- `sc_source_capture`：`id`、`project_id`、`source_key`、`source_type`、`location`、`final_location`、`capture_mode`、`mime`、`object_key`、`sha256`、`size`、`http_status`、`extractor_version`、`rights_state`、`legal_hold`、`retain_until`、`metadata_json`、`captured_at`、`created_at`；外键 `(project_id, source_key)` → `sc_reference_source`；索引按来源时间倒序、SHA-256 与对象键。Capture 创建后不可修改，修正必须新建 Capture。
- `sc_source_asset`：`id`、`project_id`、`source_key`、`capture_id`、`location`、`asset_kind`、`mime`、`object_key`、`sha256`、`size`、`extractor_version`、`rights_state`、`captured_at`、`created_at`；`capture_id` 外键 `ON DELETE RESTRICT`。
- `sc_crawl_edge`：`id`、`project_id`、`source_key`、`from_location`、`to_location`、`relation`、`status`、`skip_reason`、`depth`、`created_at`；索引按来源与创建时间倒序。
- `sc_evidence_finding`：`id`、`project_id`、`source_key`、`capture_id`、`kind`、`statement`、`anchor_json`、`details_json`、`extractor_version`、`rights_state`、`created_at`；`capture_id` 外键 `ON DELETE RESTRICT`。`anchor_json` 保存页面、DOM Selector、行、页码、Commit/File/Line 或 JSON Pointer 等稳定锚点。
- 删除语义：保留期未到或 `legal_hold=1` 的 Capture 拒绝删除；仍被 SourceAsset 或 EvidenceFinding 引用的 Capture 拒绝删除（409）；权利状态禁止保存返回 422；所有记录按项目隔离。

### Experience Blueprint 版本与审批（P3 落地，2026-12-29）

- 持久化（2026-12-30）：`internal/experiencestore.Store` 实现 `experience.BlueprintRepository`（`sc_blueprint_version`：project_key + experience_key + version 主键，版本号在事务内按 MAX+1 递增，同最新 digest 候选拒绝为 `ErrBlueprintDuplicate`，blueprint JSON 不可变）与 `experience.GovernanceStore`（`sc_blueprint_governance` 只追加）；`db/migrations/sqlite/0004_blueprint.sql` 为脚本源。`MemoryRepository` 仍保留用于领域层测试。HTTP API 见 `apps/factory/experience_http.go`（`/api/sitecreator/projects/{project}/blueprints...`），批准需平台权限 `sitecreator.blueprint.approve`。
- 治理：`BlueprintGovernance` 只追加记录（ID/Project/Experience/Version/Digest/Decision/Actor(JSON)/Reason/PolicyVersion/CreatedAt）；approve 事实仅来自人类 `blueprint-approver`，审批有效性 = 精确 version + digest。
- 版本语义：编辑一律 `CreateCandidate` 生成新版本；旧版本审批历史保留但只对旧版本生效；`candidate` 状态不因存在旧审批而变为已批准。
### 通用内容、素材与工作流（P4 落地，2026-12-29）

- 模块：`lib/content`（`registry.go`/`entries.go`/`assets.go`/`workflow.go`/`localization.go`）、`lib/solutionpacks/b2b-catalog`；SQLite DDL 见 `db/migrations/sqlite/0001_content_core.sql`（表 `sc_content_type`、`sc_content_entry`、`sc_content_revision`、`sc_content_relation`、`sc_taxonomy_term`、`sc_taxonomy_binding`、`sc_asset`、`sc_asset_rendition`、`sc_asset_reference`、`sc_asset_audit`、`sc_content_transition`、`sc_content_locale_variant`）。
- 持久化（P4 接入，2026-12-30）：`internal/contentstore.Store` 实现 `content.Repository`（Entry/Revision）与关系/Taxonomy 读写，ContentType 登记写入 `sc_content_type`（含 `description`、`localized` 列）；`db/migrations` 嵌入 0001 脚本，`contentstore.New` 幂等建表并从 `sc_content_type` 恢复注册表。`workflow.go`（`sc_content_transition` 只追加）、`localization.go`（`sc_content_locale_variant` upsert）、`asset.go`（`sc_asset` / 派生 / 引用 / 审计）分别实现 `content.TransitionStore` / `VariantStore` / `AssetStore`，重启后状态保留；素材 Blob 经 `contentstore.LocalBlobStore` 复用 EasyAdmin `storage.Local` 内容寻址存储；引用为幂等集合语义。HTTP API 由 `apps/factory/content_http.go` 提供（`/api/sitecreator/projects/{project}/content/...`，见 `docs/API.md`），`cmd/sitecreator` 组合根装配。
- ContentType：Key + Pack + 语义版本 + Lifecycle + JSON Schema（2020-12）；注册前校验 Schema；`ValidatePayload` 按精确版本校验；`ClassifyChange` 输出 compatible / conditionally_compatible / breaking；`SchemaMigration` + `PreviewMigration`/`ApplyMigration` 仅用于写入新 Revision，历史 Revision 保留原 Schema 版本；`MemoryRepository.UpdateDraftVersion` 显式升级新 Revision 的 ContentType 版本。
- Entry/Revision：稳定公开 Key（`project + experience` Scope 内唯一）、不可变 Revision（记录 Schema 版本、Actor、Provenance）、乐观并发（`ErrRevisionConflict`）、`DiffRevisions` 字段级差异、`RestoreRevision` 恢复为新 Revision；`Relation`（references/variant_of/belongs_to/related/replaces）与 `TaxonomyTerm`/`TaxonomyBinding` 校验同 Scope 归属与循环；`Scope.Validate` 在服务与仓储层双重校验。
- Asset：`Upload`（大小/MIME 嗅探/扩展名一致/校验和）、`Rights`（License、权利主体、允许用途、过期、审核状态、Reviewer）、`ReadAuthorized`（production 必须 `cleared` 且未过期且允许 production 用途；preview 拒绝 rejected）、`AddReference`/`Delete`（有引用默认拒绝；软删除保留 Blob 与只追加审计）、`CreateRendition`（仅允许注册的 thumbnail/preview，记录 Transform 与来源 SHA-256）。
- Workflow：默认状态机 draft → in_review → (changes_requested | approved) → (scheduled → published) → archived，角色 Author/Reviewer/Approver/Publisher；迁移历史只追加；`Schedule` + `PublishDue` 定时发布；内容状态与 Build/Release 审批/Deploy 分离。
- Localization：BCP 47 校验、`LocaleVariant` 记录源语言/翻译 Revision/Reviewer/状态；`MarkReviewed` → `ApproveLocale` 顺序约束；`Resolve` 缺失时显式 `fallback`（`FallbackUsed=true`、`EffectiveStatus=fallback`），不继承被回退变体的已批准状态。
- Jianye 领域包 `lib/solutionpacks/b2b-catalog`：`FabricProduct`（Key/SKU 唯一）、有序 `FiberComposition`、`FabricConstruction`、`FabricMeasurement`（Value/Unit/Basis/Scope/Verification/Evidence；未知依据必须 unverified；总宽 `fabric.width.total` 与可用宽 `fabric.width.usable` 分列）、`SamplingPolicy`（in-force 需完整字段与证据）、`GarmentApplication`/`BuyingGuide`/`CompanyClaim`/`CertificationEvidence`/`ContactPerson`、`Inquiry` 与 `InquiryService.SubmitSwatchRequest` 生成 `sales-manual-followup` 人工任务；不包含 Order/库存/Payment/ERP。JSON Schema：`schema/fabric-product.schema.json`、`schema/inquiry.schema.json`。
### Runtime 解析与模板资源来源（P5 落地，2026-12-29）

- `RuntimeManifest`：schema_version=1、runtime_version(major.minor.patch)、channels、component_contracts[{key,version}]、template_capabilities。
- `EnvironmentBinding`：environment(preview|staging|production)、hosts、locales、default_locale、pack_set_digest、runtime_version、content_snapshot_policy(immutable_release|workspace)、release_digest、immutable。production 绑定必须 immutable_release 且带 release_digest。
- `RouteRecord` 增加可选 `channel` 与 `access` 字段（向后兼容）。
- 模板/资源版本以内容 SHA-256 作为缓存版本；`ReleaseAssetSource` 为不可变快照，`WorkspaceAssetSource` 为受控根目录。
## P6 质量与 Release 表（SQLite，2026-12-29）

DDL：`db/migrations/sqlite/0002_quality_release.sql`。

- `sc_quality_report`：`report_digest` 主键，记录 project/profile 版本与摘要、policy、source_commit、input_digest、gate_passed、完整 report_json、generated_at。
- `sc_quality_finding`：按 report 保存 finding_id、dimension、rule、severity、status、message、evaluator/evaluator_version、input_digest。
- `sc_quality_human_review`：report 的人工审查事实；`actor_kind` 约束只能为 `human`，decision 仅 approved/rejected。
- `sc_release`：release_digest 主键，绑定 source_commit、pack_set_digest、runtime_version、content_digest、config_digest、quality_report_digest 与 manifest_json。
- `sc_release_artifact`：release 下每个文件的 path、digest、size。
- `sc_release_approval`：按 (release_digest, environment) 唯一，保存 approver/role（actor_kind=human）、policy、quality_report_digest、approved_at、approval_digest。
- `sc_deployment`：deployment_id 主键，environment、action（deploy/rollback）、from/to release、bundle_digest、actor/role、status（healthy/unhealthy/failed）、health_detail、起止时间。
- `sc_deployment_event` 与 `sc_release_event`：只追加审计事件（AUTOINCREMENT 主键）。

补充 DDL：`db/migrations/sqlite/0005_delivery_runtime.sql`。

- `sc_release_bundle`：`release_digest` 主键（外键 `sc_release`），记录 `bundle_digest`、`size`、`created_at`；Bundle 二进制以 SHA-256 内容寻址保存在 EasyAdmin `storage.Local`，本表只做不可变绑定。
- `sc_environment_active`：`environment` 主键，记录当前激活的 `release_digest`、`bundle_digest`、`activated_at`，重启后恢复环境激活态。

2026-12-30 已接入 `internal/releasestore` SQLite 仓储与 `apps/factory/release_http.go` HTTP API，并由 `cmd/sitecreator` 组合根装配：质量报告/发现/人工审查、Manifest/Artifact/审批/事件、部署事实/事件、环境激活态适配器与 Bundle 映射均已持久化（`lib/delivery` 与 `lib/quality` 的内存实现仅保留给单元测试）。
## P7 Solution Pack 注册与升级表（SQLite DDL 2026-12-29；2026-12-30 接入）

DDL：`db/migrations/sqlite/0003_pack_registry.sql`。

- `sc_pack_version`：按 (pack_key, version) 唯一，保存 digest、kind、license、manifest_json、registered_at。
- `sc_pack_activation`：plan_digest 主键，保存 root_key、解析出的 packs_json、host_json、created_at。
- `sc_pack_upgrade`：plan_digest 主键，保存 pack_key、from/to version、plan_json、backup_required、reversible、checkpoint、status（applied/rolled_back/failed）、approver、起止时间。
- `sc_pack_event`：只追加升级审计事件（AUTOINCREMENT 主键）。

2026-12-30 已接入 `internal/packsstore` SQLite 仓储、`apps/factory/pack_http.go` HTTP API 与 `cmd/sitecreator` 组合根：`registry.Registry` 与 `upgrade.Service` 通过 `Repository`/`Store` 端口写穿持久化并在启动时恢复；`sc_pack_version` 对同一 `pack_key + version` 的摘要一致性做幂等/冲突检查，`sc_pack_activation` 持久化激活事实，`sc_pack_upgrade` 保存应用/失败/回滚状态，`sc_pack_event` 只追加升级事件；升级前通过 `SnapshotMigrator` 将激活计划快照写入 EasyAdmin 内容寻址存储，回滚时校验摘要并恢复。`lib/solutionpacks` 的内存实现仅保留给单元测试。
