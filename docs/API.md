# API 契约

SiteCreator API 是人类 UI、Agent Tool、MCP Adapter、自动化和外部 Client 共用的机器接口边界。禁止为 Agent 另建一套绕过平台规则的 API 实现。

## 一、基础规则

- 使用 EasyAdmin 同源 `/api/` 路由、认证、CSRF、Request ID、权限和响应语义。
- OpenAPI 3.2.1 是受版本控制的 HTTP 契约；JSON Schema 2020-12 用于嵌套契约和数据校验。
- API 演进默认采用向后兼容的增量变更。破坏性变更必须有明确的契约迁移及弃用周期。
- 每个读写操作都必须绑定组织、项目和环境范围。UI 中可见不代表已获授权。
- 长时间任务返回持久化 Task Reference；不得让 HTTP Request 持续等待数分钟。
- 公开契约使用稳定资源 Key，不得将内部数据库 ID 暴露为授权凭证。

## 二、当前已实现接口

| Method | Path | 用途 | 状态 |
|---|---|---|---|
| GET | /api/sitecreator/factory/status | 平台模块就绪状态和目录数量 | 已实现 |
| GET | /api/sitecreator/agent/tools | 已注册 Agent Tool 定义（排序后） | 已实现；当前 Registry 默认为空 |
| GET | /api/sitecreator/agent/executors | 已注册 Executor 能力目录 | 已实现；组合根注册 `codex.cli` |
| GET | /api/sitecreator/experience/kinds | 技术中立的 Experience Kind 目录 | 已实现 |
| GET | /api/sitecreator/agent/profiles | 列出当前项目的 Agent Profile | 已实现 |
| POST | /api/sitecreator/agent/profiles | 创建 Profile：`{ "key", "role", "executor_key", "policy_ref?", "config?" }` | 已实现 |
| GET | /api/sitecreator/agent/sessions | 列出当前项目的 Agent Session | 已实现 |
| POST | /api/sitecreator/agent/sessions | 创建 Session：`{ "profile_id", "summary?" }` | 已实现 |
| GET | /api/sitecreator/agent/runs | 列出指定 Session 的 Run（`?session_id=&limit=1..200`） | 已实现 |
| POST | /api/sitecreator/agent/runs | 提交 Run：`{ "session_id", "prompt" }`，返回 `task_no` 与 `run_id` | 已实现 |
| GET | /api/sitecreator/agent/runs/{taskNo} | 读取 Run 的 TaskLink 与最近 200 条事件 | 已实现 |
| POST | /api/sitecreator/agent/runs/{taskNo}/retry | 应用层重试终态 Run，创建新 Run/TaskLink/task row | 已实现 |
| POST | /api/sitecreator/agent/mcp | MCP 2026-07-28 JSON-RPC 2.0 端点：`initialize` / `ping` / `tools/list` / `tools/call` / `notifications/*` | 已实现 |
| GET | /api/sitecreator/projects/{project}/sources | 列出当前项目的参考来源登记 | 已实现 |
| POST | /api/sitecreator/projects/{project}/sources | 登记项目级来源：`source_key`、`source_type`、`uri`、`authorization_state`、`capture_mode`、`allowed_hosts`、`limits`、`notes` | 已实现 |
| GET | /api/sitecreator/projects/{project}/sources/{sourceKey} | 读取指定来源登记 | 已实现 |
| GET | /api/sitecreator/projects/{project}/sources/{sourceKey}/captures | 列出该来源的证据 Capture | 已实现 |
| POST | /api/sitecreator/projects/{project}/sources/{sourceKey}/captures | 上传并创建不可变证据 Capture（multipart `file` 与 `location`、`mime`、`extractor_version`、`rights_state`、`retain_until`、`legal_hold` 等元数据） | 已实现 |
| GET | /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID} | 读取 Capture 元数据 | 已实现 |
| GET | /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/content | 读取 Capture 原始内容 | 已实现 |
| DELETE | /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID} | 删除 Capture（保留期、法律保全或仍被引用时返回 409） | 已实现 |
| GET | /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/assets | 列出 Capture 证据资产 | 已实现 |
| POST | /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/assets | 创建证据资产 | 已实现 |
| GET | /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/findings | 列出证据发现项 | 已实现 |
| POST | /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/findings | 创建证据发现项与稳定锚点 | 已实现 |
| GET | /api/sitecreator/projects/{project}/sources/{sourceKey}/edges | 列出来源 CrawlEdge | 已实现 |
| POST | /api/sitecreator/projects/{project}/sources/{sourceKey}/edges | 创建来源 CrawlEdge | 已实现 |
| GET | /api/sitecreator/cms/sites | 列出 CMS 管理的站点摘要 | 已实现 |
| GET | /api/sitecreator/cms/site | 读取站点设置与当前版本；响应附带 `release_approval_enabled`、`enabled_locales`，`document` 已按当前语言策略归一化（非允许语言 `enabled=false`） | 已实现 |
| PUT | /api/sitecreator/cms/site | 更新站点名称、语言、导航、`design_tokens` 等设置 | 已实现 |
| GET | /api/sitecreator/cms/components | 返回显式注册的组件与 Section 契约目录（`components` / `sections`，含属性 JSON Schema 与无障碍/响应式元数据） | 已实现 |
| GET | /api/sitecreator/cms/pages | 列出站点页面摘要 | 已实现 |
| GET | /api/sitecreator/cms/page | 按 `route` 读取页面文档 | 已实现 |
| PUT | /api/sitecreator/cms/page | 保存页面文档并生成新版本；含 `composition` 时按组件 Registry 校验（非法组件/属性返回 422） | 已实现 |
| GET | /api/sitecreator/cms/page/revisions | 查询页面历史版本（最多 50 条） | 已实现 |
| GET | /api/sitecreator/cms/page/revision | 读取指定版本页面文档（`project`、`route`、`version`） | 已实现 |
| POST | /api/sitecreator/cms/page/restore | 将页面恢复到指定历史版本并生成新版本 | 已实现 |
| GET | /api/sitecreator/cms/preview | 可视化装修预览：用公开站点同一 Renderer 渲染页面并插入文本块定位注释 | 已实现 |
| GET | /api/sitecreator/cms/preview/static/{path} | 预览只读静态资源代理（限定在站点 `static/` 目录） | 已实现 |
| GET | /api/sitecreator/cms/asset-slots | 扫描模板与站点绑定合并后的图片槽位清单（含品牌聚合槽位） | 已实现 |
| PUT | /api/sitecreator/cms/asset-slots | 绑定槽位到素材（`asset_id=0` 恢复原图），写入站点文档并递增站点版本 | 已实现 |
| GET | /api/sitecreator/cms/assets | 列出素材库（含 `slot_count` 与引用槽位 `slots`）；支持 `q`（文件名/素材编号）、`usage=used\|unused`、`sort=recent\|name\|size`、`page`、`page_size`（≤100）服务端查询；未传 `page_size` 时返回全部以兼容旧调用 | 已实现 |
| POST | /api/sitecreator/cms/assets | 上传图片素材（multipart `file`，≤ 8 MB，PNG/JPEG/WebP/GIF，SHA-256 去重） | 已实现 |
| DELETE | /api/sitecreator/cms/assets/{id} | 删除未被槽位引用的素材并清理磁盘文件；被引用返回 409 | 已实现 |
| GET | /api/sitecreator/cms/content/collections | 列出内容集合（产品 / 产品分类 / 文章 / 单页）及条目数量 | 已实现 |
| GET | /api/sitecreator/cms/content/entries | 按 `collection`、`q`、`page`、`page_size` 列出内容条目，并返回集合计数 | 已实现 |
| POST | /api/sitecreator/cms/content/entries | 新建条目：`{ "collection": "products\|product-categories\|articles", "title": "...", "slug": "..." }`；克隆同集合模板并上线公开页面 | 已实现 |
| GET | /api/sitecreator/cms/content/entry | 按 `route` 读取条目：标题、摘要、白名单结构化字段、`created`、`deletable` / `delete_block_reason` | 已实现 |
| PUT | /api/sitecreator/cms/content/entry | 更新条目：`{ "base_version": n, "title": "...", "description": "...", "fields": { "<key>": "..." } }`；未知字段 422，旧版本 409 | 已实现 |
| DELETE | /api/sitecreator/cms/content/entry | 删除产品/产品分类/文章条目（同步页面记录、清单路由与镜像模板，公开站随之下线）；单页与站点导航引用的条目返回 422 | 已实现 |
| GET | /api/sitecreator/cms/releases | 列出发布版本（状态、摘要、站点版本、页数、审批与发布时间、`active` 标记）与当前 `active_release_id`；发布审批开关关闭时仍可查询 | 已实现 |
| POST | /api/sitecreator/cms/releases | 将当前工作区草稿固化为不可变 Release 快照（`releases/<sha256>`）并登记为待审批（`pending`）；`SITECREATOR_RELEASE_APPROVAL=false`（默认）时返回 409 `SITECREATOR_CMS_RELEASE_APPROVAL_DISABLED` | 已实现 |
| POST | /api/sitecreator/cms/releases/{id}/approve | 批准待审批发布版本（记录人类操作者与备注）；发布审批开关关闭时返回 409 同上 | 已实现 |
| POST | /api/sitecreator/cms/releases/{id}/reject | 拒绝待审批发布版本（记录原因；同一快照可重新提交）；发布审批开关关闭时返回 409 同上 | 已实现 |
| POST | /api/sitecreator/cms/releases/{id}/publish | 发布已批准版本：公开站点与 `/static/` 切换为该不可变快照，旧 published 版本归档；发布审批开关关闭时返回 409 同上 | 已实现 |
| POST | /api/sitecreator/cms/releases/{id}/rollback | 回滚到曾发布过的历史版本（重新激活其快照）；发布审批开关关闭时返回 409 同上 | 已实现 |
| GET | /api/sitecreator/agent-chat/status | 探测本机 `codex` CLI 是否可用及版本（`available`、`version`、`reason`） | 已实现 |
| GET | /api/sitecreator/agent-chat/sessions | 列出当前项目最近的智能助手会话（`project`、`limit`≤100） | 已实现 |
| POST | /api/sitecreator/agent-chat/session | 创建会话 `{ "title": "..." }` | 已实现 |
| GET | /api/sitecreator/agent-chat/session | 读取会话详情（`?id=`）：消息、运行记录（事件时间线、文件变更清单、回滚状态、`cms_rollback_ready`） | 已实现 |
| POST | /api/sitecreator/agent-chat/message | 发送消息并启动一次运行 `{ "session_id", "text", "context": { "tab", "route", "locale", "page_title", "selected" } }`；已有运行中任务返回 409 | 已实现 |
| POST | /api/sitecreator/agent-chat/cancel | 取消运行 `{ "run_id" }`（终止 Codex 进程树） | 已实现 |
| POST | /api/sitecreator/agent-chat/rollback | 回滚运行的站点文件与 CMS 快照 `{ "run_id" }`；快照不可用或运行中返回 409 | 已实现 |

### 内容与素材接口规则（P4）

- 前缀 `/api/sitecreator/projects/{project}/content/...`；`project` 必须等于组合根配置的当前项目（否则 404）。读要求 `sitecreator.factory.read`，写要求 `sitecreator.factory.write`；写请求需 `X-Requested-With: fetch` 与同源 `Origin/Referer`，写操作审计 `sitecreator.content.*`。身份与 actor 来自 EasyAdmin 会话。
- 作用域统一用查询参数 `?experience=<experience_key>`；Entry Key 可含 `/`，条目级操作以 `key` 查询参数或请求体字段传递。
- 端点：`GET/POST /content/types`；`GET/POST /content/entries`（`content_type`、`status` 过滤）；`GET /content/entry?key=`；`PUT /content/entry/draft`（`key`、`expected_revision`、可选 `content_type_version`、`payload`）；`GET /content/entry/revisions?key=`、`/revision?key=&number=`、`/diff?key=&from=&to=`；`POST /content/entry/restore`、`/transition`、`/schedule`；`GET /content/entry/history?key=`；`POST /content/scheduled/publish`；`GET/POST/DELETE /content/relations`；`GET/POST /content/terms`、`/content/entry/terms`；`GET /content/locales?key=`、`POST /content/locales/variant|review|approve`、`GET /content/locales/resolve?key=&locale=`；`POST /content/assets`（base64 上传，上限 32 MiB 请求体）、`GET/DELETE /content/assets/{assetID}`、`PUT .../rights`、`GET .../content?use=preview|production`、`GET/POST/DELETE .../references`、`GET/POST .../renditions`、`GET .../audit`。
- 错误映射：`ErrNotFound`→404、`ErrDuplicateKey`/`ErrRevisionConflict`→409、`ErrInvalid`/`ErrScopeDenied`/`ErrLocaleInvalid`/`ErrTransitionDenied`→422、`ErrRightsBlocked`→403。

### Blueprint 接口规则（P3）

- 前缀 `/api/sitecreator/projects/{project}/blueprints`；项目由组合根绑定（不一致 404）。读需 `sitecreator.factory.read`，写需 `sitecreator.factory.write`；写请求需 CSRF/同源并记审计 `sitecreator.blueprint.*`。
- 端点：`POST /blueprints`（`{ "blueprint": {...}, "from_version": 0, "note": "" }`，Blueprint 的 `project_key` 必须等于路径项目，校验 Schema 2020-12 与业务完整性，重复最新 digest 返回 409）；`GET /blueprints?experience=`；`GET /blueprints/latest?experience=`；`GET /blueprints/{version}?experience=`；`GET /blueprints/{version}/summary?experience=`（警告/未解决假设/缺失证据/是否已批准/治理历史）；`GET /blueprints/{version}/records?experience=`；`POST /blueprints/{version}/reviews?experience=`（`digest`、`decision`=approve|reject|request_changes|comment、`reason`、`policy_version`）。
- 批准只允许持有 EasyAdmin 权限 `sitecreator.blueprint.approve` 的人类会话；`digest` 必须匹配精确候选版本（否则 409）。未授权批准返回 403。

### 质量门禁、Release 与部署接口规则（P6）

- 前缀 `/api/sitecreator/projects/{project}`；项目由组合根绑定（不一致 404）。读需 `sitecreator.factory.read`，写需 `sitecreator.factory.write`；写请求需 `X-Requested-With: fetch` 与同源 `Origin/Referer`，写操作审计动作前缀 `sitecreator.quality.*` / `sitecreator.release.*`。身份与 actor 来自 EasyAdmin 会话。
- 质量端点：`POST /quality/reports`（`{ "profile_key": "base", "profile": {...}, "input": {...} }`；`profile` 省略时取 `profile.BaseProfile(profile_key)`，`input.project_key` 必须等于路径项目；执行九维度 Fail-closed Runner 并持久化报告与发现项）；`GET /quality/reports?source_commit=&limit=`；`GET /quality/reports/{digest}`；`GET /quality/reports/{digest}/findings`；`POST /quality/reports/{digest}/reviews`（`decision`=approved|rejected、`comment`，需 `sitecreator.quality.review`；审查人、角色 `quality-reviewer` 与人类身份来自认证会话并重算 Gate）。
- Release 端点：`POST /releases`（`source_commit`、`pack_set_digest`、`runtime_version`、`component_versions`、`content_digest`、`config_digest`、`quality_report_digest`、`environments[]`、`files` 为 path→base64 内容；质量报告必须存在且 Gate 已通过，否则 422；生成可重现 Manifest 与确定性 zip Bundle，Bundle 以内容寻址持久化）；`GET /releases`；`GET /releases/{digest}`；`GET /releases/{digest}/approvals`；`POST /releases/{digest}/approvals`（`environment`、可选 `policy`，需 `sitecreator.release.approve`；审批绑定精确 Release、环境与质量报告摘要）；`GET /releases/{digest}/events`。
- 环境端点：`POST /environments/{environment}/deploy` 与 `POST /environments/{environment}/rollback`（`release_digest`；需 `sitecreator.release.deploy`，Production 还需 `sitecreator.release.deploy.production`；部署前校验环境审批与不可变 Bundle，健康检查失败返回 502）；`GET /environments/{environment}`（当前激活 Release、部署记录与事件）；`GET /environments/{environment}/deployments`；`GET /environments/{environment}/events`。
- 错误映射：质量报告/Release/审批/Bundle 不存在→404；摘要不匹配、未审批部署→409；Gate 未通过、Profile/Manifest/环境未声明非法→422；缺少审查/审批/部署权限→403；服务未装配→503。

### Solution Pack 接口规则（P7）

- 前缀 `/api/sitecreator/projects/{project}/packs`；`project` 必须等于组合根绑定的当前项目（不一致 404）。读需 `sitecreator.factory.read`；显式注册需 `sitecreator.factory.write`；依赖解析激活需 `sitecreator.pack.activate`；升级预览/应用与回滚需 `sitecreator.pack.upgrade`，其中应用与回滚还必须具备 `sitecreator.pack.approve`。审批人取真实认证会话的人类用户，Agent 不得冒用审批；写请求复用 `X-Requested-With: fetch` 与同源 `Origin`/`Referer` 校验，并记录 `sitecreator.pack.*` 审计。
- 版本与查询：`POST /packs` 提交 `{ "manifest": {...} }`，Manifest 校验失败返回 422，同一 `pack_key + version` 同摘要幂等、内容不一致返回 409；`GET /packs`、`GET /packs/{key}/versions`、`GET /packs/{key}/versions/{version}` 查询不可变版本。
- 激活：`POST /pack-activations` 提交 `{ "root_key", "root_version"?, "host": { "experience_kind", "channel", "sitecreator_api", "runtime" } }`，返回确定性依赖计划、`plan_digest`、解析出的 packs 与宿主需求；依赖缺失/冲突/不兼容/循环返回 422，同一摘要幂等；`GET /pack-activations`、`GET /pack-activations/{digest}` 查询持久化激活事实。
- 升级：`POST /pack-upgrades/preview` 提交 `{ "pack_key", "from_version", "to_version", "host", "migrations": [...] }`，返回兼容性报告、迁移链、能力 Diff、是否可逆/需要备份与 `digest`；`POST /pack-upgrades/apply` 提交同一计划字段加 `plan_digest`，摘要与当前预览不一致返回 409，须同时持有升级与人类审批权限，有状态迁移先写入检查点；`GET /pack-upgrades?pack_key=`、`GET /pack-upgrades/{digest}` 查询升级记录；`POST /pack-upgrades/{digest}/rollback` 仅允许全部迁移可逆的升级，并同样需要升级与人类审批权限；`GET /pack-upgrades/events?pack_key=` 返回只追加升级事件。
- 错误映射：未认证 401；权限/审批人缺失 403；Pack/激活/升级记录不存在 404；版本或激活内容冲突、摘要不一致、目标弃用、未应用/不可逆回滚 409；Manifest/依赖解析/兼容性/审批校验失败 422；服务或迁移器未装配 503。

### Agent Runtime 接口规则

- Profile/Session/Run 接口复用 EasyAdmin 会话：只读需要 `sitecreator.factory.read`，写入需要 `sitecreator.factory.write`；未认证返回 401，无权限返回 403。写请求必须携带 `X-Requested-With: fetch` 并提供同源 `Origin`/`Referer`。
- Project 由组合根配置绑定，Actor 只取认证 Principal 的用户名，忽略客户端伪造的身份或项目字段；请求体限制 1 MiB 且拒绝未知字段。
- `POST /profiles` 仅允许已注册 Executor（`executor_key`），当前为 `codex.cli`；同名 Profile 返回 409。`POST /sessions` 要求启用中的 Profile。`POST /runs` 为异步提交，立即返回 `task_no` 与 `run_id`，通过 `GET /runs/{taskNo}` 查询 TaskLink 与事件。
- `POST /runs/{taskNo}/retry` 仅允许 `failed`、`cancelled` 或 `interrupted` 的 Run，复制原始不可变请求并创建新 Run ID、请求事件、TaskLink 与任务行；非终态或已有运行冲突返回 409。
- 大模型输出超过 64 KiB 时写入 `AgentCheckpoint`，终态事件保留截断输出与 `checkpoint_id`/`checkpoint_sequence`；写操作审计动作前缀为 `sitecreator.agent.*`。

### MCP 接口规则

- 端点 `POST /api/sitecreator/agent/mcp` 是无状态 JSON-RPC 2.0（MCP Streamable HTTP 的 JSON 响应模式），固定协议基线 `2026-07-28`：`initialize` 的 `protocolVersion` 必须等于该版本，后续请求若携带 `MCP-Protocol-Version` 头也必须一致，否则返回 JSON-RPC `-32602` 并在 `error.data.supported` 列出受支持版本。
- 认证复用 EasyAdmin 会话 Cookie，未认证 401；端点和 `tools/list` 需要 `sitecreator.factory.read`，无权限 403；请求 `Content-Type` 必须为 `application/json`（否则 415）；携带 `Origin`/`Referer` 时必须同源（否则 403），非浏览器 MCP 客户端可不带这两个头。
- `tools/list` 只发布启动时冻结的 Tool Registry 中已注册的 Tool（`name`、`description`、`inputSchema`、`outputSchema?`、`annotations` 与 `_meta.sitecreator` 的版本/Effect/是否需审批）；默认 Registry 为空，不暴露隐藏或未受限能力。
- `tools/call` 参数：`{ "name", "arguments", "_meta": { "sitecreator": { "session_id", "run_id?", "idempotency_key?", "approval_token?" } } }`。`session_id` 必填且必须属于组合根绑定的当前项目并处于 `active` 状态；`run_id` 省略时取 `mcp:<session_id>`。Actor 只取认证 Principal 用户名，调用统一进入中央 Dispatcher（权限策略、一次性审批、幂等、审计与 `tool.call`/`tool.result`/`tool.failed` 事件）。
- 错误约定：未知方法 `-32601`；未知 Tool、缺少/无效 `session_id`、请求体不是单个 JSON 对象等参数错误 `-32602`；`tools/call` 的策略拒绝、缺少幂等键、审批令牌无效等执行错误返回 `result.isError=true`，并在 `_meta.sitecreator.error_code` 给出 `POLICY_DENIED`、`APPROVAL_REQUIRED`、`IDEMPOTENCY_CONFLICT` 等代码。请求体上限 1 MiB；单个工具结果超过 256 KiB 显式报错。

### 智能助手接口规则

- 7 个接口复用 EasyAdmin 会话与 CMS 权限：只读接口需要 `sitecreator.cms.read`，写接口需要 `sitecreator.cms.write`；未认证返回 401，无权限返回 403。
- 写接口校验 `X-Requested-With: fetch` 与同源 `Origin`/`Referer`（失败 403 `AUTH_CSRF_INVALID`）；运行、取消与回滚写入 EasyAdmin 审计（`sitecreator.agentchat.message` / `.cancel` / `.rollback` / `.session.create`）。
- 进程内单并发槽：已有 `running` 运行（跨会话）时 `POST /message` 返回 409 `SITECREATOR_CHAT_RUN_ACTIVE`；运行中执行回滚同样返回 409。`message` 立即返回 `{session, run}`，执行在后台继续，界面通过 `GET /session` 轮询运行状态、事件与变更。
- `context` 只保留 `tab`、`route`、`locale`、`page_title`、`selected` 五个短字符串字段（各截断到 200 字符），不把页面正文或凭证写入提示词。
- 运行前对站点做文件快照与 `sitecreator export` CMS 快照（`data/agent-chat/snapshots/<runID>/`）；`rollback_ready=false` 或运行中时回滚返回 409 `SITECREATOR_CHAT_ROLLBACK_UNAVAILABLE`（`error.details.reason` 说明原因）。回滚会恢复本次变更文件并导入 CMS 快照、重建 `dist/`，耗时可达 20–30 秒，前端请求超时设为 180 秒。
- 会话或运行不存在返回 404 `SITECREATOR_CHAT_NOT_FOUND`；字段校验失败返回 422。`status` 仅探测本机 `codex --version`，`available=false` 时 `reason` 给出原因；`codex login status` 在自定义 provider 配置下可能显示未登录，不作为可用性判据。

### CMS 接口规则

- 所有 CMS 接口复用 EasyAdmin 会话：只读接口需要 `sitecreator.cms.read`，更新与恢复需要 `sitecreator.cms.write`，提交发布候选需要 `sitecreator.cms.write`，审批（批准/拒绝）、发布上线与回滚需要 `sitecreator.cms.publish`；未认证返回 401，无权限返回 403。
- `project` 查询参数缺省为 `SITECREATOR_SITE_KEY`（默认 `jianyetextiles`）。页面接口必须提供 `route`，路由按渲染层规则规范化。
- 更新请求体为 `{ base_version: <当前版本>, document: <完整文档> }`。版本不匹配返回 409 和 `error.details.current_version`；客户端必须刷新后再合并修改。
- `PUT`/`POST` 写请求必须携带 `X-Requested-With: fetch`，并提供与服务同源的 `Origin` 或 `Referer`，否则返回 403。
- 页面更新和恢复在事务内递增版本并追加不可变历史；响应中的 `preview_updated` 表示内容文件与 `dist/` 静态预览是否同步成功。同步失败不撤销已提交的数据库版本，公开站点仍直接读取数据库内容。
- 页面摘要字段包括 `route`、`title`、`template`、`version`、`updated_at`、`updated_by`；完整页面文档包含标题、摘要、模板、有序 `sections`；镜像页面另带 `mirror: { template, text_blocks[] }`（文本块字段 `key`、`label`、`original`、`value`、`translations`），站点文档可带 `mirror_blocks[]`（页头/页脚全局文案，字段同文本块）。文本块 `key` 必须非空且不重复，单页不超过 5000 条，单条文本不超过 20000 字符，翻译只支持 `en-US` 与 `zh-CN`。站点实际启用的语言由 `SITECREATOR_ENABLED_LOCALES` 控制（默认仅 `en-US`）：未启用语言的前缀路由（如 `/zh`）返回 404，单语言站点不注入语言切换器；停用语言的翻译数据保留在文档中，后续开启即可复用。站点文档中默认语言或启用语言超出允许集合时返回 422。
- 结构化页面：`PageContent.composition` 为可选 `{ page_key, sections[] }`，Section 节点含 `key`、`component_key`、`component_version`、`props` 与 `slots`。`GET /api/sitecreator/cms/components` 返回组件与 Section 契约目录；保存时服务端按 Registry 校验组件存在性、版本兼容性、属性 JSON Schema、Slot 允许的组件与深度（未知组件或非法属性返回 422）。`cmsstore` 额外限制 `page_key` ≤ 300 字符、顶层 Section ≤ 500、节点总数 ≤ 2000。存在 `composition` 的页面在公开站点、`/api/sitecreator/cms/preview` 与 `dist/` 走同一组合渲染路径，并注入 `site.design_tokens` CSS 变量。`GET /api/sitecreator/cms/page/revision?project=&route=&version=` 返回精确历史版本的 `version`、`document`、`created_at`、`created_by`，供修订对比使用。
- 可视化装修预览：`GET /api/sitecreator/cms/preview?project=&route=&locale=` 与公开站点共用同一 Renderer，仅在文本块前插入 `<!--cms:<hex(key)>-->` 定位注释（`key` 的 UTF-8 字节十六进制，不写入属性值）；响应带 `Cache-Control: no-store`、`X-Content-Type-Options: nosniff` 与 CSP `script-src 'none'; object-src 'none'; base-uri 'none'; frame-ancestors 'self'`，并剥离页面 `<script>`；页面内 `/static/` 引用改写为同源 `/api/sitecreator/cms/preview/static/{path}`。公开站点渲染不插入定位注释。静态代理只读，仅暴露 `<siteDir>/static` 下文件并拒绝路径穿越。`locale` 缺省为站点默认语言，仅接受站点已启用语言。
- 图片槽位与素材库：普通槽位 `key` 为模板中的原始图片路径（如 `/static/source/cc/cc0843….svg`），品牌聚合槽位为 `brand:logo` 与 `brand:favicon`；槽位绑定存于站点文档 `asset_slots: { <slot_key>: <素材 URL> }`，随站点版本、修订、快照与静态导出同步，绑定走站点乐观锁并返回新站点记录。`GET /api/sitecreator/cms/asset-slots` 返回 `key`、`kind`（`logo`/`favicon`/`image`/`background`）、`label`、`uses`、`page_count`、`pages[]`、`current_url`、`asset`（绑定到素材库时）。`PUT` 请求体 `{ "slot_key": "...", "asset_id": <id 或 0> }`。上传限 8 MB，`http.DetectContentType` 仅接受 `image/png`、`image/jpeg`、`image/webp`、`image/gif`，不接受 SVG；文件写入 `<siteDir>/static/uploads/<sha256>.<ext>`，同项目同内容重复上传复用已有记录（`created=false`），非法类型/大小返回 422 且 `error.details.fields.file` 给出原因；删除被引用素材返回 409 `SITECREATOR_CMS_ASSET_IN_USE` 并附 `details.slots`。写接口审计事件为 `sitecreator.cms.slot.update`、`sitecreator.cms.asset.upload`、`sitecreator.cms.asset.delete`。
- 内容集合与条目：条目就是 `sc_cms_page` 页面记录，不另存第二份事实源；路由归属为产品 `/product/*`、产品分类 `/product-category/*`、文章 `/blog/*`（或博客索引模板解析出的文章路由）、其余为单页。`GET /content/entries` 支持 `collection`（`products` / `product-categories` / `articles` / `pages`）、`q`（标题或路由）、`page` 与 `page_size`（默认 50，最大 200），返回 `items/total/page/page_size`；列表项含 `thumbnail`（模板首个非 SVG/非 Logo 内容图，已应用素材槽位绑定，前端经预览静态代理加载）。`PUT /content/entry` 只允许修改标题、摘要/SEO 描述与 `fields` 白名单 key（`fields` 键来自条目详情），同步旧值相同的翻译文本；仅修改“产品名称/分类名称”字段时同步页面标题前缀，保证名称字段下次仍可识别；保存走 `sc_cms_page` 乐观锁并触发公开站与 `dist/` 同步。`POST /content/entries` 校验 `slug`（小写字母、数字、连字符），从同集合已有页面克隆模板与文本块、重写文本块 key 前缀并写入 `runtime-manifest.json`，失败回滚模板与清单；`DELETE /content/entry` 同时移除页面记录、清单路由和 `templates/mirror/` 下对应模板（多路由共用模板时只移除路由，不删模板文件），并清理 `sc_cms_created_page` 标记；`pages` 集合（首页、关于、联系等）与站点导航引用的条目禁止删除并返回 422 及 `fields.route` 原因。写接口审计事件为 `sitecreator.cms.content.create`、`sitecreator.cms.content.update`、`sitecreator.cms.content.delete`。
- 集合区块（列表页动态收录）：页面文档 `mirror.collection_blocks[]` 声明 `{key, collection, limit, title}`；模板以 `<!--CMS:collection:start:<key>-->` 与 `<!--CMS:collection:end:<key>-->` 包裹原静态卡片作为回退。`POST /api/sitecreator/cms/content/collection-blocks/bind?project=&route=` 请求体 `{collection, limit, base_version}`：校验集合为 `products` / `product-categories` / `articles`，在后端自动识别该页模板中“直接子元素为条目卡片”的列表容器（至少 2 个直接卡片、覆盖至少 2 个条目），只在该容器原始字节区间插入成对标记并写入 `collection_blocks`，不整页重序列化；重复绑定同一集合返回 422，模板中找不到列表返回 422。`DELETE /api/sitecreator/cms/content/collection-blocks?project=&route=&key=&base_version=` 移除区块声明与模板标记（保留静态回退内容）。绑定/解绑走页面乐观锁、写审计 `sitecreator.cms.collection.bind|unbind` 并同步预览与 `dist/`。渲染时按集合归属生成卡片：`limit` 0 表示不限制，最大 48；集合为空显示空状态提示；取消绑定后页面恢复静态卡片。新建或删除条目后，已绑定的列表页立即收录或移除卡片；未绑定的列表页仍为静态内容。
- 集合模板层：`GET /api/sitecreator/cms/template-groups?project=` 返回集合模板组（`collection`、`name`、`member_count`、`blocks[]`（`key/label/kind/depth/anchors/page_count/member_count/disabled/order`）、`text_blocks[]`（`key/label/original/value/translations/page_count/override_count/customized`））；`PUT /api/sitecreator/cms/template-group?project=` 请求体 `{base_version, collection, disabled_blocks: [key...], text_blocks: [{key,label,original,value,translations}]}`，按实时扫描校验 key、写站点文档 `template_groups[]`（复用站点乐观锁与修订，空配置自动移除），审计 `sitecreator.cms.template.update` 并刷新预览与 `dist/`。渲染时先按 `disabled` 区块锚点原始字节区间移除元素，再按“单页覆盖 ＞ 模板共享 ＞ 页面原文”解析模板文案；产品名称、规格等数据字段不进入模板共享文案。
- WebUI 并列菜单：`/sitecreator/cms`（“站点装修”，菜单“SiteCreator / 站点装修”，旧入口 `/sitecreator/cms/visual` 302 跳转）含页面装修（可视化 / 表单 / JSON 共用同一份草稿、脏状态与保存编排）、品牌与全局、素材库、站点设置、智能助手五个常驻域（`SITECREATOR_RELEASE_APPROVAL=true` 时另有“发布与审批”标签）；`/sitecreator/data`（“数据管理”，菜单“SiteCreator / 数据管理”）独立承载结构化条目 CRUD，列表含缩略图、搜索、`page/page_size` 分页（默认 12 条/页，可切 24/48）。页面装修顶部“结构化内容：<集合> →”跳转数据管理并定位条目，数据管理“在站点装修中打开此页面 →”跳回 `/sitecreator/cms?route=...&view=visual`；带 `project` / `route` / `collection` / `entry` 的深链刷新后还原；素材选择器为页面装修与品牌与全局共用的原生弹窗。
「智能助手」标签（`?tab=agent`）提供会话列表、消息流、运行事件时间线、变更清单与最终回复、取消运行、回滚本次改动；改动清单为空但存在 CMS 快照时显示“CMS 内容已修改（可回滚）”，已回滚运行显示绿色“本次运行已回滚”提示并隐藏回滚按钮。
- 发布与审批（默认关闭）：`SITECREATOR_RELEASE_APPROVAL` 默认 `false`，此时保存草稿直接驱动公开站点（无不可变快照与审批环节），工作台隐藏“发布与审批”标签，`POST /api/sitecreator/cms/releases` 与 `.../{id}/approve|reject|publish|rollback` 返回 409 `SITECREATOR_CMS_RELEASE_APPROVAL_DISABLED`（`GET /releases` 仍可查询）。设为 `true` 后启用：`POST /api/sitecreator/cms/releases` 把工作区站点内容、模板与静态资源固化到 `<siteDir>/releases/<sha256>/`（含 `release-manifest.json` 记录 `runtime_version`、`component_contracts`、`site_version`、`page_count`）；经 `pending → approved → published`（`rejected` 可重提，旧 `published` 转 `archived`）后公开站点与 `/static/` 才读取该快照。保存草稿只改工作区，不影响已发布版本；无 active Release 时公开站点直出工作区（开发直出模式）。`GET /api/sitecreator/cms/site` 与 `PUT` 响应附带 `release_approval_enabled`、`enabled_locales` 与 `active_release`；写操作审计 `sitecreator.cms.release.{create,approve,reject,publish,rollback}`。两个配置项均支持热更新。
- 来源登记：路径中的 `project` 必须等于组合根绑定的当前项目，否则返回 404；读取需 `sitecreator.factory.read`，写入需 `sitecreator.factory.write`，写请求校验 CSRF/同源并审计 `sitecreator.source.create`。`POST` 会规范化 scheme/host、去除 fragment、空路径补 `/`，拒绝 URL 内嵌凭证、本机/私网字面地址与非 http(s) 的网站目标；`allowed_hosts` 自动补齐起始域及其 `www` 变体，采集限额缺省为 `max_pages=30`、`max_depth=2`、`max_assets=500`、`timeout_ms=20000`、单页 8 MiB、单资源 32 MiB、总量 512 MiB。重复 `source_key` 返回 409，校验失败返回 422，持久化在 `sc_reference_source`。DNS 解析后的私网/重定向拒绝仍由采集器在建立连接前执行。
- 证据与多源适配：captures/content/assets/findings/edges 接口同样要求项目匹配、`sitecreator.factory.read`/`sitecreator.factory.write` 权限、写请求 CSRF/同源校验与写审计。Capture 创建后不可修改；上传内容按 SHA-256 内容寻址保存并去重，受来源限额与 EasyAdmin 存储限额约束；删除处于保留期、法律保全或仍被资产/Finding 引用的 Capture 返回 409，权利状态禁止保存返回 422。`lib/discovery/adapters` 以库契约形式提供文档、仓库快照、OpenAPI/JSON Schema 与数据集适配器（先把外部快照转换为 Capture/Finding/锚点再经证据服务持久化），不新增独立 HTTP 路由。

## 三、规划中的 API 分组

| 领域 | 代表性分组 | 范围 |
|---|---|---|
| Project | /api/sitecreator/projects | 组织/工作区/项目、状态、工作目录 |
| Sources | /api/sitecreator/projects/{project}/sources | 已实现来源登记、证据 Capture/Asset/Finding/CrawlEdge 接口与多源适配器库；检查任务编排与定时巡检待实施 |
| Discovery | /api/sitecreator/projects/{project}/inspections | 扫描任务、快照、关系图、发现项和证据 |
| Blueprint | /api/sitecreator/experiences/{experience}/blueprints | Candidate、Version、Diff、Review、Approval |
| Packs | /api/sitecreator/projects/{project}/packs | 显式注册、依赖解析激活、升级预览/人工审批/应用/回滚、激活与升级事件已实现；Pack 管理 WebUI 未做 |
| Content | /api/sitecreator/experiences/{experience}/content | Content Type、Entry、Revision、Taxonomy、本地化 |
| Assets | /api/sitecreator/projects/{project}/assets | 上传、元数据、Rendition、权利和来源 |
| Runtime | /api/sitecreator/experiences/{experience}/preview | Preview Session、Route/Component 校验、渲染诊断 |
| Integration | /api/sitecreator/projects/{project}/connections | Connector、映射、测试、同步、Webhook |
| Quality | /api/sitecreator/experiences/{experience}/quality | 测试配置、执行、报告和证据 |
| Delivery | /api/sitecreator/experiences/{experience}/releases | Build、Candidate、Approval、Deploy、Rollback |
| Agent | /api/sitecreator/agent/* | Profile、Session、Task、Event、Handoff、策略结果 |

精确 Route、Request 和 Response Schema 在对应阶段实施时冻结。上表仅表示能力分组，不代表全部路由已经存在。

## 四、响应和错误规则

遵循 EasyAdmin 正式响应封套：
- 成功：`ok=true`、`data`、`meta`；
- 失败：`ok=false`、`error`、`meta`；
- Request ID 通过 `meta.request_id` 返回。

稳定错误码至少覆盖 Schema 非法、资源不存在、状态冲突、版本不匹配、权限拒绝、策略拒绝、需要审批、幂等冲突、不支持的契约及外部依赖失败。

API Response 不得返回 Secret、无约束文件系统路径、Provider Credential 或未脱敏的敏感任务输出。

## 五、Tool/API 收敛

人类 Handler、Agent Tool、MCP Tool 和事件 Handler 必须调用同一 Application Service，只在传输和身份上下文上存在差异。权限评估、校验、领域状态迁移、幂等、任务生命周期和审计都在 Transport 层以下统一执行。

## 六、事件与 Webhook

需要跨服务/Webhook 互操作时，使用带版本、兼容 CloudEvents 的 Envelope。Webhook 投递必须持久化、可重试、签名、幂等和可观测。内部 Event Log 仍是权威历史。
