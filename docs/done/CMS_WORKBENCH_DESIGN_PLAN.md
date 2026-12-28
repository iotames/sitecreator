状态：已归档（2026-12-28；现行实现见 docs/done/SITE_TEMPLATE_LAYER_DESIGN_PLAN.md 与 docs/STATUS.md）

# CMS 单一工作台与品牌资产套装设计方案

状态：P1 单一工作台 + P2 资产槽位/品牌套装 + 素材库 + P3 结构化内容管理与集合区块（产品/产品分类/文章的独立 CRUD、内容管理域、统一素材选择器、列表页动态收录）已于 2026-12-28 实施并通过自动化与浏览器验收。

## 一、现状与问题（证据）

1. 入口重复：`apps/cms/module.go` 注册了两个页面（`/sitecreator/cms` 表单编辑、`/sitecreator/cms/visual` 可视化装修），前端两份实现（`cms/index.js` 924 行、`cms/visual/index.js` 1213 行）各自维护页面列表、草稿、脏状态、保存编排与 409 冲突处理。
2. 图片不可改：可视化装修只处理文本块与 SEO；镜像模板中 64 页共 804 个 `<img>`、300 个不同 `src`，另有 `srcset`、`link rel="icon"` 与内联 `background-image:url()`，后台没有任何入口可以替换。
3. 品牌图片分散：64 页的站点 Logo 由两个源文件表达（桌面 `cc0843…svg` 128 处、移动 `53b59e…svg` 64 处），各自散落在模板中；改一处必须全站生效，否则会出现“换了 Logo 还有旧 Logo”。
4. 重复文案：`content/pages.json` 3439 条页面文本块中有 220 段相同原文在 2 页以上重复保存（导航词、分类名 64 份），需要未来的共享实体承接；本轮先把“全局项”收敛到“品牌与全局”域。
5. 素材没有归属：站点静态目录 `static/source/**` 是采集产物，后台无法上传、替换、回滚，也无法知道某张图被多少页面引用。

## 二、目标与范围

- **P1 单一工作台**：`/sitecreator/cms` 成为唯一入口，顶部域标签切换：页面装修 / 品牌与全局 / 素材库 / 站点设置；页面装修内部在“可视化 / 表单 / JSON”三种编辑方式间切换。旧地址 `/sitecreator/cms/visual` 302 跳转到新工作台的页面装修域，菜单只保留一项。
- **P2 资产槽位与品牌套装**：
  - 以模板中的图片引用为“槽位”（slot），槽位绑定素材后，公开站点、预览与静态导出统一生效；一次绑定全部引用该槽位的页面同时变化。
  - 品牌套装聚合两类品牌槽位：`brand:logo`（覆盖全部 Logo 图片槽位，桌面 + 移动）与 `brand:favicon`（覆盖 `<link rel="icon">`）。
  - 素材库支持上传（PNG/JPEG/WebP/GIF，≤ 8 MB）、去重（SHA-256 内容寻址）、按引用防护删除、查看引用页面数。
  - 可视化预览中点击图片即可识别槽位，在右侧面板替换或恢复原图。
- **P3 范围（已增量交付，见第六、七节）**：产品 / 产品分类 / 文章的独立 CRUD 与“内容管理”域，以及把列表页绑定到集合的集合区块（列表页动态收录）；仍为非目标的是通用 Content Type 注册。

## 三、设计决策

| 决策点 | 结论 | 理由 |
|---|---|---|
| 入口 | 只保留一个 `module.PageMeta`：`/sitecreator/cms`，标题“站点装修”；旧路径注册 HTTP 302 跳转 | 菜单只有一个入口，避免两套页面与重复状态机；旧书签仍可用 |
| 前端结构 | `cms/core.js` 共享状态与保存编排；`cms/views/{pages,content,brand,assets,settings}.js` 五个域视图；`cms/index.js` 只做壳与分发 | 草稿、脏状态、保存、冲突、语言列表、站点切换只有一份实现 |
| 槽位 key | 普通图片槽位 key = 模板里的原始图片路径（如 `/static/source/cc/cc0843ccc589ee03.svg`）；品牌聚合 key 为 `brand:logo`、`brand:favicon` | 模板字符串可直接匹配，无需改模板；品牌聚合让多个 Logo 文件一次替换 |
| 槽位绑定存储 | 站点文档新增 `asset_slots: { <slot key>: <素材 URL> }`（`SiteContent.AssetSlots`） | 复用站点版本/修订/快照导出/静态导出链路，无额外关联表；绑定与站点设置同源 |
| 替换语义 | 渲染镜像页时重写命中的 `<img>` 标签：`src` 指向新素材并移除 `srcset`/`sizes`（避免旧候选图继续生效）；内联 `url(key)` 同步替换；`brand:favicon` 重写 icon 链接的 `href` | 仅替换 URL 字符串无法覆盖 `srcset` 候选；品牌槽位优先于单独槽位（单独槽位命中时以单独槽位为准） |
| 素材存储 | 上传文件写入 `<siteDir>/static/uploads/<sha256>.<ext>`，内容寻址；元数据写 `sc_cms_asset` 表 | 公开站点与预览代理已服务 `static/`，静态导出自动复制；内容寻址天然去重与缓存安全 |
| 上传安全 | 限 8 MB；`http.DetectContentType` 嗅探仅允许 `image/png|jpeg|webp|gif`；不接受 SVG 上传；文件名去路径后仅作展示 | SVG 可携带脚本；栅格图 + `nosniff` 边界清晰。模板中既有 SVG 槽位仍可作为源图被替换 |
| 删除防护 | 仍被 `asset_slots` 引用的素材拒绝删除（409，返回引用槽位） | 避免线上页面突然破图 |
| 并发 | 槽位绑定走站点文档的乐观锁：服务端读取当前站点版本 → 写入 `asset_slots` → 递增版本并追加修订；响应返回新站点记录，前端同步 `siteVersion` 与 `asset_slots` | 页面/全局文案继续各自乐观锁，槽位立即生效，不需要“保存”按钮 |

## 四、数据结构（持久化）

### 4.1 站点文档新增字段

`SiteContent`（`lib/rendering/types.go`，存于 `sc_cms_site.document_json`）新增：

| 字段 | 类型 | 约束 |
|---|---|---|
| `asset_slots` | `map[string]string`，JSON 省略空值 | 最多 2000 项；key 为 `/static/` 开头路径或 `brand:` 前缀；value 只允许 `/static/` 开头路径（同源静态资源） |

数据流转：后台“品牌与全局 / 页面装修图片面板”写入 → `sc_cms_site` 新版本 + `sc_cms_site_revision` 追加 → `rendererFor` 签名含站点版本自动重编译 → 公开站点、预览、`ExportContent`/`RenderStatic` 同步。

### 4.2 新表 `sc_cms_asset`

```sql
CREATE TABLE IF NOT EXISTS sc_cms_asset (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_key TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    filename TEXT NOT NULL,
    mime TEXT NOT NULL,
    size INTEGER NOT NULL CHECK (size > 0),
    width INTEGER NOT NULL DEFAULT 0,
    height INTEGER NOT NULL DEFAULT 0,
    url TEXT NOT NULL,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL DEFAULT '',
    UNIQUE (project_key, sha256)
);
CREATE INDEX IF NOT EXISTS idx_sc_cms_asset_project
ON sc_cms_asset (project_key, created_at DESC);
```

关系：`sc_cms_asset` 不设外键到站点文档（绑定在 JSON 中，以 URL 关联）；删除素材前由应用服务检查 `asset_slots` 是否引用其 `url`。

### 4.3 API 契约（新增）

| Method | Path | 说明 |
|---|---|---|
| GET | `/api/sitecreator/cms/asset-slots?project=` | 模板扫描 + 站点绑定合并后的槽位清单（含品牌槽位），字段：`key`、`kind`（logo/favicon/image/background）、`label`、`uses`、`page_count`、`pages[]`、`current_url`、`asset` |
| PUT | `/api/sitecreator/cms/asset-slots?project=` | 请求体 `{ "slot_key": "...", "asset_id": <id 或 0> }`；`asset_id=0` 恢复原始图片；返回 `{ item(站点记录), slots }` |
| GET | `/api/sitecreator/cms/assets?project=` | 素材列表（含被引用次数 `slot_count`） |
| POST | `/api/sitecreator/cms/assets?project=` | `multipart/form-data` 字段 `file`；返回素材记录（同内容重复上传复用到已有记录） |
| DELETE | `/api/sitecreator/cms/assets/{id}?project=` | 删除未被引用的素材与文件；被引用时 409 |

所有写接口沿用 `sitecreator.cms.write` 权限、`X-Requested-With: fetch` 与同源校验，并写入审计 `sitecreator.cms.asset.*` / `sitecreator.cms.slot.update`。

## 五、验收标准

1. 菜单只有“站点装修”一项；`/sitecreator/cms/visual` 302 到 `/sitecreator/cms?tab=pages&view=visual`。
2. 单一工作台五域标签可用；页面装修内三种编辑方式共用同一份草稿与保存按钮；切换页面仍有未保存确认。
3. 在“品牌与全局”把 `brand:logo` 换成上传的新 PNG 后，64 页 192 个 Logo 引用（含移动 Logo）全部指向新素材；`brand:favicon` 替换全部 64 页 icon 链接；恢复后回到原始 SVG。
4. 在可视化预览点击图片可识别槽位并从右侧替换/恢复；公开站点与预览同步；`dist/` 静态导出同步。
5. 素材库可上传 PNG/JPEG/WebP/GIF、拒绝 SVG/超限文件；重复上传去重；被引用素材删除返回 409；删除未引用素材成功。
6. 原有文本块/翻译/SEO/全局文案/版本历史/409 冲突行为不回归。

## 六、P3 结构化内容管理（本次增量设计）

### 6.1 问题与边界

1. 新闻、产品、产品分类是结构化实体：用户需要按集合浏览、搜索、编辑常用字段、新建与删除，不应在“页面装修”的 3439 条文本块里翻找。
2. 但这些条目的正文、排版、图片、翻译仍然是页面文档的一部分，若为 CRUD 再建一套内容表与渲染链路，会出现“页面装修改一次、内容管理改一次”的双事实源与漂移——这正是上一轮被批评的重复设计。
3. 结论：**条目即页面**（`sc_cms_page` 同一行记录）。内容管理只是按集合聚合页面记录，并提供结构化字段视图；不新建条目表、不复制文本块、不另起保存链路。

### 6.2 决策表

| 决策 | 选择 | 理由 |
|---|---|---|
| 集合划分 | 按路由前缀：`/product/*` → 产品；`/product-category/*` → 产品分类；`/blog/*` 或博客索引模板解析出的文章路由 → 文章；其余 → 单页 | 零迁移、零额外字段，现有 64 页自动归位（34/13/6/11） |
| 结构化字段 | 从 `mirror.text_blocks` 提取：标题、摘要/SEO 描述、产品 `TH`/`TD` 成对字段（名称、Composition、Weight、Width 等），保存时按白名单 key 回写同一文本块并同步旧值相同的翻译 | 字段来自页面事实源，页面装修与内容管理天然一致；不引入任意 Schema |
| 保存入口 | 共用 `cms/core.js` 的 `saveAll()`、脏状态与 409 乐观锁；`PUT /content/entry` 复用 `UpdatePage` | 单一保存编排，避免两套状态机 |
| 新建条目 | 从同集合已有页面克隆模板与文本块、重写 key 前缀（`p:<route-slug>:<hash>`）、写入 `templates/mirror/<slug>.html` 与 `runtime-manifest.json`，失败回滚 | 新条目立即拥有与既有页面一致的版式与公开 URL；不改动列表页模板 |
| 删除条目 | 允许删除产品/产品分类/文章条目（含原始镜像条目），同步删除页面记录、清单路由与对应模板；`pages` 集合与站点导航引用的条目禁止删除并返回原因 | 满足 CRUD；单页承载站点固定结构、导航引用删除会造成坏链，二者保护 |
| 列表页收录 | 集合区块：页面文档 `mirror.collection_blocks[]` 声明 `{key, collection, limit, title}`，模板以 `<!--CMS:collection:start:<key>-->…<!--CMS:collection:end:<key>-->` 包裹原有静态卡片作为回退；渲染时按集合归属生成卡片 | 列表卡片是静态 HTML 不是文本块，动态收录需要集合查询渲染；标记 + 回退内容让未绑定/取消绑定后页面恢复原样，且不改写整页 HTML |
| 导航交互 | 页面装修顶部“结构化内容：<集合> →”跳到内容管理并定位当前条目（先检查脏状态）；内容管理顶部“在页面装修中编辑排版与正文 / 预览页面 / 打开公开页 / 删除条目”；`tab`/`collection`/`entry`/`route` 支持深链还原 | 单一工作台内双向可达，用户不必记 URL |
| 素材选择器 | 页面装修、品牌与全局共用 `openAssetPicker`：服务端 `q`/`usage`/`sort`/`page_size`，24 条分页 + 加载更多、方向键 + Enter、当前素材高亮、弹窗内上传自动入素材库并选中 | 数百上千素材时避免前端全量渲染与滚动查找 |
| SQLite 并发 | 组合根统一 `journal_mode=WAL`、`synchronous=NORMAL`、单连接池、`busy_timeout=5000` | 素材上传与素材列表并发读写触发 `SQLITE_BUSY` 的根因是默认回滚日志模式；从连接层一次解决，不靠业务重试 |

### 6.3 数据结构与 API

- 新增表 `sc_cms_created_page(project_key, route, created_at, created_by)`：仅标记“内容管理新建”的条目，页面本体仍在 `sc_cms_page`（详见 `docs/DATA_MODEL.md`）。
- 新增接口：`GET /content/collections`、`GET /content/entries`、`POST /content/entries`、`GET /content/entry`、`PUT /content/entry`、`DELETE /content/entry`；`GET /assets` 增加服务端查询参数（详见 `docs/API.md`）。

### 6.4 P3 验收标准

1. 工作台出现“内容管理”标签，四个集合计数与站点实际一致；条目可按集合与关键词检索。
2. 内容管理修改产品结构化字段保存后，公开站立即生效，页面装修读取到同一份记录；页面装修表单修改同一文本块后，内容管理显示同一新值。
3. 新建产品/产品分类/文章条目可公开访问，删除后公开站 404；重复 slug 返回 422；原始产品条目可删除，单页与导航引用条目返回 422 并给出原因。
4. 内容管理 ↔ 页面装修双向跳转并在 URL 中保留 `collection`/`entry`/`route`；带参数深链刷新后还原到对应条目或页面。
5. 素材选择器在数百素材规模下通过服务端搜索/筛选/排序/分页定位；键盘可选择；当前素材高亮；选择器内上传的图片进入素材库并自动选中；已引用素材不可删除。
6. 素材上传与素材列表并发请求不出现 `SQLITE_BUSY`；相关路径有自动化并发测试。

## 七、集合区块（P3.5，列表页动态收录）

1. **数据**：`PageContent.mirror.collection_blocks[]`（`lib/rendering/types.go` 的 `CollectionBlock`）字段为 `key`（模板内唯一）、`collection`（`products` / `product-categories` / `articles`）、`limit`（默认 12，0 表示不限制，最大 48）、`title`（可选区块标题）。不新增表，随页面文档走 `sc_cms_page` 版本、修订与快照。
2. **模板标记**：`<!--CMS:collection:start:<key>-->` 原静态卡片 `<!--CMS:collection:end:<key>-->`。未绑定或取消绑定时只移除标记、保留静态内容；已绑定时用集合条目卡片替换标记之间内容，集合为空时显示“暂无内容”提示，避免残留指向已删除条目的死链。
3. **条目归属**：渲染前由 `apps/cms` 用与内容管理相同的 `collectionKeyForRoute` 为页面标注 `collection`（运行时字段，不落库）；`lib/rendering` 只按 `PageContent.Collection` 过滤，不感知业务前缀。
4. **渲染**：`lib/rendering/collection_block.go` 生成无反义的 `site-collection-*` 卡片（标题、摘要、首个非 SVG 内容图、详情链接），按 `Limit` 截断；区块容器带 `grid-column:1/-1` 以适配宿主列表的 CSS Grid，并注入一段自包含样式，不改站点样式表。公开站、Staging 预览与 `dist/` 静态导出共用同一渲染路径（`renderMirrorRoute`）。
5. **绑定入口**：页面装修 → 表单 →「集合区块（动态列表）」。`POST /content/collection-blocks/bind` 由后端在模板中自动识别“直接子元素是条目卡片”的列表容器（以直接卡片数为主要依据，避免误选包住侧边栏的整块布局），在原始 HTML 字节区间插入标记，不整页重序列化；`DELETE /content/collection-blocks` 取消绑定并移除标记。已绑定区块可逐条调整显示条数（随页面保存生效）或一键跳转对应集合的内容管理。
6. **与内容管理的关系**：新建/删除条目（`POST/DELETE /content/entries|entry`）后页面列表与渲染签名变化，已绑定的列表页立即增删卡片；未绑定集合区块的页面仍是静态卡片，由页面装修手工维护，界面文案会引导用户一键绑定。
7. **验收**：新建 `POST /content/entries` 后绑定页面公开 HTML 出现新卡片，删除后消失；取消绑定后模板恢复静态内容且不再带标记；`go test ./lib/rendering ./apps/cms` 覆盖渲染、空集合、限条、本地化与绑定/解绑全链路。
