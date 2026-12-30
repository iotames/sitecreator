# SiteCreator 当前项目状态

**状态日期**：2026-12-30
**当前基线**：`main` 已包含并列的站点装修工作台（页面装修 / 品牌与全局 / 素材库 / 站点设置 / 智能助手）、独立数据管理页（产品 / 产品分类 / 文章 / 单页 CRUD，缩略图、搜索与分页）、集合模板层（商品 34 页共用模板、区块停用/恢复、共享文案与单页覆盖）、统一素材选择器、图片槽位与品牌套装（`brand:logo` / `brand:favicon`）、素材库上传/去重/引用保护、镜像文本块与 SEO 可视化装修、结构化 Component/Section 页面编辑与主题令牌、修订对比、内容快照导出/导入与部署运维文档、管理后台 Codex 智能助手（自然语言修改站点模板/静态资源与 CMS 内容，运行前快照、取消与回滚）、Windows 桌面启动器（独立目录运行、监听就绪 3 秒后自动打开浏览器并凭一次性本机票据直达后台）；站点发布链路（“发布与审批”工作台、不可变 Release 快照与审批/发布/回滚状态机、`RouteResolver` 公开路由）；P2 发现链路（来源登记、Web 采集与结构分析、不可变证据存储、多源适配器）已全部实施并归档；SQLite 在组合根统一启用 WAL + 单连接 + `busy_timeout`；远程 CI 只对精确推送提交 SHA 有效，推送后以 `main` CI 结果为准；P3–P7 领域能力已在独立 Go 模块落地并通过自动化测试（Blueprint 工程规格、通用内容/素材/工作流、Runtime 组件/路由/SEO、质量 Runner 与浏览器证据、不可变 Release/审批/部署/回滚、Solution Pack Manifest/Registry/升级治理），尚未接入站点 HTTP/WebUI 与 SQLite Repository。

## 一、总体结论

本地 Jianye 仿站与 EasyAdmin CMS 已打通：参考站点镜像采集、页面/站点内容管理、版本历史与恢复、公开站点动态渲染和 `dist/` 静态预览同步均已可用。运行入口为后台 `http://127.0.0.1:19527/`（“站点装修”视图工作台 `/sitecreator/cms` 与“数据管理”数据工作台 `/sitecreator/data` 并列，旧 `/sitecreator/cms/visual` 302 跳转）和公开仿站 `http://127.0.0.1:19528/`。

当前 Jianye 运行实例包含 64 条路由（34 个产品、13 个分类、2 个博客索引、5 篇文章、8 个指南/内容页、1 个作者页和首页），仅启用 `en-US` 与 `zh-CN` 双语；源站默认语言为 `en-US`，可在 CMS 站点设置中切换默认语言，公开站点根路径随默认语言变化，另一语言可通过 `/zh` 或 `/en` 访问。

仿站采用“镜像模板 + 文本块”方案：`tools/mirror/build.py` 用无头 Edge 经本机 `7897` 代理渲染源站，把每个路由的 DOM、CSS、图片和字体下载到本地（`static/source/**`），剥离源站脚本、内联事件处理器与第三方组件（翻译、Chaty 等），把可见文本替换为 `@@CMS:<key>@@` 占位标记并登记为文本块（页面 3439 条 + 页头/页脚全局 45 条，中文默认值先填英文）。运行时不会执行任何参考站点 JavaScript，交互由自带的 `static/js/mirror.js` 提供。

该闭环不代表平台全部完成。P1 Agent Runtime（Executor/Session/Event、Tool Dispatcher/Policy/Approval、Task Center、认证 Run 入口、MCP）与 P2 Discovery（来源登记、Web 采集/分析、不可变证据、多源适配器）已实施并验收归档（`docs/done/P1_AGENT_RUNTIME_DESIGN_PLAN.md`、`docs/done/P2_DISCOVERY_DESIGN_PLAN.md`）；P5 已实施并验收归档（审批与不可变 Release 闭环、RouteResolver 接入公开站点、结构化 Component/Section Registry 与编辑、主题令牌与共享组合渲染均已落地，见 `docs/done/P5_RUNTIME_DESIGN_PLAN.md`）；P4 完整内容与素材治理、P6 发布回滚及 P7 Solution Pack 仍在后续阶段。

## 二、当前可用能力

- **镜像采集**：`tools/mirror/build.py` 生成 `templates/mirror/*.html`（64 个）、`static/source/**`（1006 个静态文件，约 241 MB）、`content/pages.json`（含 `mirror.text_blocks`）、`content/site.json`（含 `mirror_blocks`）与含 `mirror_templates` 的 `runtime-manifest.json`；排除 WooCommerce 系统页、portfolio 占位页等，源站脚本全部移除。
- **采集与分析（P2 基线）**：`lib/capture`、`lib/analysis` 和对应 CLI 子命令支持 HTTP/无头浏览器采集、显式代理（源站可用本机 `7897` 代理）、结构化分析和 Blueprint 输出；带页面上限的 Jianye 基线采集为 20 页、72 个区块，`generate` 仍可用于生成结构化站点实例。
- **来源登记（P2/STEP1）**：`lib/discovery` 规范化网站 URI、允许域与采集限额，拒绝 URL 内嵌凭证及本机/私网字面地址；`internal/discoverystore` 持久化 `sc_reference_source`；`apps/factory` 提供受权限/CSRF 保护的 `/api/sitecreator/projects/{project}/sources` 列表、创建与读取接口（写审计 `sitecreator.source.create`）。DNS 解析后的私网与重定向拒绝仍由 `lib/capture` 在建立连接前执行。
- **不可变证据与多源适配（P2/STEP3–4）**：`lib/discovery/evidence.go` 定义不可变 Capture/Asset/CrawlEdge/Finding 与稳定锚点；`internal/discoverystore` 落 SQLite 四表，二进制内容经 EasyAdmin `storage.Local` 按 SHA-256 内容寻址保存，支持去重、保留期、法律保全、引用保护与项目隔离；`apps/factory/evidence_http.go` 暴露 captures/content/assets/findings/edges 接口（权限/CSRF/写审计）；`lib/discovery/adapters` 提供文档、仓库快照、OpenAPI/JSON Schema 与 CSV/TSV/JSON/JSONL 数据集适配器，统一输出 Capture/Finding/锚点。
- **运行时**：`lib/rendering` 同时支持 Go 模板渲染与镜像模板渲染（按语言替换文本块、缺失翻译回退默认语言、切换 `html lang`、本地化站内链接、注入语言切换器），提供站点实例生成、内容导入/导出、原子写回与静态预览；公开运行时按数据库版本和模板文件签名刷新渲染器。
- **结构化页面与组件 Registry（P5/STEP4）**：`lib/rendering` 内置 8 个组件与 3 个 Section 契约，由组合根注入 `apps/cms`；`GET /api/sitecreator/cms/components` 发布组件目录，页面文档 `composition` 在保存时按 Registry 校验并持久化（PageKey 300 字符、顶层 500 Section、节点总数 2000），公开站点、预览与 `dist/` 共用组合渲染路径并注入 `site.design_tokens` CSS 变量；WebUI“结构”模式支持 Section/组件树、Slot、JSON Schema 属性面板、素材与页面引用、修订对比及主题令牌编辑。
- **CMS 存储**：`internal/cmsstore` 使用 SQLite 表 `sc_cms_site`、`sc_cms_page`、`sc_cms_site_revision`、`sc_cms_page_revision`、`sc_cms_asset`、`sc_cms_created_page`，支持初始灌入、乐观并发版本更新、页面历史查询和恢复、页面新建/删除、素材元数据去重与槽位绑定（随站点版本递增并记入站点修订）；`sc_cms_created_page` 标记通过内容管理新建的条目（用于“新建”标签与清理）。
- **内容快照与部署运维**：`sitecreator export` / `sitecreator import` 在 SQLite 当前内容与单文件 JSON 快照之间往返，支持覆盖保护、新版本写入、站点内容同步和 `dist/` 重建；`docs/DEPLOY.md` 给出运行所需文件/数据清单、端口配置、首次部署、备份恢复与升级流程。
- **CMS API**：`apps/cms` 提供站点/页面读取与更新、页面历史与恢复、内容集合/条目列表与详情、条目新建/更新/删除、图片槽位清单与绑定、素材上传/列表/删除接口（素材列表支持 `q` / `usage` / `sort` / `page` / `page_size` 服务端查询）与发布版本接口（`GET/POST /api/sitecreator/cms/releases`、`.../{id}/approve|reject|publish|rollback`；审批/发布/回滚需 `sitecreator.cms.publish`），复用 EasyAdmin 会话和权限，写操作校验 `X-Requested-With: fetch` 与同源 `Origin`/`Referer`；WebUI 站点装修新增“发布与审批”域。
- **结构化内容管理**：`apps/cms/entries.go` 把站点页面按路由归属到“产品 `/product/*`、产品分类 `/product-category/*`、文章 `/blog/*` 或博客索引模板解析出的文章路由、单页（首页/关于/联系等）”四个集合；条目列表按集合与关键词检索；条目详情提取标题、摘要/SEO 描述、产品名称与 `TH/TD` 成对的产品参数（Composition / Weight / Width 等）作为白名单字段；更新直接写入同一 `sc_cms_page` 记录（保持版本号、修订历史、公开站渲染链路），字段白名单校验、旧版本返回 409；新建条目克隆同集合模板与文本块、重写 key 前缀、生成 `templates/mirror/<slug>.html` 并写入 `runtime-manifest.json`，失败自动回滚；删除条目同时移除页面记录、清单路由与对应镜像模板（多路由共用模板时只移除路由），单页与站点导航引用的条目禁止删除并返回原因。
- **集合区块（列表页动态收录）**：`apps/cms/collection_blocks.go` 在页面装修绑定集合时自动识别模板中“直接子元素是条目卡片”的列表容器（至少 2 张卡片、覆盖至少 2 个条目），只在原始字节区间插入 `<!--CMS:collection:start:<key>-->` / `<!--CMS:collection:end:<key>-->` 成对标记，不整页重序列化；`mirror.collection_blocks[]` 随页面文档存版本、修订与快照。渲染时 `lib/rendering/collection_block.go` 按集合归属生成卡片（标题、摘要、首个非 SVG 内容图、详情链接，`limit` 默认 12、最大 48，空集合显示空状态），公开站、预览与 `dist/` 共用同一路径；未绑定或取消绑定后只移除标记、保留原静态卡片。页面装修 → 表单提供“集合区块（动态列表）”面板：绑定本页列表、调整显示条数、跳转对应集合的内容管理、取消绑定恢复静态。
- **双入口 WebUI（视图层与数据层分离）**：`apps/webui` 在 EasyAdmin 中注册两个并列菜单——“站点装修”（`/sitecreator/cms`）顶部五域标签：页面装修（可视化 / 结构 / 表单 / JSON）、品牌与全局、素材库、站点设置、智能助手；“数据管理”（`/sitecreator/data`）独立复用同一内容 API，产品/分类/文章/单页列表带缩略图、关键词搜索与正式分页（12 条/页，可切 24/48，显示总条数与总页数），条目编辑含标题、摘要、结构化字段、保存并发布、新建/删除与跳回站点装修。页面装修顶部“结构化内容：<集合> →”跳转数据管理并定位条目；带 `project`/`route`/`collection`/`entry` 的深链刷新后还原。共享状态与保存逻辑集中在 `cms/core.js`。
- **集合模板层（商品/分类/文章共用模板）**：`apps/cms/template_layer.go` 按 Elementor 锚点聚合集合成员页模板为模板组，`lib/rendering/template_layer.go` 在渲染前按停用区块锚点原始字节区间移除元素，并按“单页覆盖 ＞ 模板共享 ＞ 页面原文”解析模板共享文案；商品详情模板当前 34 页共用、34 个可停用区块、108 条共享文案，商品名称/规格等数据字段不进入共享文案；写接口 `PUT /api/sitecreator/cms/template-group` 走站点乐观锁、审计与预览/`dist/` 刷新。
- **可视化装修（所见即所得）**：用公开站点同一 Renderer 的预览接口（`/api/sitecreator/cms/preview`，带文本块定位注释与 `data-cms-slot` 图片槽位标记、剥离脚本、CSP 与只读静态代理）在三栏编辑器中实时预览；点击文字改页面/全站文案与翻译、SEO 标题摘要，点击图片识别槽位并从素材库替换或恢复原图；草稿即时回显，支持 1440/768/390 视口、滚轮与键盘滚动、内链切页、放弃修改、未保存提醒与 409 冲突提示，保存沿用“先站点后页面”的乐观锁流程并同步公开站点与 `dist/`。当前覆盖镜像页面的文本块、SEO、图片槽位与品牌套装；不含布局拖拽与结构化 Component/Section 编辑。
- **资产槽位与品牌套装**：模板中的图片引用（`<img src/srcset>`、`<link rel="icon">`、内联 `url()`）自动扫描为槽位；绑定素材后公开站点、预览与 `dist/` 同步生效；`brand:logo` 一次替换 64 页 192 处 Logo（桌面 + 移动），`brand:favicon` 一次替换 64 页 icon，单独槽位优先于品牌槽位。素材库支持 PNG/JPEG/WebP/GIF（≤ 8 MB）上传、SHA-256 内容寻址去重、引用计数与被引用删除保护（409）；页面装修“上传并替换”与素材选择器内上传都会写入 `sc_cms_asset` 进入素材库统一管理；统一素材选择器（页面装修与品牌与全局共用）提供文件名/素材编号搜索、全部/已使用/未使用筛选、最近上传/文件名/大小排序、每页 24 条加载更多、方向键 + Enter 键盘确认与当前素材高亮。
- **智能助手（Codex 对话）**：`apps/agentchat` 提供 7 个 `/api/sitecreator/agent-chat/*` 接口（状态探测、会话列表/创建/详情、发送消息、取消、回滚），复用 CMS 读写权限与同源校验；服务端以 `lib/codexcli` 子进程调用本机 `codex` CLI（`codex exec --json`，工作根 `data/`，`workspace-write` 沙箱）修改 `templates/**`、`static/**`，CMS 数据经 `sitecreator export` / `import --replace` 修改；进程内单并发槽，`internal/agentchatstore` 用 `sc_chat_session` / `sc_chat_message` / `sc_chat_run` 持久化会话、消息与运行（事件、变更清单、快照目录）；运行前做站点文件与 CMS 快照，可取消、可回滚本次文件与 CMS 改动（`data/agent-chat/snapshots/<runID>/{before,cms.json}`）；未安装 `codex` 时界面给出原因，不影响其他域。
- **Windows 桌面启动器**：产品运行态以可执行文件所在目录为运行目录（源码仓库内仍用 `bin/`）；服务监听就绪 3 秒后自动用系统默认浏览器打开管理后台（`0.0.0.0` 监听时取 `127.0.0.1`）。存在启用中的超级管理员时，EasyAdmin 通过 `ReadyInfo.DesktopTicket` 签发一次性本机登录票据（`POST /api/auth/desktop-login`，120 秒有效、单次、仅回环同源），浏览器启动后自动换会话直达后台；空库或无超管时打开首页进入“首次初始化”；非 Windows 不自动打开，监听失败不打开。
- **SQLite 并发安全**：组合根 `cmd/sitecreator` 在打开数据库后统一设置 `journal_mode=WAL`、`synchronous=NORMAL`、连接池单连接与 `busy_timeout=5000`，解决素材上传与素材列表并发读写触发 `SQLITE_BUSY` 的问题（`cmd/sitecreator/sqlite_tune.go` 与并发单测）。
- **公开站点与不可变发布**：保存草稿先提交数据库，再把内容原子写回站点实例并重建 `dist/`；公开站点优先读取当前 active 的不可变 Release 快照（`siteDir/releases/<sha256>/`，含内容、模板与静态资源），无 active Release 时直出工作区（开发直出模式）。保存草稿不会影响已发布版本；只有提交发布候选 → 人工批准 → 发布上线后公开站点才切换，回滚可重新激活曾发布过的历史快照。

## 三、当前验证证据

- 2026-12-28 本地 `make fmt`、`make tidy` 后工作区无残留；`make ci`（`CGO_ENABLED=1`）全部通过：`fmt-check`、`tidy-check`、`mod-verify`、`vet`、`test`、`race`、`build`、`diff-check`；`lib/easyadmin` `go test -count=1 ./...` 通过；7 个前端 JS 文件 `node --check` 通过；`git diff --check` 通过。
- Jianye 64 路由 × 中英双语 128 页全部 200、`@@CMS:` 残留 0；Edge/Playwright 10 个关键页 × 1440/390 视口 0 破图、0 控制台错误、0 横向溢出；后台登录、编辑保存即时生效、历史恢复与 `preview_updated=true` 通过。
- 内容快照往返：真实库导出 64 页（1.34 MB，3439 + 45 条文本块）→ 临时库/临时站点导入生成 128 个 HTML 且无占位残留；未加 `--replace` 被拒且不改库，`--replace` 后站点与 64 页升 v2、修订 128 条；`python tools/mirror/build.py` 可全量重建 64 页模板与 1006 个静态文件。
- 可视化装修端到端（Edge + Playwright，真实鼠标/键盘，隔离临时实例与临时数据）：64 页列表、定位注释、悬停/点击高亮与实际文字位置一致、输入即时回显、放弃修改恢复、滚轮与 PageDown/方向键滚动、桌面/平板/手机视口缩放、点击产品卡片内链切页、页面 + SEO + 全站文案一次保存后公开 `/` 与 3 个其他页面生效、`/zh` 翻译生效且英文不受影响、外部并发修改触发 409 提示且可放弃恢复；除冲突测试的 409 资源日志外 console error 0、页面异常 0、失败请求 0、破图 0。公开站点 HTML 不含 `<!--cms:` 定位注释。
- 单一工作台与品牌资产套装端到端（2026-12-28，隔离临时实例与临时数据）：菜单仅一个“站点装修”、旧 `/sitecreator/cms/visual` 302、四域标签、`brand:logo` 一次替换后 64/64 页 192 处 Logo 生效、`brand:favicon` 64/64 页生效、旧 Logo 出现页面数 0、素材上传去重/SVG 422/删除保护 409/未引用删除清理文件、页面单图槽位替换与恢复同步预览和公开站、站点设置保存、并发 409 冲突提示与重新加载/放弃修改、可视化/表单/JSON 三模式切换；除预期 422/409 资源日志外 console error 0、页面异常 0、失败请求 0、破图 0。
- 结构化内容 CRUD 与统一素材选择器端到端（2026-12-28，隔离临时实例与临时数据，Edge + Playwright）：五域标签；集合计数（产品 34 / 产品分类 13 / 文章 6 / 单页 11）；产品结构化字段编辑保存后公开站与时中文回退同步；内容管理 ↔ 页面装修往返跳转并在 URL 中定位条目；表单模式改文案保存后内容管理显示同一新值；新建产品/文章/产品分类生成独立页面并可访问，删除后公开站 404；原始产品条目可删除（34→33），单页与被导航引用的条目禁止删除（单测 422）；品牌与全局改全局文案保存后公开站生效并可恢复；页面装修与素材选择器上传均入素材库，选择器搜索/筛选/排序/键盘 Enter/当前素材高亮/加载更多/已引用素材删除禁用均通过；除 404 预期资源日志外 console error 0、页面异常 0；SQLite 并发读写单测（`TestTuneSQLiteEnablesWALAndSerializesConcurrentAccess`）通过。数据管理层与集合模板层端到端（2026-12-28，隔离实例 `tmp/accept-data-layer-1`，端口 19537/19538，Edge/CDP）：数据管理产品 34 条、12 条/页共 3 页、12/12 缩略图加载且无 404；条目规格字段独立保存仅影响目标商品并恢复；商品 2×2 Rib Knit 模板面板显示“商品详情模板 · 34 页共用”、34 个区块、108 条共享文案，停用/恢复 FAQ 公开页计数 2→1→2，共享文案替换与恢复同步公开页；console error 0。集合区块与动态列表收录端到端（2026-12-28，隔离实例 `tmp/accept-col-1`，Edge/Playwright 21/21）：首页绑定 products 写入成对标记并渲染 12 张动态卡片，条数改 2 / 改回 12 即时生效，新建产品自动收录、删除自动移除，取消绑定恢复静态；博客列表绑定 articles 渲染 6 张文章卡片；console error 0、HTTP≥400 为 0。
- 管理后台 Codex 智能助手验收（2026-12-28，隔离实例 `tmp/accept-chat-1`，端口 19537/19538，真实 `codex-cli 0.170.0` + Edge/Playwright）：页面显示“已连接 codex-cli 0.170.0”；自然语言创建 `static/agent-accept.txt`（`hello-from-codex`）→ 界面显示变更清单与助手回复“完成”→ 回滚后文件删除、界面显示“本次运行已回滚”（10/10）；自然语言经 `export`/`import` 修改首页文本块 → 数据库与公开首页同步显示新文案（中英）→ 回滚后数据库与公开首页恢复原文（10/10）；两次验收 console error 0、页面异常 0、HTTP≥400 为 0。
- Windows 桌面启动器验收（2026-12-29，Windows 实机）：独立目录仅 `sitecreator.exe` + `data/`，从 `C:\Windows\Temp` 启动打印 `运行目录: <独立目录>`；监听就绪 3 秒后自动打开系统默认浏览器并直达后台（`POST /api/auth/desktop-login` 200、审计 `auth.desktop_login=success`）；空库显示首次初始化页；19527 被占用时退出码 1 且不打开浏览器；真实 `bin/` 同样通过。自动化：`lib/easyadmin` `go test ./...`、`cmd/sitecreator` 单测、`webui/_test` 53/53 通过。
- P3–P7 领域模块自动化验收（2026-12-29）：`cd lib/experience && go test ./...`、`lib/content`、`lib/rendering`、`lib/quality`、`lib/delivery`、`lib/solutionpacks`、`lib/solutionpacks/b2b-catalog`、`lib/capture` 全部通过；`lib/quality/browser/cdpcapture` 与 `lib/capture` 在本机 Edge 上完成真实 CDP 单页取证与自对比；`go build ./...` 与 `internal/archtest` 通过。明细见 `docs/plan/FEATURE_ACCEPTANCE.md`。
- P1/STEP3 权限策略与一次性审批验收（2026-12-30）：`go test ./internal/agentpolicy ./internal/agentstore ./internal/tooldispatch ./internal/toolvalidation ./internal/agenttask ./apps/factory` 与 `cd lib/agent && go test ./...` 通过；`sc_tool_approval` 条件更新保证并发下仅一次消费；Dispatcher 在事件不可持久化时不执行工具。
- P1/STEP4 Task Center、真实 Executor 与认证 Run 入口验收（2026-12-30）：`go test -count=1 ./internal/agentexecutor ./internal/agenttask ./apps/factory` 与 `go build ./cmd/sitecreator` 通过；`internal/agentexecutor` 注册真实 `codex.cli` Executor（探测/生命周期/超时取消/输出上限与脱敏），`apps/factory` 提供认证后的项目级 Profile/Session/Run/Retry HTTP 入口（401/403、CSRF 与同源、身份来自认证上下文、写审计），应用层 Retry 创建新 Run/Event/TaskLink/task row，大输出写 `AgentCheckpoint`；真实 PersistedCenter+SQLite 端到端、提交回滚、取消与重启恢复测试通过。
- P1/STEP5 MCP Adapter 与统一能力入口验收（2026-12-30）：`apps/factory/mcp.go` 提供 `POST /api/sitecreator/agent/mcp`（无状态 JSON-RPC 2.0 HTTP，固定协议基线 `2026-07-28`，`initialize`/`ping`/`tools/list`/`tools/call`/`notifications/*`），仅发布冻结 Tool Registry，`tools/call` 统一进入中央 Dispatcher（Policy/审批/幂等/审计/工具事件）；身份只来自 EasyAdmin 会话，Project 由组合根绑定，`_meta.sitecreator.session_id` 必须绑定当前项目 active 的 Agent Session；不支持协议版本、未知 Tool/Session、缺幂等键与缺审批令牌均显式失败。`go test -count=1 ./...` 与全部嵌套模块、`go vet`、`gofmt -l`、`go build ./cmd/sitecreator` 通过；`TestMCPProtocolNegotiationAuthAndCatalogue`、`TestMCPToolCallPolicyParityWithRunPath` 证明 HTTP Run 路径与 MCP 授权等价。
- P2/STEP1 来源登记与采集范围验收（2026-12-30）：`cd lib/discovery && go test -count=1 ./...`、`go test -count=1 ./internal/discoverystore ./apps/factory`、`cd lib/capture && go test -count=1 ./...` 通过；验证 URL 规范化与空路径补 `/`、允许域自动补齐 `www` 变体、凭证/本机/私网字面地址拒绝、限额默认与非法值、SQLite 持久化/重复 409/跨项目隔离、HTTP 401/403/CSRF/项目路径 404 及写审计；执行期 STEP 文档已删除。
- P2/STEP3–4 证据与多源适配器、P5 结构化编辑验收（2026-12-30）：`go test -count=1 ./...`（根模块）与全部嵌套模块、`go vet` 通过；`cd lib/discovery && go test -count=1 ./... && go vet ./...`、`cd lib/rendering && go test -count=1 ./... && go vet ./...`、`go test -count=1 ./internal/cmsstore ./apps/cms ./cmd/sitecreator` 通过；`gofmt -l` 无未格式化文件；`node --check` 通过 CMS WebUI 四个 JS 文件。覆盖证据持久化/恢复、SHA-256 去重、保留期/法律保全/引用保护、项目隔离、多源 Fixture、组件目录认证/权限、`composition` 保存校验与 422、共享组合渲染、修订读取与组合数量限制。P2 已归档至 `docs/done/P2_DISCOVERY_DESIGN_PLAN.md`。

- P5 审批发布闭环与 RouteResolver 接入验收（2026-12-30）：`go test -count=1 ./...`（根模块全量）与全部 13 个嵌套模块、`go vet ./...`（根与全部嵌套模块）、`gofmt -l`、`go build ./...`、`git diff --check`、9 个 CMS WebUI JS 文件 `node --check` 通过；`CGO_ENABLED=1 go test -race -count=1 ./apps/cms -run TestCMSRelease` 与 `lib/easyadmin` `go test -count=1 ./...` 通过。Edge + Playwright 隔离实例（非默认端口、临时数据库与临时站点目录）：提交发布候选 → 批准 → 发布上线 → 公开站点与 `/static/` 读取不可变 Release 快照 → 保存工作区草稿（预览显示草稿、公开站点仍为旧 Release）→ 第二次提交/批准/发布（公开站点切换）→ 回滚恢复首个 Release；结构化编辑器组件目录 8 个、创建结构化组合、添加 Section、保存草稿、结构预览渲染且公开站点不受工作区保存影响；预览 desktop/tablet/mobile 视口（1440/768/390px）与父视口 1440/768/390 无横向溢出；键盘 Enter 激活模式按钮；可视化/表单/JSON/结构四模式可见控件均有可访问名称；console error 0、页面异常 0、失败请求 0。未做完整 WCAG 2.2 AA 人工审查；本机 Windows 无法直接执行 Makefile POSIX 目标，已逐项等价执行门禁。
- 逐项测试名、命令与未覆盖边界见 `docs/plan/FEATURE_ACCEPTANCE.md`。

## 四、未完成事项

- **P1 生产治理**：STEP1–5 已验收归档（`docs/done/P1_AGENT_RUNTIME_DESIGN_PLAN.md`）：EasyAdmin 权限策略、一次性持久化审批、工具事件流、真实 `codex.cli` Executor、认证后的项目级 Run/Retry HTTP 入口、应用层重试与大输出 Checkpoint、MCP Adapter 与 HTTP/MCP 授权等价测试均已落地。剩余：人类审批创建/决策 HTTP 入口随首批受门禁 Tool 提供；Tool Registry 默认不注册任何 Tool，当前无生产 Tool 可调用。
- **P2 证据与多源适配**：全部实施切片已完成并归档至 `docs/done/P2_DISCOVERY_DESIGN_PLAN.md`。剩余边界：定时保留清理调度、远程拉取调度与自动巡检未接入；参考内容仍仅作不可信输入。
- **P3/P4 领域层已落地**：`lib/experience`（Blueprint Schema/版本/Diff/治理）、`lib/content`（ContentType/Revision/Asset/Workflow/Localization）、`lib/solutionpacks/b2b-catalog`（Jianye Catalog/Inquiry，询盘生成人工跟进任务）均有自动化测试；P4 已完成接入并验收归档（`docs/done/P4_CONTENT_DESIGN_PLAN.md`）：`internal/contentstore` SQLite 仓储（Content Type/Entry/Revision/关系/Taxonomy/Workflow 迁移历史/Locale Variant/Asset 元数据与审计）与 `apps/factory/content_http.go` HTTP API 已接入组合根，`go test ./...` 通过；WebUI 表单未做；P3 仍未接入 SQLite Repository、HTTP API/WebUI 与 `cmd/sitecreator` 组合根；产品/产品分类/文章数据管理与集合模板层等站点侧能力已独立交付。
- **P5 Runtime/Authoring**：已验收归档至 `docs/done/P5_RUNTIME_DESIGN_PLAN.md`：`lib/rendering` 的 Route 解析、模板热重载、Component/Section Registry、SEO 与共享 Renderer 已由组合根注入 `apps/cms`；结构化 Component/Section 编辑、主题令牌、修订对比、审批/不可变 Release 闭环（`sc_cms_release` + `releases/<sha256>` 快照）与 `RouteResolver` 接入公开站点均已落地并通过自动化 + Edge/Playwright 验收。剩余边界：完整 WCAG 2.2 AA 人工审查、拖拽排序、非镜像页面不能镜像预览点选、Jianye 生产发布未执行。
- **P6 质量与发布**：`lib/quality`（九维度 Fail-closed Runner、浏览器证据/像素与布局 Diff/SEO/性能检查、真实 CDP 单页取证）与 `lib/delivery`（不可变 Release、人类审批、部署、健康检查、回滚、只追加审计）已落地并有自动化测试；仍缺 SQLite Repository/HTTP API/组合根接入、真实 Jianye 质量基线与 Production 发布；Connector/Webhook（STEP1–2）经评估延期。
- **P7 Solution Pack**：`lib/solutionpacks`（Manifest、版本 Registry、依赖解析、升级/迁移/回滚治理）与 B2B Catalog Pack 拆分已落地并有自动化测试；仍缺 SQLite Repository/HTTP API/组合根接入；第二种 Experience 验证（STEP3）经评估延期（当前无真实第二站点需求）。

## 五、运行与接手入口

- `README.md`：本地启动、采集/生成和验证命令。
- `docs/DEPLOY.md`：运行所需文件与数据、配置、首次部署、内容快照备份恢复、升级与重建流程。
- `docs/API.md`：CMS API 与权限约束。
- `docs/DATA_MODEL.md`：`sc_cms_*` 表结构和版本语义。
- `docs/plan/TODO.md`：下一实施顺序。
- `docs/plan/FEATURE_ACCEPTANCE.md`：当前验收事实与未覆盖边界。
- `docs/plan/README.md`、`docs/plan/REVIEW.md`：计划与审查规则。
- `docs/done/AGENT_WORKBENCH_DESIGN_PLAN.md`：管理后台 Codex 智能助手的设计与验收。
- `docs/done/P5_RUNTIME_DESIGN_PLAN.md`：P5 动态 Runtime 与可视化编辑设计、验收结论与已知边界。
- `tools/mirror/README.md`：镜像采集脚本的依赖、用法与处理规则。

## 六、需要人类确认

- Jianye 产品单位、测量依据、MOQ、寄样规则、声明与证书。
- 照片、Logo、文章和证书素材的复用权利。
- Production 发布、DNS/域名变更、凭证披露和破坏性操作需明确授权。
