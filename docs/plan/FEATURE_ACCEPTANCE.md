# SiteCreator 功能验收台账

**状态日期**：2026-12-28
**适用基线**：`main` 已包含 CMS 双入口（站点装修 / 数据管理）与集合模板层、图片槽位与品牌套装、素材库、内容快照导出/导入、部署文档、CMS 可视化装修改动与管理后台 Codex 智能助手；远程 CI 只对精确提交 SHA 有效。

本台账只记录当前可验证事实。单元测试、真实依赖集成测试、浏览器验收和生产验收分别记录，不把 CI 通过等同于完整产品交付。

## 一、当前验收矩阵

| 能力 | 主要实现 | 验证证据 | 结论 | 未覆盖边界 |
|---|---|---|---|---|
| 数据管理与集合模板层 | `apps/cms/entries.go`、`apps/cms/template_layer.go`、`lib/rendering/template_layer.go`、`apps/webui/assets/pages/sitecreator/cms/data.js`、`views/content.js`、`views/pages.js` | `go test ./internal/cmsstore ./apps/cms`、`lib/rendering` 独立测试、新增缩略图/共享文案数据隔离单测；隔离实例 `tmp/accept-data-layer-1`（19537/19538，Edge/CDP）：产品 34 条、12 条/页 3 页、12/12 缩略图加载；条目字段独立保存仅影响目标商品；商品模板 34 页共用、34 区块、108 共享文案；FAQ 停用/恢复公开页 2→1→2；共享文案替换/恢复同步公开页；console error 0 | 自动化 + 浏览器验收通过 | 模板区块管理依赖 Elementor 锚点；不做区块拖拽排序与单页隐藏模板区块 |
| Factory 与平台只读接口 | `apps/factory`、`apps/agent`、`apps/experience` | 现有 Go 单测 | 自动化通过 | 不代表所有 Runtime/Tool 已装配 |
| Agent Runtime 基础 | `lib/agent`、`internal/agentstore`、`internal/tooldispatch`、`internal/agenttask` | 现有 Registry、Dispatcher、SQLite 与 PersistedCenter 集成测试 | 自动化/集成通过 | Executor 为 Test Double；真实 Policy/Approval/Provider/MCP 未接入 |
| 参考站点采集 | `lib/capture`、`capture` 子命令 | 单元测试与 Jianye 基线实采（20 页、600 资源） | 已实跑 | 只作为不可信参考输入，不认定素材权利 |
| 结构分析与 Blueprint | `lib/analysis`、`analyze` 子命令 | 单元测试与 Jianye 基线 20 页/72 区块结果 | 自动化与案例实跑通过 | Audience/Journey/Diff/Approval 未完成 |
| 镜像采集与文本块标记 | `tools/mirror/build.py` | `python tools/mirror/build.py` 全量重建 64 路由：64 个镜像模板、1006 个静态文件（约 241 MB）、3439 条页面文本块、45 条全局文本块；4 个源站 404 资源以空 data URI 兜底 | 已实跑 | 依赖本机 Edge 与 `7897` 代理；素材权利待确认 |
| 站点实例与静态预览 | `lib/rendering`、`generate` 子命令 | `render_test.go`、`mirror_test.go`；Jianye 64 路由与 `dist/` 输出 | 自动化与案例实跑通过 | 未形成不可变 Release |
| Jianye 仿站复原 | `templates/mirror/*`、`apps/cms/site_server.go`、运行数据 `data/sites/jianyetextiles` | 128 个页面（64 路由 × 中英）均返回 200，无 `@@CMS:` 残留；945 个静态资源引用、384 个站内链接均返回 200；Edge/Playwright 10 个关键页 × 1440/390 视口 0 破图、0 控制台错误、0 失败请求、0 横向溢出 | 本地验收通过 | 无障碍与视觉回归尚未自动化；素材权利待确认 |
| CMS SQLite 持久化 | `internal/cmsstore` | `store_test.go`：种子、更新、乐观并发、历史、恢复、站点更新、镜像文本块与全局文案持久化；`asset_test.go`：素材创建/去重/拒绝 SVG/列表/删除、槽位绑定与清除、站点版本递增与修订；`snapshot_test.go`：快照导出/导入、覆盖保护、删除页面保留历史、重导入版本衔接与严格解码 | 自动化通过 | 未覆盖多站点运营 |
| CMS 内容快照导出/导入 | `internal/cmsstore/snapshot.go`、`cmd/sitecreator/content_io.go` | `go test -count=1 ./cmd/sitecreator ./internal/cmsstore`；本地真实库导出 64 页（1.34 MB），临时库导入后 128 个预览页且无 `@@CMS:` 残留；未加 `--replace` 冲突被拒绝，`--replace` 后站点/页面升为 v2 | 自动化与本地实跑通过 | 不含账号、审计、修订历史和媒体文件；公开服务在线导入未做并发压测 |
| 部署与运维文档 | `docs/DEPLOY.md`、`README.md`、`tools/mirror/README.md` | 运行所需文件/数据清单、端口与配置、首次部署、备份恢复、升级和镜像重建流程已对照源码与本地运行核对 | 文档已核对 | 未在独立生产主机与反向代理环境实机部署 |
| CMS API 与安全边界 | `apps/cms/handlers.go`、`assets.go`、`module.go` | `module_test.go`：401、403、来源校验、保存、409、恢复、公开渲染；`mirror_module_test.go`：镜像文本块与全局文案编辑、翻译回退、站内链接本地化；`assets_test.go`：槽位列表、上传/去重/拒绝 SVG、品牌槽位全站替换、引用删除保护（409）、解绑删除、旧入口 302 | 自动化通过 | 尚未接入 Agent Tool/MCP Parity |
| CMS WebUI | `apps/webui` 原生 ESM 页面（`pages/sitecreator/cms/{index,core}.js`、`views/{pages,brand,assets,settings}.js`） | `node --check`；Edge/Playwright 登录后菜单仅一个“站点装修”、四域标签、64 页列表、首页 96 条文案行、界面编辑保存后公开站即时生效、恢复原文、409 冲突重新加载/放弃 | 浏览器验收通过 | 未做桌面/移动全矩阵和 WCAG 自动/人工验收 |
| 公开仿站同步 | `apps/cms/site_server.go`、`service.go` | 保存后 `19528` 即时显示修改，`preview_updated=true`；恢复后原文还原 | 端到端通过 | 模板/CSS 大规模变更、高并发和缓存策略未压测 |
| CMS 可视化装修（镜像文本块 + SEO + 图片槽位） | `apps/cms/preview.go`、`apps/webui/assets/pages/sitecreator/cms/views/pages.js`、`lib/rendering/render.go`、`lib/rendering/slots.go` | `go test -count=1 ./apps/cms ./internal/cmsstore`、`lib/rendering` 单测；Edge + Playwright 真实浏览器验收：点选高亮与坐标一致、实时回显、放弃修改、滚轮/键盘、1440/768/390 视口、内链切页、页面+SEO+全站文案一次保存、中文翻译保存、409 冲突、可视化/表单/JSON 三模式切换、点击图片槽位替换/恢复原图；除故意触发的 409 资源日志外 console error 0、异常 0、失败请求 0、破图 0 | 浏览器验收通过 | 不含布局拖拽、结构化 Component/Section 编辑与无障碍自动验收 |
| 资产槽位、品牌套装与素材库 | `apps/cms/assets.go`、`internal/cmsstore/asset.go`、`lib/rendering/slots.go`、`apps/webui/assets/pages/sitecreator/cms/views/{brand,assets}.js` | 单测 `slots_test.go`、`asset_test.go`、`assets_test.go`；隔离临时实例浏览器验收：上传并替换 `brand:logo` 后 64/64 页 192 处 Logo 生效、`brand:favicon` 64/64 页生效、旧 Logo 出现页面数为 0；恢复原图后引用归零；重复上传 `created=false` 去重；SVG 上传 422 且前端显示字段错误；未引用素材删除清理磁盘文件；被引用素材按钮禁用且 API 返回 409；页面单个图片槽位替换/恢复后预览与公开站同步 | 自动化 + 浏览器验收通过 | 不含素材权利/来源流转、图片裁剪/缩放、跨环境媒体文件随快照迁移 |
| CMS 预览接口安全边界 | `apps/cms/preview.go`、`lib/rendering/slots.go` | `preview_test.go`：401、定位注释（属性内不插）、双语与 `html lang`、meta 标签、CSP 与 `no-store`/`nosniff`、脚本剥离、静态 CSS/图片代理、路径穿越拒绝、公开渲染无注释且保留脚本；`slots_test.go`：预览 `data-cms-slot` 标注与公开渲染不标注 | 自动化通过 | 仅本机回环实测，未做公网反向代理场景验证 |
| EasyAdmin 基础库 | `lib/easyadmin`（`a1a25c6`） | `go test -count=1 ./...` 全部通过；`//go:embed all:assets` 修复构建内嵌资源 | 自动化通过 | 生产部署环境未验证 |
| 结构化内容 CRUD 与统一素材选择器 | `apps/cms/entries.go`、`internal/cmsstore/page_ops.go`、`apps/webui/assets/pages/sitecreator/cms/views/content.js`、`cms/core.js`（素材选择器）、`cmd/sitecreator/sqlite_tune.go` | 单测 `entries_test.go`（集合归属、条目检索、字段提取、公开站同步与中文回退、409 版本冲突、未知字段 422、新建产品克隆模板/清单/公开访问、重复 slug 422、原始产品删除、单页与导航引用删除保护、素材查询参数）、`page_ops_test.go`（页面新建/冲突/修订/删除/创建标记）、`sqlite_tune_test.go`（WAL、busy_timeout、并发读写下无 SQLITE_BUSY）；隔离临时实例 Edge/Playwright 浏览器验收：五域标签、集合计数 34/13/6/11、产品字段编辑保存后公开站同步并恢复、内容管理 ↔ 页面装修往返定位、表单改文案 → 内容管理同一值、新建产品/文章/分类公开访问与删除 404、原始产品删除 34→33、品牌全局文案修改公开生效并恢复、上传入素材库、选择器搜索/筛选/排序/键盘 Enter/当前高亮、已引用素材删除禁用、删除未引用素材 | 自动化 + 浏览器验收通过 | 无通用 Content Type 注册与自定义字段；无批量操作 |
| 集合区块与动态列表收录 | `lib/rendering/collection_block.go`、`lib/rendering/render.go`、`apps/cms/collection_blocks.go`、`apps/webui/assets/pages/sitecreator/cms/views/pages.js`（表单“集合区块（动态列表）”面板）、`cms/core.js`（`openContentCollection`） | 单测 `lib/rendering/collection_block_test.go`（绑定渲染、limit、本地化、未绑定保留静态、空集合提示、跳过头像与 SVG 取大图）、`apps/cms/collection_blocks_test.go`（自动识别列表容器并插入标记、重复绑定 422、新建条目后公开首页自动收录、删除后移除、解绑恢复静态模板）；隔离临时实例 Edge/Playwright 验收：集合区块面板出现且下拉含 products/articles/product-categories → 绑定首页产品区写入成对标记且仅落在产品网格 → 公开首页 12 张动态卡片（原静态产品卡片被替换、分类网格仍保留）→ 条数改 2 保存后 2 张、改回 12 → 跳转内容管理带 collection=products → 新建产品出现在首页且详情 200 → 删除后首页自动移除 → 取消绑定模板标记清零、静态卡片回归、公开首页无动态区块 → 博客列表绑定 articles 后公开 /blog 渲染 6 张文章卡片（无头像误选、大图正常） | 自动化 + 浏览器验收通过 | 集合区块不按分类/标签做关系筛选（绑定分类页会显示集合全部条目）；未绑定列表页需手动绑定一次 |
| 管理后台 Codex 智能助手 | `lib/codexcli`、`internal/agentchatstore`、`apps/agentchat`、`apps/webui/assets/pages/sitecreator/cms/views/agent.js` | `go test ./lib/codexcli ./internal/agentchatstore ./apps/agentchat ./apps/cms ./cmd/sitecreator`；隔离实例真实 `codex-cli 0.170.0` + Edge/Playwright 验收：文件创建/变更清单/回滚 10/10、CMS 文本块 export/import 修改/公开站同步/回滚 10/10，console error 0、HTTP≥400 为 0 | 自动化 + 真实 Codex 浏览器验收通过 | 仅本机已安装 Codex CLI 的适配器；不替代 P1 通用 Provider/Policy/Approval/MCP；单并发槽、无多用户隔离 |

## 二、最近一次完整门禁结论

- 2026-12-28 本地 `make fmt`、`make tidy` 后工作区无格式/模块元数据残留；`make ci`（Windows 使用 `CGO_ENABLED=1`）全部通过：`fmt-check`、`tidy-check`、`mod-verify`、`vet`、`test`、`race`、`build`、`diff-check`；`lib/easyadmin` `go test -count=1 ./...` 通过；8 个前端 JS 文件（`cms/index.js`、`cms/core.js`、`cms/views/{pages,brand,assets,settings,agent}.js`、`webui/pages.js`）`node --check` 通过；`git diff --check` 通过。
- 自动化覆盖：`TestSnapshotExportImportAndReplace`、`TestSnapshotValidationAndDecode`、`TestSQLiteCLIDSN`、`TestSnapshotFileRoundTrip`、`TestResetPreviewDir`、`lib/rendering` 槽位扫描/替换/品牌聚合/预览标注单测、`internal/cmsstore` 素材生命周期与槽位绑定单测、`apps/cms` 资产上传/去重/拒绝 SVG/引用删除保护/旧入口 302 单测，以及既有 CMS/渲染/镜像测试。
- 端到端实跑（上一轮既有基线）：128 个双语页面 0 异常；10 个关键页 × 1440/390 视口 0 破图、0 控制台错误；后台编辑保存即时生效并返回 `preview_updated=true`；内容快照导出 64 页（1.34 MB）→ 临时库导入生成 128 个 HTML、`--replace` 后升 v2（修订 128 条）。
- 单一工作台与资产套装浏览器验收（2026-12-28）：隔离临时实例（非默认端口、临时数据库、临时站点目录），Edge/Playwright 真实交互。验证：登录后菜单仅一个“站点装修”、`/sitecreator/cms/visual` 302 到新入口、64 页加载、四域标签切换、可视化点选首页文案并保存后公开站生效、品牌 `brand:logo` 替换后 64/64 页共 192 处 Logo 生效、`brand:favicon` 64/64 页生效、旧 Logo 出现页面数为 0、恢复原图后引用归零；素材库重复上传去重、SVG 上传 422 并显示字段错误、未引用素材删除清理磁盘文件、被引用素材按钮禁用且 API 返回 409；页面单个图片槽位替换/恢复后预览与公开站同步；站点设置保存、并发 409 冲突提示（banner 文案“保存冲突：内容已被其他人更新，当前修改尚未保存。请重新加载最新内容后再编辑。”且无重复）、重新加载与放弃修改、可视化/表单/JSON 三模式切换；除故意触发的 422/409 预期资源日志外 console error 0、页面异常 0、失败请求 0、破图 0；未触碰真实站点数据目录。
- 结构化内容 CRUD 与统一素材选择器浏览器验收（2026-12-28，隔离临时实例 `tmp/accept-092520`，非默认端口 19537/19538，Edge/Playwright 真实交互）：五域标签“页面装修 | 内容管理 | 品牌与全局 | 素材库 | 站点设置”；集合计数“产品 34 / 产品分类 13 / 文章 6 / 单页 11”；搜索 `waffle` 命中 5 条并定位 `/product/waffle-knit`；修改 Composition 保存后公开站 200 且包含新值、页面版本 v1→v2、恢复后公开站还原；内容管理 → 页面装修 → 返回内容管理 URL 带 `collection=products&entry=/product/waffle-knit` 并定位同一条目；页面装修表单改 Composition 保存后内容管理显示同一新值并可恢复；新建 `/product/accept-test-knit`、`/blog/accept-article`、`/product-category/accept-category` 均公开 200，删除后 404；删除原始产品 `/product/2x2-rib-knit` 后公开 404、产品数 34→33；素材选择器搜索、已使用/未使用筛选、文件名排序、方向键 + Enter 选择、关闭后重新打开当前素材高亮 1 条均通过；页面装修上传与选择器内上传均进入素材库并可检索；素材库已引用素材删除按钮禁用、未引用素材删除后计数归零；品牌与全局修改全局文案保存后公开站出现标记并恢复；除测试主动请求 404 外 console error 0、页面异常 0。修复的缺陷：SQLite 并发读写 `SQLITE_BUSY`（组合根 WAL + 单连接 + `busy_timeout`）；`openTab` 调 `syncUrl()` 清除 `route` 导致深链总落首页；表单模式镜像文案输入不触发草稿与保存（缺 `id` 被提前拦截）；内容管理首次进入时 `mount` 与 `render` 重复初始化导致回跳到列表首项。
- 数据管理与集合模板层浏览器验收（2026-12-28，隔离临时实例 `tmp/accept-data-layer-1`，非默认端口 19537/19538，Edge/CDP 真实交互）：EasyAdmin 并列菜单“站点装修 / 数据管理”；数据管理产品列表 34 条、12 条/页、共 3 页，12/12 缩略图加载（预览静态代理）且无 404；翻页条目不重复；编辑 2×2 Rib Knit HTTPS 规格字段保存后仅该商品公开页变化、其他商品不变；商品详情模板面板显示“商品详情模板 · 34 页共用”、34 个区块、108 条共享文案，FAQ 区块停用/恢复公开页 FAQ 计数 2→1→2，模板共享文案 Request a Free Swatch→Get a Free Swatch→恢复后公开页同步且还原；数据页“保存并发布”脏状态刷新与“产品名称”改后标题前缀同步已修复；console error 0。
- 集合区块与动态列表收录浏览器验收（2026-12-28，隔离临时实例 `tmp/accept-col-1`，非默认端口 19537/19538，Edge/Playwright 真实交互）：21/21 检查通过——首页表单出现“集合区块（动态列表）”面板；绑定 products 后 `home.html` 在 `jy-grid` 容器内写入 `<!--CMS:collection:start:products-1-->` / `end` 标记（不整页重序列化）；公开首页渲染 12 张动态卡片（`data-site-collection="products"`），原静态产品卡片被替换、另一组分类网格仍保留；显示条数改为 2 保存后公开首页只剩 2 张，改回 12 恢复；点击“管理产品条目 →”跳到内容管理且 URL 带 `collection=products`；新建 `/product/collection-test-knit` 后首页自动出现该卡片、详情页 200；删除后首页自动移除；取消绑定后模板标记清零、静态卡片回归、公开首页不再渲染动态区块；博客列表绑定 articles 后公开 `/blog` 渲染 6 张文章卡片。console error 0、页面异常 0、HTTP≥400 为 0。修复：卡片配图改为按宽高面积取最大内容图并跳过 SVG 与头像，避免文章列表卡片误用 22px 作者头像。
- 管理后台 Codex 智能助手文件修改验收（2026-12-28，隔离实例 `tmp/accept-chat-1`，端口 19537/19538，真实 `codex-cli 0.170.0` + Edge/Playwright，10/10）：工作台第六标签「智能助手」显示“已连接 codex-cli 0.170.0”；发送自然语言请求后 Codex 创建 `static/agent-accept.txt`（内容 `hello-from-codex`），界面显示新增改动清单与助手回复“完成”；点击回滚（请求超时 180 秒）后文件被删除、界面显示绿色“本次运行已回滚”提示；无 console error、无页面异常、无 HTTP≥400。修复：`cms.Module.Store()` 共享同一 `cmsstore.Store` 解决 SQLite 源重复注册；新建对话后立即发送的会话竞态；回滚后改动卡片重复渲染。
- 管理后台 Codex 智能助手 CMS 内容修改验收（2026-12-28，隔离实例 `tmp/accept-chat-1`，真实 `codex-cli 0.170.0` + Edge/Playwright，10/10）：自然语言请求触发 Codex 通过 `sitecreator export` / `import --replace` 修改首页文本块 `p:home:f125e2e5b9`，数据库值变为 `Codex-CMS-Accept-2026`、中文变为 `Codex-CMS-验收-2026`，公开首页同步显示新文案；回滚后数据库与公开首页恢复原文案，界面显示已回滚；无 console error、无页面异常、无 HTTP≥400。修复：仅 CMS 修改（文件变更清单为空）时按 `cms_rollback_ready` 显示回滚入口。

## 三、尚未验收或未实现

- P1：真实权限策略与审批、真实 Provider/Executor、认证后的项目级 Run Submit、MCP、故障窗口与重启恢复。
- P3：通用 Content Type 注册与自定义字段、批量操作；集合区块的关系筛选（按分类/标签过滤条目）。
- P4：通用 Content Type/Entry/Revision/关系、Asset 权利与来源、本地化、Editorial、Jianye Catalog/Inquiry。
- P5：独立 Component Registry、主题令牌、结构化 Component/Section 编辑（当前可视化装修覆盖镜像文本块、SEO、图片槽位与品牌套装）、完整无障碍验收与 Preview/QA/Production 共享发布渲染。
- P6：功能/视觉/无障碍/安全/SEO 自动化质量门禁、不可变 Release、Deploy/Rollback。
- P7：Solution Pack 与第二种 Experience。

## 四、记录规则

- “未实现”只表示代码中不存在；“未验收”表示缺少充分可重复证据，不得用“基本完成”替代。
- 浏览器交互验收必须通过真实浏览器执行；API 或 DOM 单测不能替代。
- 新提交必须重新执行受影响门禁；旧提交的绿色结果不能复用。
- 已失去时效的交接、日志和分支流水账不保留在本台账中。
