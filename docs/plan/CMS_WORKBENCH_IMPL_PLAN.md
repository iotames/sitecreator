# CMS 单一工作台与品牌资产套装实施计划

状态：S1–S4 已实施并通过自动化与浏览器验收（2026-12-28）。受设计文档指导，冲突时设计文档优先；执行状态汇入 `docs/plan/TODO.md`。

## 一、实施切片

| 切片 | 内容 | 验证 |
|---|---|---|
| S1 渲染层槽位 | `lib/rendering`：`SiteContent.AssetSlots`、槽位扫描、镜像渲染重写 `<img>`/`srcset`/`icon`/内联 `url()`、预览模式 `data-cms-slot` 标注 | `go test ./lib/rendering`（槽位扫描、替换、品牌聚合、预览标注） |
| S2 存储与 API | `sc_cms_asset` 表、`cmsstore` 资产 CRUD 与槽位 RMW、`apps/cms` 上传/列表/删除/槽位绑定/跳转路由 | `go test ./internal/cmsstore ./apps/cms`（上传校验、去重、删除防护、槽位绑定、跳转） |
| S3 单一工作台前端 | `cms/core.js`、`cms/views/{pages,brand,assets,settings}.js`、`cms/index.js`、CSS、`webui/pages.js`、`module.go` 单页 | `node --check`、Playwright 浏览器验收 |
| S4 文档与验收 | `docs/API.md`、`docs/DATA_MODEL.md`、`docs/STATUS.md`、`docs/plan/FEATURE_ACCEPTANCE.md`、`docs/plan/TODO.md`、README | 文档与代码一致；完整 `make ci` |

## 二、红线摘录

- 前端仅原生 HTML/CSS/ESM，不引入 npm/构建。
- 依赖单向：`lib/rendering` 不依赖 `apps/`；`internal/cmsstore` 不打开数据库连接。
- 写接口必须鉴权、同源校验并写审计；上传文件按 MIME 白名单与大小上限校验；路径限定在 `siteDir/static/uploads`。
- 镜像文本块、翻译、SEO、版本历史、快照导出行为不得回归。

## 三、风险与回退

- 站点文档新增 `asset_slots` 为可选字段，旧快照与旧库直接兼容；回退只需撤回前端入口与渲染替换逻辑。
- `srcset` 重写会移除 `sizes`/`srcset`：仅对绑定槽位的图片生效，未绑定图片输出与原模板完全一致（测试覆盖）。
- 上传写入失败不影响数据库记录的前提是“先写文件后写库”；文件写失败直接返回错误，不产生记录。
