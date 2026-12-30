# SiteCreator 产品与系统架构

**状态**：平台架构基线，2026-12-30。

## 一、产品定义

SiteCreator 是 **Agent-driven Digital Experience Engineering Platform（智能体驱动的数字体验工程平台）**，用于发现、设计、构建、交付、运营和演进数字体验。网站只是交付形态之一，还包括产品目录、客户/合作伙伴门户、知识库、活动体验、数据体验、工作流应用、嵌入式界面和 API 产品。

完整生命周期：需求和来源发现 → 证据采集 → Experience Blueprint → Capability/Solution Pack 组合 → 内容/Runtime/集成实施 → 功能/视觉/无障碍/安全/数据/性能/SEO 验收 → 不可变 Release → 审批、发布、观测和回滚 → 受治理的持续演进。

## 二、产品边界

SiteCreator 不是网站专用生成器、加 AI Chat 的普通 CMS、万能低代码 Schema、持有生产凭证的无限制代码 Agent，也不是过早拆分的微服务集合。

平台核心保持领域中立。行业行为由 Solution Pack 提供。例如，Product Catalog 与 Commerce 是独立边界；产品目录不自动意味着 Cart、Checkout、Payment 或 Order。

## 三、核心概念

| 概念 | 职责 |
|---|---|
| Organization / Workspace | 管理归属、团队空间和权限范围 |
| Project | 持久工作单元，包含需求、来源、Agent、Blueprint、产物和 Release |
| Experience | 面向用户/机器的数字产品 |
| Experience Kind | 主导产品形态，如产品目录、客户门户 |
| Channel | 交付载体，如 Web、Mobile Web、Email、Embedded、API |
| Capability Pack | 带版本的可复用能力和契约 |
| Solution Pack | 面向行业/场景组合的能力、数据模型、流程和模板 |
| Blueprint | 可审查、可比较版本的工程规格 |
| Experience Instance | 绑定精确 Pack/Runtime/Content 版本的预览或部署实例 |
| Environment | Development、Preview、Staging、Production |
| Evidence Artifact | 不可变快照、截图、文档、API 响应或发现项 |
| Release | Source、Pack、Runtime、Content、Quality 和 Approval 组成的不可变版本 |

## 四、架构原则

1. 依赖方向严格单向：上层依赖下层，下层不导入或调用上层。
2. `cmd/sitecreator` 是唯一 Composition Root，显式装配模块、Adapter、Service、Provider、Executor、Store 和生命周期。
3. 业务层/基础设施层是相对职责，应按依赖方向和实际职责判断。
4. 可复用服务收敛在 `lib/`，每个独立嵌套 Go Module 提供窄公开契约。
5. 复用 EasyAdmin，不复制配置、数据库、HTTP、认证、审计、任务、调度、日志和文件存储。
6. 禁止依赖 `init()` 隐式注册、反射扫描、隐藏 Service Locator 和全局可变 Registry。
7. Agent、人工 UI、HTTP、MCP 和自动化调用同一 Application Service。
8. Project、Blueprint、Task、Event、Tool Execution、Approval 和 Release 必须持久化。
9. 动态编辑使用 HTML/CSS/原生 ESM 和 Runtime Template，不要求前端编译。
10. Editor Preview、QA 和 Production 使用同一 Renderer。
11. 共享稳定原语，领域行为放入 Solution Pack。
12. 安全、证据和质量是架构本身的组成部分。

## 五、仓库分层

~~~text
cmd/sitecreator                         唯一组合根
  +-- apps/                             平台应用、HTTP Adapter、人工 UI
        +-- cms/                        站点 CMS API 与公开仿站运行时
        +-- agentchat/                  管理后台 Codex 智能助手（对话 API、运行编排、快照回滚）
        +-- webui/                      EasyAdmin CMS 原生 ESM 页面
  +-- internal/
        +-- cmsstore/                   CMS SQLite Repository
        +-- agentchatstore/             智能助手对话/消息/运行 SQLite Repository
  +-- lib/
        +-- agent/                      Agent 契约和通用执行服务
        +-- codexcli/                   本机 Codex CLI 探测与 exec --json 子进程适配器（仅标准库）
        +-- experience/                 Experience Kind 和 Blueprint
        +-- content/                    通用 Content Type/Entry/Revision/Asset/Workflow
        +-- quality/                    Quality Profile/Runner 与浏览器视觉/性能/SEO 证据
        +-- delivery/                   不可变 Release、审批、部署与回滚
        +-- discovery/                  来源登记、URL 规范化、不可变证据与多源适配器
        +-- capture/                    参考站点采集
        +-- analysis/                   结构分析与 Blueprint 初版
        +-- rendering/                  站点实例、Go 模板渲染与静态导出
        +-- integration/                后续 Connector/Webhook
        +-- solutionpacks/              领域方案包（manifest/registry/upgrade 核心 + b2b-catalog）
        +-- easyadmin/                  独立克隆的管理平台仓库（父仓库忽略，make lib 保持最新）
              +-- lib/easyconf
              +-- lib/easydb
              +-- lib/easyserver
~~~

图示表达目标职责，不要求立即创建全部未来模块。新增 lib 项目必须有真实消费者、公开契约和独立测试。低层服务不得导入 `apps/` 或 `cmd/`。

## 六、控制面与 Runtime

**Control Plane** 管理 Organization/Workspace/Project/Environment、Agent、Task、Tool、Policy、Discovery、Evidence、Blueprint、Pack、Content/Asset 治理和 Release。

**Experience Runtime** 负责公开 Route、页面渲染、Component Registry、Theme Token、Runtime Asset、动态表单和缓存。控制面治理 Experience Instance；Production Runtime 只读取不可变 Release，不得加载 Agent 的可变工作区。

初期使用 Modular Monolith。只有安全、规模、部署或可用性有实测需求后才拆分服务；不可信扫描/构建 Worker 可以独立隔离。

## 七、领域边界

| 领域 | 负责内容 | 不应负责 |
|---|---|---|
| Agent Runtime | Executor、Session、Event、Tool、Policy、Handoff | CMS/商品领域 Schema |
| Discovery | 来源、Capture、Evidence、Finding | 未经审核的业务事实 |
| Experience Design | Blueprint、Journey、IA、Design System | 行业交易规则 |
| Content | Content Type、Entry、Revision、本地化、Editorial | 任意服务器端脚本 |
| Asset | 媒体元数据、Rendition、权利和来源 | 商品业务规则 |
| Runtime | Route、Page Composition、Component、Rendering | Agent 审批 |
| Integration | Connector、Mapping、Sync、Webhook | 隐藏凭证 |
| Quality/Delivery | 评估、证据、Release、Deploy、Rollback | 自行批准发布 |
| Solution Pack | 行业数据模型和工作流 | 通用平台设施 |

跨领域通过公开 Service/Event Contract 协作，不直接导入对方 Repository 实现。

## 八、Agent 生命周期

Agent Profile、Role、Executor、Session、Event、Tool、Task、Policy、Approval 和 Handoff 由平台持久化。Provider Session ID 只是 Adapter 元数据，不是唯一记忆。一轮 Execution Cycle 固定使用一个 Executor；切换必须通过持久化 Handoff。

Project Lead 是项目级协调角色，不是全局特权 Master Agent。所有入口统一经过身份、Scope、Policy、Schema、Idempotency 和审计。

## 九、Blueprint 与动态编辑

Blueprint 描述目标、Audience、Journey、IA、领域数据、Design System、交互、集成、质量和验收。已批准版本不可原地修改，变更生成新 Candidate 和 Diff。

浏览器层采用 HTML/CSS/原生 JavaScript ES Modules；Go `html/template` 负责服务端渲染；JSON Schema 校验 Page、Section、Content 和 Component Property。

开发环境保存后按版本使缓存失效，Preview 无需前端 Build、Go 重编译或通常意义上的进程重启即可看到变化。Production 只读取不可变 Release Snapshot。Visual Editor 修改结构化模型，不执行从参考网站抓取的不可信代码。

当前已落地站点与页面内容的结构化编辑、SQLite 版本历史/恢复、EasyAdmin CMS 页面、CMS API 与公开仿站运行时。Jianye 仿站使用镜像模板：`tools/mirror/build.py` 把参考站点 DOM 离线转换为本地 `templates/mirror/*.html`（源站脚本、内联事件处理器已剥离，资源改写为本地文件，交互由 `static/js/mirror.js` 提供），可见文本替换为 `@@CMS:<key>@@` 文本块占位，由 `lib/rendering` 在渲染时按语言替换并转义。保存页面后数据库版本变化会触发渲染器刷新，并将内容写回站点实例和 `dist/`。组合根显式创建内置 Component/Section Registry（8 个组件、3 个 Section 契约）并注入 `apps/cms`；页面文档 `composition` 在保存时按 Registry 校验并持久化，公开站点、`/api/sitecreator/cms/preview` 与 `dist/` 共用同一组合渲染路径并注入 `site.design_tokens` CSS 变量；WebUI 提供结构编辑、主题令牌与修订对比。站点发布链路已补齐不可变 Release：`internal/cmsstore` 的 `sc_cms_release` 状态机（pending/approved/rejected/published/archived）登记快照与人工审批，`apps/cms/release_service.go` 把工作区内容、模板与静态资源固化为 `releases/<sha256>/` 快照，`apps/cms/runtime.go` 将 `RouteResolver` 接入公开站点，存在 active Release 时公开页面与 `/static/` 只读快照、无 Release 时直出工作区；保存草稿不影响已发布版本，发布与回滚需 `sitecreator.cms.publish` 权限；发布审批流程默认关闭（`SITECREATOR_RELEASE_APPROVAL=false`），此时公开站点直接渲染工作区、Release 写接口返回 409、工作台隐藏“发布与审批”，设为 `true` 才启用上述不可变 Release 与审批链路。站点语言按 `SITECREATOR_ENABLED_LOCALES` 策略渲染（默认仅 `en-US`）：未启用语言的前缀路由返回 404，单语言站点不注入语言切换器，停用语言的翻译数据保留。`lib/delivery` 仍承载通用质量门禁/Bundle/Deploy/Rollback 领域契约，尚未与站点侧快照直接联通。管理后台另提供「智能助手」域：`apps/agentchat` 通过 `lib/codexcli` 调用本机 Codex CLI 子进程（工作根 `data/`，`workspace-write` 沙箱），以自然语言修改站点模板、静态资源与脚本，并经 `sitecreator export` / `import` 修改 CMS 数据；运行使用单并发槽与运行前文件/CMS 快照，支持取消与回滚。该适配器是站点装修场景的显式窄入口，不替代 P1 通用 Provider/Executor/Policy/Approval/MCP，也不允许直接改数据库或执行参考站不可信脚本。

## 十、数据归属

EasyAdmin 管理通用身份、权限、审计、配置、Task、SQL、日志和文件存储；SiteCreator 管理 Project、Discovery、Blueprint、Pack、Content、Asset Metadata、Integration、Runtime、Quality 和 Release 业务数据。

Git 保存源码、Template、Component、Manifest、Schema 和 Migration；Database 保存事务型业务元数据；Object Storage 保存 Capture、截图、媒体和 Build/Release Artifact。

初期采用已验证 SQLite 基线。PostgreSQL 必须通过 SQL、Migration、并发、事务、备份恢复和集成测试后才可宣称支持。

## 十一、安全和验收

参考 URL 必须防范 SSRF、DNS Rebinding、不安全 Redirect、私网/Metadata IP、超大响应和危险内容类型。来源 HTML、Script、文件名和文档是不可信数据。Workspace 隔离并校验 Canonical Path；Secret 只在操作边界注入。Build/Scan Worker 不得持有生产凭证。

发布、DNS、破坏性数据操作和凭证披露必须人工授权。质量覆盖功能、视觉、无障碍、安全、隐私、数据、内容、性能、SEO、本地化、韧性和运维。

## 十二、当前实现状态

P0 平台基础、P1 Agent Runtime（STEP1–5 已验收并归档至 `docs/done/P1_AGENT_RUNTIME_DESIGN_PLAN.md`）和 P2 Discovery（已验收并归档至 `docs/done/P2_DISCOVERY_DESIGN_PLAN.md`）已进入 `main`。当前 `main` 已补齐 Jianye 本地 CMS 闭环：SQLite 内容与版本、EasyAdmin 管理页面、公开仿站动态渲染及 `dist/` 同步。当前 `main` 还包含管理后台 Codex 智能助手（`lib/codexcli`、`internal/agentchatstore`、`apps/agentchat`），作为站点装修的 Codex CLI 适配器。P1 已落地 EasyAdmin 权限策略、持久化一次性审批、工具事件流、真实 `codex.cli` Executor、认证后的项目级 Run/Retry 入口与 MCP Adapter；剩余的人类审批 HTTP 入口随首批受门禁 Tool 提供，Tool Registry 默认空。P2 已完成来源登记、URL 规范化与 SSRF 边界、Web 采集/分析、不可变证据存储与多源适配器。P5 的 Component/Section Registry、结构化页面编辑、主题令牌与共享组合渲染已接入 CMS；P3/P4/P6/P7 领域能力已接入 SQLite Repository/HTTP API/组合根并验收归档（P7 见 `docs/done/P7_SOLUTION_PACKS_DESIGN_PLAN.md`，第二种 Experience 验证延期），真实发布基线仍按计划推进。
