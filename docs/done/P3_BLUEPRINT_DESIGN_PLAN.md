# P3 — Experience Blueprint 与设计系统设计方案

状态：已验收归档（2026-12-30）。Blueprint 领域层（2026-12-29）+ 接入（`internal/experiencestore` SQLite 仓储与只追加治理、`apps/factory/experience_http.go` HTTP API、`cmd/sitecreator` 组合根、EasyAdmin 权限映射批准角色）均已完成并有自动化测试。验收台账见 `docs/plan/FEATURE_ACCEPTANCE.md`。

## 一、目标

将研究证据和业务需求转化为带版本、可审查的工程规格，连接产品策略、用户旅程、领域数据、设计、实施和验收。

## 二、范围

P3 负责 Blueprint Schema、不可变候选版本、Audience、Journey、路由/资源信息架构、领域模型引用、Channel、Design System 引用、集成、质量配置、验收用例、差异和审批记录。

P3 不实现内容 Repository、Runtime Renderer、Connector 执行或部署。

## 三、设计决策

1. Blueprint 是结构化工程契约，不是提示词记录或无类型 JSON 导出。
2. 主要可检索实体使用规范化关系记录；灵活且可审查的细节放入带版本 JSON 文档。
3. Blueprint 同时包含目标和验收标准；没有可衡量成功条件的计划是不完整的。
4. 外部研究得出的陈述必须引用证据。推断与假设必须和已验证事实区分。
5. Experience Kind 与交付 Channel 相互独立。
6. 领域 Schema 与组件清单通过不可变 Key/Version 引用。
7. 人工审批绑定精确候选版本及规范化 Digest；任何变更都创建新候选。
8. Blueprint 不只描述理想页面，还必须包含异常旅程、失败状态、质量配置、隐私/安全需求和运维限制。
9. Design Token 和组件定义属于可复用资产；页面截图是证据，不是 Design System 契约。

## 四、Blueprint 组成

- 身份：项目、Experience、Kinds、Channels、Locales、Environments；
- 问题陈述、业务结果、成功指标和限制；
- Audience 与访问类别；
- 包含决策和失败路径的用户/机器 Journey；
- 信息架构、Routes、Resources、Search 和 Navigation；
- 领域实体、Content Types、关系、事实来源和数据归属；
- Design Tokens、字体、断点、组件、变体和状态；
- 交互、表单、工作流和业务状态迁移；
- 集成上下文、认证/Scope、数据映射和失败行为；
- 无障碍、安全、隐私、本地化、性能和可发现性配置；
- 可执行验收用例、证据要求和审批人。

## 五、数据模型

包含 Blueprint、BlueprintVersion、Audience、Journey、InformationNode、DesignSystemRef、IntegrationRequirement、AcceptanceCase 和 BlueprintApproval。BlueprintVersion 不可修改；BlueprintApproval 只追加并绑定 Digest。

## 六、验收标准

- 候选 Blueprint 通过 JSON Schema 2020-12 校验。
- Diff 能识别结构、Schema、Route、Design 和 Acceptance 变更。
- 每个 Route 和 Component 都映射至 Blueprint 元素。
- 每个主要 Journey 均定义预期成功行为和失败行为。
- 未解决事实/假设必须可见，不得静默发布成已批准数据。
- Jianye 面料发现与寄样询盘流程形成端到端描述。

## 验收结论（2026-12-29）

- 已实施并验证：STEP1–STEP5 全部落地于 `lib/experience`（见 `docs/EXPERIENCE_CAPABILITY_MODEL.md` 第八节）。
- 验证命令：`cd lib/experience && go test ./...`（通过）；`gofmt` 干净。
- 接入（2026-12-30）：`internal/experiencestore` 落地 `sc_blueprint_version` / `sc_blueprint_governance`（`db/migrations/sqlite/0004_blueprint.sql`），实现 `BlueprintRepository` 与 `GovernanceStore`；`apps/factory` 提供 `/api/sitecreator/projects/{project}/blueprints...` 创建候选、列表/最新/读取、审查摘要、治理历史与审查/审批接口；批准角色由 EasyAdmin 权限 `sitecreator.blueprint.approve` 映射到 `blueprint-approver`；`cmd/sitecreator` 组合根装配。
- 已知边界：无 Blueprint WebUI；审批记录为领域只追加事实，未经过 `agentpolicy.ApprovalService` 的一次性工具审批流（工具 Registry 默认无 Tool）。
