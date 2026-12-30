# SiteCreator — 数字体验工程平台总体设计方案

**日期**：2026-12-22
**状态**：平台级设计依据。

## 一、OGSM

### 目的

建设通用的 Agent-driven Digital Experience Engineering Platform，以工程化方式构建、运营和演进多种数字体验。网站生成是一项能力，不是产品边界。

### 目标

1. Project 能独立于行业、Channel 和 Runtime 描述 Experience。
2. Agent 通过持久化、版本化、可审计契约完成受治理的工程任务。
3. Blueprint 连接业务目标、用户、Journey、数据、设计、集成和质量。
4. Content、Asset、Runtime Component 和 Solution Pack 可结构化复用。
5. Editor 保存后即可预览，不依赖 npm、Node、Bundling、Transpilation 或通常意义上的 Go 进程重启。
6. Release 可复现、经过质量评估、责任可追溯并可回滚。
7. Jianye B2B 面料发现/询盘项目作为首个全栈试点和通用能力来源，不硬编码成平台模板。

### 策略

- 保持小而领域中立的平台核心，通过 Capability/Solution Pack 组合领域能力。
- 分离 Experience Kind、Channel、Capability、Solution Pack、Blueprint、Instance 和 Release。
- Go 构建静态控制面；动态编辑采用原生 HTML/CSS/ESM 和 Runtime Template。
- 复用 EasyAdmin 作为管理与通用基础设施。
- 将 Evidence、Data Provenance、Content Integrity、Quality 和 Approval 作为一等状态。
- Jianye 试点之后，以第二种明显不同的 Experience 验证平台通用性。

### 衡量

- 重要需求可追溯到 Blueprint 条目和 Acceptance Case。
- 每条公开业务声明都有来源、范围、状态和审批状态。
- 主要 Journey 有功能覆盖和视觉证据。
- Preview 与 Production 使用同一 Renderer 和 Component Contract。
- 不要求前端编译工具链。
- 每个 Release 记录 Source、Pack、Runtime、Content、Config、Quality Evidence、Approver 和 Rollback Target。
- 第二种 Experience 复用平台能力，不复制 Jianye 专属代码/数据。

## 二、产品边界

支持 Content/Brand Experience、Product Catalog、Commerce Storefront、Customer/Partner Portal、Knowledge/Documentation、Campaign/Event、Community、Data、Workflow、Embedded 和 API Experience。

不建设网站专用生成器、加 AI Chat 的普通 CMS、万能低代码编辑器、持有生产凭证的无限制代码 Agent 或过早拆分的微服务集合。

平台核心保持领域中立；行业行为归属 Solution Pack。Product Catalog 不自动包含 Cart、Checkout、Payment 和 Order。

## 三、核心术语

Project 是持久工作单元；Experience 是面向用户/机器的产品；Experience Kind 描述主导产品模式；Channel 描述交付载体；Capability Pack 提供可复用能力；Solution Pack 组合领域行为；Blueprint 是工程规格；Experience Instance 绑定精确 Pack/Runtime/Content 版本；Release 是不可变交付版本。

## 四、架构和分层

- `cmd/sitecreator` 是唯一 Composition Root。
- `apps/` 放 SiteCreator 应用、HTTP Adapter 和人工 UI。
- `lib/` 放可复用 Go Service 子项目，每个维护独立 `go.mod` 和窄公开契约。
- `lib/easyadmin` 为独立克隆的外部仓库（父仓库忽略，`make lib` 保持最新）；其嵌套基础设施由各自仓库维护。
- 上层依赖下层，下层不得导入 `apps/` 或 `cmd/`。
- 业务/基础设施按实际职责和依赖方向判断。
- 不为假想未来功能创建空模块；有真实消费者再抽取。
- 复用 EasyAdmin 公开 Facade，不复制通用设施。

## 五、平台领域

Agent Runtime、Discovery、Experience Design、Content/Asset、Runtime/Rendering、Integration、Quality/Delivery 和 Solution Pack 各自维护清晰边界。跨领域使用公开 Service/Event Contract，不直接导入对方 Repository 实现。

## 六、Agent 执行模型

Agent Profile、Executor、Session、Event、Tool、Task、Policy、Approval 和 Handoff 由平台持久化。Provider Session ID 只是 Adapter 元数据。一次 Execution Cycle 固定使用一个 Executor；切换必须持久化 Handoff。Project Lead 是项目级协调角色，不是全局特权 Master Agent。

所有人类 UI、HTTP、MCP 和自动化入口调用同一 Application Service/Tool Dispatcher。写入、外部和破坏性操作必须经过可信 Scope、权限、Approval 和 Idempotency 规则。

## 七、数据和持久化

EasyAdmin 拥有通用身份、权限、审计、配置、Task、SQL、日志和文件存储；SiteCreator 拥有 Project、Experience、Discovery、Blueprint、Pack、Content、Asset Metadata、Runtime、Quality、Integration 和 Release 业务数据。

Git 管理源码、Template、Component、Manifest、Schema 和 Migration；Database 管理事务型业务元数据；Object Storage 管理 Capture、截图、媒体和 Build/Release Artifact。初期使用已验证 SQLite，PostgreSQL 需通过事务、并发、Migration、备份恢复和集成测试。

## 八、动态 CMS 与 Runtime

浏览器层使用 HTML/CSS/原生 JavaScript ES Modules；Go `html/template` 负责服务端渲染；JSON Schema 校验结构化 Page、Section、Content 和 Component Property。

开发模式保存后按版本使缓存失效，Preview 无需前端 Build、Go 重编译或通常意义上的进程重启即可更新。Production 只读取不可变 Release Snapshot。Visual Editor 修改结构化模型，不执行参考网站抓取的不可信代码；Preview/QA/Production 共用 Renderer。

## 九、Solution Pack

Pack 组合 Manifest、Compatibility、Domain Schema、Workflow、Tool、API/Event、Permission、Component、Fixture、测试和升级/回滚规则。依赖显式声明，注册/激活显式执行。

Jianye 首期关注 B2B Textile Catalog/Inquiry；Commerce 是单独可选 Pack。

## 十、安全、质量和审批

Reference URL 防范 SSRF、DNS Rebinding、Redirect、私网/Metadata IP 和超大响应。网页、Script、文件名和文档均是不可信数据。Workspace 隔离并校验 Canonical Path；Secret 只在操作边界注入。Worker 不持有生产凭证。

发布、DNS、破坏性数据操作和凭证披露必须人工授权。质量覆盖功能、视觉、无障碍、安全、隐私、数据、内容、性能、SEO、本地化、韧性和运维。

## 十一、Jianye 试点边界

以 B2B 面料发现、产品规格比较、Garment Application、Swatch Request 和 Inquiry 为核心。公开参考站未显示 Cart、Checkout、Payment、Inventory Reservation 或 Order，因此不纳入首期。

产品单位、测量依据、MOQ、寄样政策、认证、性能声明和素材权利都必须保留证据并经责任人确认。

## 十二、当前状态

P0 平台基础和初步 Jianye 审计已合并。P1 Agent Runtime（Executor/Session/Event、Tool Dispatcher/Policy/Approval、Task Center、认证 Run 入口、MCP）已验收归档至 `docs/done/P1_AGENT_RUNTIME_DESIGN_PLAN.md`，剩余人类审批 HTTP 入口随首批受门禁 Tool 提供。P2 Discovery（来源登记、Web 采集/分析、不可变证据、多源适配器）已全部实施并归档至 `docs/done/P2_DISCOVERY_DESIGN_PLAN.md`。P3/P4/P6 领域能力已落地并接入 SQLite Repository/HTTP API/组合根（已验收归档），P7 Solution Pack 领域能力已落地、接入在办；P5 Runtime（含审批与不可变 Release 闭环、`RouteResolver` 接入公开站点、结构化 Component/Section 编辑、主题令牌与共享组合渲染）已接入 CMS 并验收归档至 `docs/done/P5_RUNTIME_DESIGN_PLAN.md`，仅余完整 WCAG 2.2 AA 人工审查与拖拽排序等边界。计划与实际状态以 `docs/plan/TODO.md` 和 `docs/plan/FEATURE_ACCEPTANCE.md` 为准。
