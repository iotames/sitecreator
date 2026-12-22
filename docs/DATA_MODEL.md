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
| TaskLink | id、project_id、session_id、run_id、easyadmin_task_no、task_kind、attempt_no、state | Agent Run 与 EasyAdmin Task 关联 |

`lib/agent` 只包含领域模型和 Repository Port；SQLite SQL Adapter 位于 `internal/agentstore`。Session 状态与生命周期 Event 必须事务原子提交。Event 在 Session 内按唯一、单调 Sequence 追加；Checkpoint 不得超出已提交序列，Replay 必须拒绝事件缺口和错误 Scope。

EasyAdmin 是唯一通用 Task Engine；SiteCreator 只持有 AgentTaskLink 和业务状态，不另建 Scheduler。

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
