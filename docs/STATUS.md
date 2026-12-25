# SiteCreator 当前项目状态

**状态日期**：2026-12-24
**当前基线**：`main` 已包含 P0/P1 基础、P2 采集/分析/站点实例与 Jianye 本地 CMS 闭环（镜像模板 + 文本块编辑，本地改动尚未提交）；远程 CI 只对已推送提交有效。

## 一、总体结论

本地 Jianye 仿站与 EasyAdmin CMS 已打通：参考站点镜像采集、页面/站点内容管理、版本历史与恢复、公开站点动态渲染和 `dist/` 静态预览同步均已可用。运行入口为后台 `http://127.0.0.1:19527/`（CMS 页面 `/sitecreator/cms`）和公开仿站 `http://127.0.0.1:19528/`。

当前 Jianye 运行实例包含 64 条路由（34 个产品、13 个分类、2 个博客索引、5 篇文章、8 个指南/内容页、1 个作者页和首页），仅启用 `en-US` 与 `zh-CN` 双语；源站默认语言为 `en-US`，可在 CMS 站点设置中切换默认语言，公开站点根路径随默认语言变化，另一语言可通过 `/zh` 或 `/en` 访问。

仿站采用“镜像模板 + 文本块”方案：`tools/mirror/build.py` 用无头 Edge 经本机 `7897` 代理渲染源站，把每个路由的 DOM、CSS、图片和字体下载到本地（`static/source/**`），剥离源站脚本、内联事件处理器与第三方组件（翻译、Chaty 等），把可见文本替换为 `@@CMS:<key>@@` 占位标记并登记为文本块（页面 3439 条 + 页头/页脚全局 45 条，中文默认值先填英文）。运行时不会执行任何参考站点 JavaScript，交互由自带的 `static/js/mirror.js` 提供。

该闭环不代表平台全部完成。P1 生产治理、P4 完整内容与素材治理、P5 组件体系与完整编辑能力、P6 发布回滚及 P7 Solution Pack 仍在后续阶段。

## 二、当前可用能力

- **镜像采集**：`tools/mirror/build.py` 生成 `templates/mirror/*.html`（64 个）、`static/source/**`（1006 个静态文件，约 241 MB）、`content/pages.json`（含 `mirror.text_blocks`）、`content/site.json`（含 `mirror_blocks`）与含 `mirror_templates` 的 `runtime-manifest.json`；排除 WooCommerce 系统页、portfolio 占位页等，源站脚本全部移除。
- **采集与分析（P2 基线）**：`lib/capture`、`lib/analysis` 和对应 CLI 子命令支持 HTTP/无头浏览器采集、显式代理（源站可用本机 `7897` 代理）、结构化分析和 Blueprint 输出；带页面上限的 Jianye 基线采集为 20 页、72 个区块，`generate` 仍可用于生成结构化站点实例。
- **运行时**：`lib/rendering` 同时支持 Go 模板渲染与镜像模板渲染（按语言替换文本块、缺失翻译回退默认语言、切换 `html lang`、本地化站内链接、注入语言切换器），提供站点实例生成、内容导入/导出、原子写回与静态预览；公开运行时按数据库版本和模板文件签名刷新渲染器。
- **CMS 存储**：`internal/cmsstore` 使用 SQLite 表 `sc_cms_site`、`sc_cms_page`、`sc_cms_site_revision`、`sc_cms_page_revision`，支持初始灌入、乐观并发版本更新、页面历史查询和恢复。
- **CMS API**：`apps/cms` 提供站点/页面读取与更新、页面历史与恢复接口，复用 EasyAdmin 会话和权限，写操作校验 `X-Requested-With: fetch` 与同源 `Origin`/`Referer`。
- **WebUI**：`apps/webui` 在 EasyAdmin 中注册“SiteCreator / 站点内容管理”，支持 64 页搜索与切换、镜像文案逐条编辑（英文 + 中文翻译，可按原文/当前值/key 搜索）、页头/页脚全局文案编辑、完整 JSON 编辑、版本恢复，以及站点名称、默认语言、启用语言和导航设置；结构化区块编辑保留给非镜像页面。
- **公开站点同步**：保存后先提交数据库，再将内容原子写回站点实例并重建 `dist/`；公开站点直接读取最新数据库内容，无需重启服务。

## 三、本轮验证

- `make ci`（Git Bash，`CGO_ENABLED=1`）：`fmt-check`、`tidy-check`、`mod-verify`、`vet`、`test`、`race`、`build`、`diff-check` 全部通过。
- 聚焦测试：`go test ./internal/cmsstore ./apps/cms` 与 `lib/rendering` 的 `go test ./...` 通过；新增 `TestMirrorRenderReplacesTextAndLocalizesLinks`、`TestMirrorRenderEscapesText`、`TestMirrorPageTextBlocksAndGlobalBlocksPersist`、`TestCMSModuleMirrorTextEditFlow`，`cmsstore` 仍校验页面翻译语言与长度。
- `node --check apps/webui/assets/pages/sitecreator/cms/index.js` 通过，`git diff --check` 无问题。
- 全量镜像重建：`python tools/mirror/build.py` 产出 64 页 / 64 个镜像模板 / 3439 条页面文本块 / 45 条全局文本块 / 1006 个静态文件；4 个失败资源是源站 404 的 WooCommerce 字体和无效 `255, 255, 255` URL，已用空 data URI 兜底。源站未声明 favicon，模板显式写入空图标声明避免浏览器自动请求 `/favicon.ico` 造成 404。
- 公开站点：64 条路由 × 中英双语共 128 个页面全部 200，输出无 `@@CMS:` 残留；945 个静态资源引用、384 个站内链接全部 200。
- 真实浏览器（Edge/Playwright）：10 个关键页面 × 桌面 1440 与移动 390 视口，强制加载图片后 0 破图、0 控制台错误、0 失败请求，390px 无横向溢出。
- 后台 CMS：登录进入 `/sitecreator/cms` 加载 64 页，首页显示 96 条可编辑文案；API 与真实界面改文案并保存后 `/`、`/zh` 即时生效（`preview_updated=true`），恢复历史版本 v1 后原文还原；无控制台错误。
- 本地排障记录：此前灌库后 `mirror` 字段丢失的根因是运行了旧构建的 `bin/sitecreator.exe`（结构体无 `mirror` 字段），Seed 丢字段后又把数据库内容回写 `pages.json` 覆盖了镜像文本块；现已用最新源码重建二进制、清空 `sc_cms_*` 表重新灌入。`bin/`、`data/`、`tmp/` 都是 gitignore 的本地产物。

## 四、未完成事项

- **P1 生产治理**：真实 Project/Resource Permission Policy Adapter、一次性 Approval Verifier、真实 Provider/Executor、认证后的项目级 Run Submit 入口、MCP Adapter 和更完整的任务故障恢复。
- **P4 内容与素材**：通用 Content Type/Entry、素材权利与来源状态、关系字段、本地化与 Editorial 工作流、Jianye Catalog/Inquiry 领域模型。
- **P5 Runtime/Authoring**：独立 Component Registry、完整页面组合与主题令牌编辑、响应式预览；当前 WebUI 已覆盖常用区块字段和高级 JSON，但不是完整可视化编辑器。
- **P6 质量与发布**：功能/视觉/无障碍/安全/SEO 自动化门禁、不可变 Release、Build、Deploy 和 Rollback。
- **P7 Solution Pack**：Pack Registry、Jianye B2B Pack、第二种 Experience 与 Pack Upgrade。

## 五、运行与接手入口

- `README.md`：本地启动、采集/生成和验证命令。
- `docs/API.md`：CMS API 与权限约束。
- `docs/DATA_MODEL.md`：`sc_cms_*` 表结构和版本语义。
- `docs/plan/TODO.md`：下一实施顺序。
- `docs/plan/FEATURE_ACCEPTANCE.md`：当前验收事实与未覆盖边界。
- `docs/plan/README.md`、`docs/plan/REVIEW.md`：计划与审查规则。
- `tools/mirror/README.md`：镜像采集脚本的依赖、用法与处理规则。

## 六、需要人类确认

- Jianye 产品单位、测量依据、MOQ、寄样规则、声明与证书。
- 照片、Logo、文章和证书素材的复用权利。
- Production 发布、DNS/域名变更、凭证披露和破坏性操作需明确授权。
