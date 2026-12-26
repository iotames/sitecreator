# SiteCreator 功能验收台账

**状态日期**：2026-12-26
**适用基线**：`main` 已包含内容快照导出/导入、部署文档与 CMS 可视化装修改动；远程 CI 只对精确提交 SHA 有效。

本台账只记录当前可验证事实。单元测试、真实依赖集成测试、浏览器验收和生产验收分别记录，不把 CI 通过等同于完整产品交付。

## 一、当前验收矩阵

| 能力 | 主要实现 | 验证证据 | 结论 | 未覆盖边界 |
|---|---|---|---|---|
| Factory 与平台只读接口 | `apps/factory`、`apps/agent`、`apps/experience` | 现有 Go 单测 | 自动化通过 | 不代表所有 Runtime/Tool 已装配 |
| Agent Runtime 基础 | `lib/agent`、`internal/agentstore`、`internal/tooldispatch`、`internal/agenttask` | 现有 Registry、Dispatcher、SQLite 与 PersistedCenter 集成测试 | 自动化/集成通过 | Executor 为 Test Double；真实 Policy/Approval/Provider/MCP 未接入 |
| 参考站点采集 | `lib/capture`、`capture` 子命令 | 单元测试与 Jianye 基线实采（20 页、600 资源） | 已实跑 | 只作为不可信参考输入，不认定素材权利 |
| 结构分析与 Blueprint | `lib/analysis`、`analyze` 子命令 | 单元测试与 Jianye 基线 20 页/72 区块结果 | 自动化与案例实跑通过 | Audience/Journey/Diff/Approval 未完成 |
| 镜像采集与文本块标记 | `tools/mirror/build.py` | `python tools/mirror/build.py` 全量重建 64 路由：64 个镜像模板、1006 个静态文件（约 241 MB）、3439 条页面文本块、45 条全局文本块；4 个源站 404 资源以空 data URI 兜底 | 已实跑 | 依赖本机 Edge 与 `7897` 代理；素材权利待确认 |
| 站点实例与静态预览 | `lib/rendering`、`generate` 子命令 | `render_test.go`、`mirror_test.go`；Jianye 64 路由与 `dist/` 输出 | 自动化与案例实跑通过 | 未形成不可变 Release |
| Jianye 仿站复原 | `templates/mirror/*`、`apps/cms/site_server.go`、运行数据 `data/sites/jianyetextiles` | 128 个页面（64 路由 × 中英）均返回 200，无 `@@CMS:` 残留；945 个静态资源引用、384 个站内链接均返回 200；Edge/Playwright 10 个关键页 × 1440/390 视口 0 破图、0 控制台错误、0 失败请求、0 横向溢出 | 本地验收通过 | 无障碍与视觉回归尚未自动化；素材权利待确认 |
| CMS SQLite 持久化 | `internal/cmsstore` | `store_test.go`：种子、更新、乐观并发、历史、恢复、站点更新、镜像文本块与全局文案持久化；`snapshot_test.go`：快照导出/导入、覆盖保护、删除页面保留历史、重导入版本衔接与严格解码 | 自动化通过 | 未覆盖多站点运营 |
| CMS 内容快照导出/导入 | `internal/cmsstore/snapshot.go`、`cmd/sitecreator/content_io.go` | `go test -count=1 ./cmd/sitecreator ./internal/cmsstore`；本地真实库导出 64 页（1.34 MB），临时库导入后 128 个预览页且无 `@@CMS:` 残留；未加 `--replace` 冲突被拒绝，`--replace` 后站点/页面升为 v2 | 自动化与本地实跑通过 | 不含账号、审计、修订历史和媒体文件；公开服务在线导入未做并发压测 |
| 部署与运维文档 | `docs/DEPLOY.md`、`README.md`、`tools/mirror/README.md` | 运行所需文件/数据清单、端口与配置、首次部署、备份恢复、升级和镜像重建流程已对照源码与本地运行核对 | 文档已核对 | 未在独立生产主机与反向代理环境实机部署 |
| CMS API 与安全边界 | `apps/cms/handlers.go`、`module.go` | `module_test.go`：401、403、来源校验、保存、409、恢复、公开渲染；`mirror_module_test.go`：镜像文本块与全局文案编辑、翻译回退、站内链接本地化 | 自动化通过 | 尚未接入 Agent Tool/MCP Parity |
| CMS WebUI | `apps/webui` 原生 ESM 页面 | `node --check`；Edge/Playwright 登录、加载 64 页、首页 96 条文案行、界面编辑保存后公开站即时生效、恢复原文 | 浏览器验收通过 | 未做桌面/移动全矩阵和 WCAG 自动/人工验收 |
| 公开仿站同步 | `apps/cms/site_server.go`、`service.go` | 保存后 `19528` 即时显示修改，`preview_updated=true`；恢复后原文还原 | 端到端通过 | 模板/CSS 大规模变更、高并发和缓存策略未压测 |
| CMS 可视化装修（V1，镜像文本块） | `apps/cms/preview.go`、`apps/webui/assets/pages/sitecreator/cms/visual/index.js`、`lib/rendering/render.go` | `go test -count=1 ./apps/cms`、`lib/rendering` 单测；Edge + Playwright 真实浏览器 66 项断言（1680×1000、1280×800 各一轮）：点选高亮与坐标一致、实时回显、放弃修改、滚轮/键盘、1440/768/390 视口、内链切页、页面+SEO+全站文案一次保存、中文翻译保存、409 冲突、返回表单；除 409 资源日志外 console error 0、异常 0、失败请求 0、破图 0 | 浏览器验收通过 | 只覆盖镜像文本块、翻译与 SEO；不含图片/素材、布局拖拽、结构化 Component/Section 编辑与无障碍自动验收 |
| CMS 预览接口安全边界 | `apps/cms/preview.go` | `preview_test.go`：401、定位注释（属性内不插）、双语与 `html lang`、meta 标签、CSP 与 `no-store`/`nosniff`、脚本剥离、静态 CSS/图片代理、路径穿越拒绝、公开渲染无注释且保留脚本 | 自动化通过 | 仅本机回环实测，未做公网反向代理场景验证 |
| EasyAdmin 基础库 | `lib/easyadmin`（`a1a25c6`） | `go test -count=1 ./...` 全部通过；`//go:embed all:assets` 修复构建内嵌资源 | 自动化通过 | 生产部署环境未验证 |

## 二、最近一次完整门禁结论

- 本地 `make ci`（Windows 使用 `CGO_ENABLED=1`）全部通过；`lib/easyadmin` `go test -count=1 ./...`、`node --check apps/webui/assets/pages/sitecreator/cms/index.js` 与 `git diff --check` 通过。
- 端到端实跑：128 个双语页面 0 异常；10 个关键页 × 1440/390 视口 0 破图、0 控制台错误；后台编辑保存即时生效并返回 `preview_updated=true`；内容快照导出 64 页（1.34 MB）→ 临时库导入生成 128 个 HTML、`--replace` 后升 v2（修订 128 条）。
- 自动化覆盖：`TestSnapshotExportImportAndReplace`、`TestSnapshotValidationAndDecode`、`TestSQLiteCLIDSN`、`TestSnapshotFileRoundTrip`、`TestResetPreviewDir` 以及既有 CMS/渲染/镜像测试。
- 可视化装修浏览器验收：隔离临时实例（后台与公开站使用非默认端口）与临时数据库、临时站点目录，真实鼠标坐标点击父页面交互层、真实键盘事件；断言覆盖悬停/选中高亮、草稿回显、放弃、滚动、视口、内链、保存/翻译/全局文案、409 冲突与返回表单；公开站 `/`、`/zh` 与其他页面核验生效；未触碰真实站点数据目录。

## 三、尚未验收或未实现

- P1：真实权限策略与审批、真实 Provider/Executor、认证后的项目级 Run Submit、MCP、故障窗口与重启恢复。
- P4：通用 Content Type/Entry/Revision/关系、Asset 权利与来源、本地化、Editorial、Jianye Catalog/Inquiry。
- P5：独立 Component Registry、主题令牌、结构化 Component/Section 编辑（当前可视化装修只覆盖镜像文本块与 SEO）、完整无障碍验收与 Preview/QA/Production 共享发布渲染。
- P6：功能/视觉/无障碍/安全/SEO 自动化质量门禁、不可变 Release、Deploy/Rollback。
- P7：Solution Pack 与第二种 Experience。

## 四、记录规则

- “未实现”只表示代码中不存在；“未验收”表示缺少充分可重复证据，不得用“基本完成”替代。
- 浏览器交互验收必须通过真实浏览器执行；API 或 DOM 单测不能替代。
- 新提交必须重新执行受影响门禁；旧提交的绿色结果不能复用。
- 已失去时效的交接、日志和分支流水账不保留在本台账中。
