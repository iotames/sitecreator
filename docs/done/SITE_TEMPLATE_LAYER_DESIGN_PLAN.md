# 站点模板层与数据管理分层设计

状态：已验收（2026-12-28）

## 一、目的（Objective）

让商品详情、产品分类、文章等集合页拥有真正的“模板层”：删除或停用模板中的一个区块，该集合下所有页面立即生效；模板共享文案修改一次即可覆盖所有跟随模板的页面，同时保留单页内容覆盖能力。装修工作台从“逐页修补”升级为“全局层 → 模板层 → 单页层 → 结构化内容层”的分层管理。

## 二、目标（Goals）

1. 任一集合页（如商品详情）在页面装修顶部显示模板归属、共用页数与结构化内容入口。
2. 模板区块可停用、恢复并明确显示影响页面数；停用只改模板层配置，不破坏模板文件，可逆、可审计。
3. 模板共享文案按原文摘要跨页聚合；未覆盖的页面跟随模板，单页修改自动成为本页覆盖，恢复原文后重新跟随模板。
4. 公开站、可视化预览、静态导出共用同一渲染器，模板层变更全部同步生效。
5. 不新增前端构建链，不引入第二份内容事实源，不改变结构化内容 CRUD 的独立管理路径。

## 三、策略（Strategies）

| 层 | 管理对象 | 作用范围 | 入口 | 存储 |
|---|---|---|---|---|
| 全局层 | 页头页脚、品牌 Logo/Favicon、全局文案、主题 | 全站 | 品牌与全局 / 页面装修全站文案 | `SiteContent.MirrorBlocks`、`AssetSlots` |
| 模板层（新增） | 集合页共享区块停用/恢复、共享文案 | 该集合全部成员页 | 页面装修 → 模板面板 | `SiteContent.TemplateGroups` |
| 单页层 | 单条目标题、SEO、单页文案覆盖、图片槽位 | 单个页面 | 页面装修 | `sc_cms_page`、页面文档 |
| 数据管理层 | 产品、分类、文章的标题、摘要与规格字段增删改查 | 单条目 + 列表收录 | 数据管理（`/sitecreator/data`，与站点装修并列） | `sc_cms_page`（同一事实源） |

### 关键决策

| 决策点 | 结论 | 理由 |
|---|---|---|
| 模板组划分 | 按集合 `products` / `product-categories` / `articles` 分组，至少 2 个成员页才在装修器显示模板面板 | 与现有 `collectionKeyForRoute` 和内容管理一致；单页与首页不走模板组 |
| 区块识别 | 扫描成员模板的 Elementor 锚点 `elementor-element-<id>` / `data-id="<id>"`；跨模板出现 ≥2 次的锚点进入共享区块清单；仅含标题且后接手风琴容器的相邻结构合并为一个 FAQ 区块 | 现有镜像模板来自 Elementor，锚点稳定且跨 34 个商品页复用；不改模板源码即可识别 |
| 区块停用/恢复 | 模板组只持久化被停用区块的 `key` 与锚点；渲染时按原始 HTML 字节区间移除锚点元素，恢复即删除配置 | 可逆、失败不影响模板文件、无需 34 次写盘；与集合区块的字节区间标记思路一致 |
| 区块排序 | 本轮不提供模板区块拖拽排序；模板顺序仍由模板源文件决定 | 跨页嵌套结构差异大，未验证的排序会制造错位风险；优先保证停用/恢复可靠 |
| 共享文案键 | 页面文本块 key 末段 10 位摘要（`p:<slug>:<digest>` 的 `<digest>`），同摘要且在 ≥2 个成员页出现的文案进入模板共享列表 | 与采集工具 `sha1(normalized)[:10]` 一致；无需迁移 3439 条文本块 |
| 文案优先级 | 单页覆盖（值不同于原文或存在非默认翻译）＞ 模板共享值 ＞ 页面原文 | 保证内容管理修改单条产品后只影响该产品；未改动的重复文案一次修改全局生效 |
| 持久化 | 复用 `SiteContent.TemplateGroups`，随 `sc_cms_site` 的版本、修订与快照导出；不新增表 | 站点级配置天然同源，零迁移，自动获得乐观锁和静态导出 |
| 独立数据入口 | 产品/分类/文章在并列菜单“数据管理”（`/sitecreator/data`）增删改查，列表带缩略图、搜索与正式分页；站点装修只维护视图模板与文案 | 数据层与视图层分离，避免结构化字段写死进装修器 |
| 商品详情模板 | 所有商品共用同一套商品详情模板（当前 34 页共用 34 个可停用区块、108 条共享文案）；商品名称/规格等数据字段不进入模板共享文案 | 参考 Shopify：商品数据独立维护，模板一次修改全部商品生效 |

## 四、数据与 API 契约

### 4.1 `TemplateGroup`

`lib/rendering/types.go` 的 `SiteContent` 新增 `template_groups[]`：

```json
{
  "collection": "products",
  "blocks": [
    { "key": "ed36eab+128f656", "anchors": ["ed36eab", "128f656"], "disabled": true }
  ],
  "text_blocks": [
    { "key": "71bf01d538", "label": "A · Request a Free Swatch", "original": "Request a Free Swatch", "value": "Get a Free Swatch", "translations": { "zh-CN": "免费领取色卡" } }
  ]
}
```

- `collection`：`products`、`product-categories`、`articles`。
- `blocks[].key`：共享区块标识；`anchors`：1–16 个 Elementor 十六进制锚点；只保存停用项。
- `text_blocks[].key`：10 位原文摘要；只保存模板级自定义文案。
- 校验：集合唯一且合法；区块 key 唯一、锚点格式合法；文本块沿用现有长度与语言校验；上限 200 个停用区块/组、5000 条共享文案/组。

### 4.2 API

- `GET /api/sitecreator/cms/template-groups?project=`：返回所有可管理模板组，含实时扫描得到的 `blocks[]`（label、kind、depth、parent_key、anchors、page_count、member_count、disabled）与 `text_blocks[]`（key、label、original、value、translations、page_count、override_count、customized）。
- `PUT /api/sitecreator/cms/template-group?project=`：请求体 `{ base_version, collection, disabled_blocks: [key...], text_blocks: [{key, value, translations}] }`。后端以实时扫描结果校验 key，重建该集合的模板组配置并写入站点文档；空配置自动移除该组。
- 权限沿用 `PermissionRead` / `PermissionWrite` 与同源校验；写入走站点乐观锁，冲突返回 409；审计事件 `sitecreator.cms.template.update`；成功后刷新预览与 `dist/`。

## 五、渲染与前端交互

1. 渲染器按 `page.Collection` 找到模板组：先移除全部 `disabled` 区块锚点的原始字节区间，再解析文本块；文本块未覆盖时套用模板共享值，最后执行现有图片槽位、本地化与集合区块流程。
2. 渲染器缓存签名包含站点版本，模板层保存后缓存自动失效；预览与公开站共用 `rendererFor`。
3. 页面装修右侧新增“<集合名>模板 · N 页共用”面板：
   - 区块列表支持搜索、在预览中定位、停用/恢复；停用前显示“将影响 N 页”的确认；每项显示 `N 页` 与 `已停用`。
   - 共享文案列表支持搜索、编辑当前语言、保存为模板共享文案、恢复跟随原文；显示 `N 页共用 · M 页独立覆盖`。
   - 提供“管理 N 个<集合>条目 →”跳转独立数据管理页（`/sitecreator/data?project=&collection=`），并支持从数据条目跳回站点装修页面。
4. 选中页面文字时区分：全站通用、模板文案（跟随模板/本页已覆盖）、当前页面；直接修改跟随模板的文案会写为本页覆盖，并在提示中明确只影响本页；恢复原文即重新跟随模板。
5. 表单模式同样显示模板共享标记，并保留原有 SEO、图片槽位、集合区块、历史版本能力。

## 六、验收与边界

验收：

1. 商品详情页显示模板归属与 34 页共用关系；停用“FAQ / 推荐产品 / 联系区”等区块后，受影响商品详情模板全部移除该区块，其他集合页不受影响；恢复后全部恢复。
2. 修改模板共享文案后，未覆盖的商品页全部显示新文案；某商品单页修改同一文案后仅该页变化；恢复原值后重新跟随模板。
3. 公开站、预览、`dist/` 三者一致；写接口具备 401/403/409/422 边界与审计；`go test`、`make ci` 全绿。
4. 后台菜单“站点装修”与“数据管理”并列；数据管理产品列表含缩略图、搜索与分页（12 条/页，显示总条数与总页数）；修改数据条目仅影响当前商品；修改“产品名称”时页面标题前缀同步更新，字段不丢失。

已知边界：

- 模板区块管理依赖 Elementor 锚点，仅对具备稳定 `elementor-element-<id>` 的镜像集合模板生效；不存在锚点的非 Elementor 模板不会出现在区块清单中。
- 本切片不做区块拖拽排序、不做单页隐藏模板区块、不做通用 Content Type 注册。
- 结构化条目新增/删除由“数据管理”负责；模板层不复制其字段表单。

## 七、验收结论

2026-12-28 验收通过：

- 自动化：`go test ./internal/cmsstore ./apps/cms`、`lib/rendering` 独立测试通过；新增 `TestThumbnailForTemplateSkipsBrandSvgAndAppliesBinding`、`TestAggregateTemplateTextsExcludesEntryDataFields` 回归测试；`make ci` 全绿（CI 只对精确提交 SHA 有效）。
- 真实浏览器（隔离实例 `tmp/accept-data-layer-1`，端口 19537/19538，Edge/CDP）：登录后进入数据管理，产品共 34 条、12 条/页、共 3 页，12 张缩略图全部加载（`/static/` 经预览静态代理，无 404）；翻到第 2 页条目不重复；打开商品详情编辑规格字段保存后仅目标商品公开页出现新值，其他商品不受影响；修复“保存并发布”按钮脏状态刷新与“产品名称”修改后标题同步。
- 模板层（商品 2×2 Rib Knit 页面）：面板显示“商品详情模板 · 34 页共用”、34 个可停用区块、108 条共享文案；停用 FAQ 区块后公开页 FAQ 出现次数 2→1、恢复后 2→2；共享文案 Request a Free Swatch→Get a Free Swatch 后公开页同步变化，恢复后还原；浏览器 console error 0。
- 入口与结构：EasyAdmin 菜单并列注册“站点装修”（`/sitecreator/cms`）与“数据管理”（`/sitecreator/data`）；原工作台“内容管理”标签移除，页面装修“结构化内容 →”改为跳转数据管理深链，避免两套 CRUD 重复入口。
