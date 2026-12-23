# SiteCreator 当前项目状态

**状态日期**：2026-12-24
**当前基线**：`main` 已包含 P0/P1 基础、P2 采集/分析/站点实例与 Jianye 本地 CMS 闭环；远程 CI 只对已推送提交有效。

## 一、总体结论

本地 Jianye 仿站与 EasyAdmin CMS 已打通：参考站点采集、结构分析、站点实例生成、页面/站点内容管理、版本历史与恢复、公开站点动态渲染和 `dist/` 静态预览同步均已可用。运行入口为后台 `http://127.0.0.1:19527/`（CMS 页面 `/sitecreator/cms`）和公开仿站 `http://127.0.0.1:19528/`。

当前 Jianye 运行实例包含 60 条路由（33 个产品、13 个分类、6 篇文章、6 个指南/内容页、首页、博客索引和联系页），仅启用 `en-US` 与 `zh-CN` 双语；源站默认语言为 `en-US`，可在 CMS 站点设置中切换默认语言，公开站点根路径随默认语言变化，另一语言可通过 `/zh` 或 `/en` 访问。

该闭环不代表平台全部完成。P1 生产治理、P4 完整内容与素材治理、P5 组件体系与完整编辑能力、P6 发布回滚及 P7 Solution Pack 仍在后续阶段。

## 二、当前可用能力

- **采集与分析**：`lib/capture`、`lib/analysis` 和对应 CLI 子命令支持 HTTP/无头浏览器采集、显式代理（源站可用本机 `7897` 代理）、结构化分析和 Blueprint 输出；带页面上限的 Jianye 基线采集为 20 页、72 个区块。
- **运行时**：`lib/rendering` 提供免编译 Go 模板渲染、站点实例生成、内容导入/导出、原子写回与静态预览；公开运行时按数据库版本和模板文件签名刷新渲染器。
- **CMS 存储**：`internal/cmsstore` 使用 SQLite 表 `sc_cms_site`、`sc_cms_page`、`sc_cms_site_revision`、`sc_cms_page_revision`，支持初始灌入、乐观并发版本更新、页面历史查询和恢复。
- **CMS API**：`apps/cms` 提供站点/页面读取与更新、页面历史与恢复接口，复用 EasyAdmin 会话和权限，写操作校验 `X-Requested-With: fetch` 与同源 `Origin`/`Referer`。
- **WebUI**：`apps/webui` 在 EasyAdmin 中注册“SiteCreator / 站点内容管理”，支持 60 页搜索与切换、区块标题/正文/子标题、按钮与卡片编辑、完整 JSON 编辑、版本恢复，以及站点名称、默认语言、启用语言和导航设置。
- **公开站点同步**：保存后先提交数据库，再将内容原子写回站点实例并重建 `dist/`；公开站点直接读取最新数据库内容，无需重启服务。

## 三、本轮验证

- `make ci` 全部通过（`fmt-check`、`tidy-check`、`mod-verify`、`vet`、`test`、`race`、`build`、`diff-check`；Windows 本地 `race` 需设置 `CGO_ENABLED=1` 并配备 gcc）。
- `lib/easyadmin` 的 `go test -count=1 ./...` 通过；EasyAdmin 修复 `webui/embed.go` 使用 `//go:embed all:assets`，远程 `main` 与 `lib.lock` 同步至 `a1a25c6`。
- `node --check apps/webui/assets/pages/sitecreator/cms/index.js` 通过，`git diff --check` 无问题。
- 公开站点：60 条路由 × 中英双语共 120 个页面全部返回 200；130 个静态资源引用全部返回 200。
- 真实浏览器（Edge/Playwright）：120 个页面在强制加载图片后 0 破图、0 控制台错误、0 失败请求；120 个站内链接全部返回 200；390px 移动端关键页 0 横向溢出。
- 后台 CMS：登录并进入 `/sitecreator/cms`，加载 60 页；英文标题修改保存后 `/` 即时生效、恢复后还原；中文翻译标题修改保存后 `/zh` 即时生效、恢复后还原；默认语言 `zh-CN`/`en-US` 切换后根路径与 `/en`、`/zh` 正确对应；保存均返回 `preview_updated=true`，无控制台错误和 4xx/5xx 响应。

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

## 六、需要人类确认

- Jianye 产品单位、测量依据、MOQ、寄样规则、声明与证书。
- 照片、Logo、文章和证书素材的复用权利。
- Production 发布、DNS/域名变更、凭证披露和破坏性操作需明确授权。