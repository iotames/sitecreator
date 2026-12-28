# CMS 单一工作台与品牌资产套装实施计划

状态：S1–S4 与 P3 切片（S5–S9）已实施并通过自动化与浏览器验收（2026-12-28）。受设计文档指导，冲突时设计文档优先；执行状态汇入 `docs/plan/TODO.md`。

## 一、实施切片

| 切片 | 内容 | 验证 |
|---|---|---|
| S1 渲染层槽位 | `lib/rendering`：`SiteContent.AssetSlots`、槽位扫描、镜像渲染重写 `<img>`/`srcset`/`icon`/内联 `url()`、预览模式 `data-cms-slot` 标注 | `go test ./lib/rendering`（槽位扫描、替换、品牌聚合、预览标注） |
| S2 存储与 API | `sc_cms_asset` 表、`cmsstore` 资产 CRUD 与槽位 RMW、`apps/cms` 上传/列表/删除/槽位绑定/跳转路由 | `go test ./internal/cmsstore ./apps/cms`（上传校验、去重、删除防护、槽位绑定、跳转） |
| S3 单一工作台前端 | `cms/core.js`、`cms/views/{pages,brand,assets,settings}.js`、`cms/index.js`、CSS、`webui/pages.js`、`module.go` 单页 | `node --check`、Playwright 浏览器验收 |
| S4 文档与验收 | `docs/API.md`、`docs/DATA_MODEL.md`、`docs/STATUS.md`、`docs/plan/FEATURE_ACCEPTANCE.md`、`docs/plan/TODO.md`、README | 文档与代码一致；完整 `make ci` |
| S5 内容存储基础 | `sc_cms_created_page` 表、`cmsstore` `CreatePage`/`DeletePage`/`RecordCreatedPage`/`ListCreatedPages`/`ForgetCreatedPage`、`page_ops_test.go` | `go test ./internal/cmsstore`（新建、冲突、修订、删除、创建标记） |
| S6 内容管理 API | `apps/cms/entries.go`：集合归属、字段提取、列表/详情/更新（白名单 + 409）、新建（克隆模板/清单/回滚）、删除（单页与导航引用保护、共用模板不误删）；`GET /pages` 增加 `collection`；`GET /assets` 增加服务端查询 | `go test ./apps/cms`（`entries_test.go` 全链路 + 公开站同步 + 删除保护 + 素材查询） |
| S7 内容管理域与统一素材选择器 | `cms/views/content.js`、`cms/core.js`（`openAssetPicker` 重写 + `saveAll` 条目分支 + 深链 `urlIntent`）、`views/pages.js`（“结构化内容 →”跳转、表单输入脏标记修复）、`views/brand.js`、`views/assets.js`、`index.js`（五域标签）、CSS | `node --check`；Edge/Playwright 隔离实例两轮验收 |
| S8 并发与文档 | `cmd/sitecreator/sqlite_tune.go`（WAL + 单连接 + busy_timeout）与并发单测；README、STATUS、API、DATA_MODEL、TODO、FEATURE_ACCEPTANCE、本计划 | `go test ./cmd/sitecreator`；完整 `make ci` + `golangci-lint`；文档与代码一致 |
| S9 集合区块与动态列表 | `lib/rendering/collection_block.go`（标记、卡片渲染、空集合、样式注入）、`apps/cms/collection_blocks.go`（集合标注、列表区域识别与标记写入、绑定/解绑 API）、`views/pages.js`（表单“集合区块（动态列表）”面板、条数编辑、跳转内容管理）、`core.js`（`openContentCollection`） | `go test ./lib/rendering`（渲染/回退/空集合/本地化）、`go test ./apps/cms`（绑定→新建→公开收录→删除→解绑全链路）；`node --check`；Edge/Playwright 验收 |

## 二、红线摘录

- 前端仅原生 HTML/CSS/ESM，不引入 npm/构建。
- 依赖单向：`lib/rendering` 不依赖 `apps/`；`internal/cmsstore` 不打开数据库连接。
- 写接口必须鉴权、同源校验并写审计；上传文件按 MIME 白名单与大小上限校验；路径限定在 `siteDir/static/uploads`。
- 镜像文本块、翻译、SEO、版本历史、快照导出行为不得回归。

## 三、风险与回退

- 站点文档新增 `asset_slots` 为可选字段，旧快照与旧库直接兼容；回退只需撤回前端入口与渲染替换逻辑。
- `srcset` 重写会移除 `sizes`/`srcset`：仅对绑定槽位的图片生效，未绑定图片输出与原模板完全一致（测试覆盖）。
- 上传写入失败不影响数据库记录的前提是“先写文件后写库”；文件写失败直接返回错误，不产生记录。
