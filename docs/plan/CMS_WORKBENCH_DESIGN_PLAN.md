# CMS 单一工作台与品牌资产套装设计方案

状态：P1 单一工作台 + P2 资产槽位/品牌套装 + 素材库已于 2026-12-28 实施并通过自动化与浏览器验收；P3 内容类型与条目 CRUD、集合区块留待下一阶段。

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
- **非目标（P3）**：内容类型/条目 CRUD（新闻、产品等实体）、集合区块、路由绑定。这些实体不写死进可视化装修，下一阶段独立建模。

## 三、设计决策

| 决策点 | 结论 | 理由 |
|---|---|---|
| 入口 | 只保留一个 `module.PageMeta`：`/sitecreator/cms`，标题“站点装修”；旧路径注册 HTTP 302 跳转 | 菜单只有一个入口，避免两套页面与重复状态机；旧书签仍可用 |
| 前端结构 | `cms/core.js` 共享状态与保存编排；`cms/views/{pages,brand,assets,settings}.js` 四个域视图；`cms/index.js` 只做壳与分发 | 草稿、脏状态、保存、冲突、语言列表、站点切换只有一份实现 |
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
2. 单一工作台四域标签可用；页面装修内三种编辑方式共用同一份草稿与保存按钮；切换页面仍有未保存确认。
3. 在“品牌与全局”把 `brand:logo` 换成上传的新 PNG 后，64 页 192 个 Logo 引用（含移动 Logo）全部指向新素材；`brand:favicon` 替换全部 64 页 icon 链接；恢复后回到原始 SVG。
4. 在可视化预览点击图片可识别槽位并从右侧替换/恢复；公开站点与预览同步；`dist/` 静态导出同步。
5. 素材库可上传 PNG/JPEG/WebP/GIF、拒绝 SVG/超限文件；重复上传去重；被引用素材删除返回 409；删除未引用素材成功。
6. 原有文本块/翻译/SEO/全局文案/版本历史/409 冲突行为不回归。
