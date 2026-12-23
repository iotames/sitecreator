# SiteCreator 功能验收台账

**状态日期**：2026-12-24
**适用基线**：`main` 当前提交（Jianye CMS 闭环与仿站复原）；远程 CI 只对精确提交 SHA 有效。

本台账只记录当前可验证事实。单元测试、真实依赖集成测试、浏览器验收和生产验收分别记录，不把 CI 通过等同于完整产品交付。

## 一、当前验收矩阵

| 能力 | 主要实现 | 验证证据 | 结论 | 未覆盖边界 |
|---|---|---|---|---|
| Factory 与平台只读接口 | `apps/factory`、`apps/agent`、`apps/experience` | 现有 Go 单测 | 自动化通过 | 不代表所有 Runtime/Tool 已装配 |
| Agent Runtime 基础 | `lib/agent`、`internal/agentstore`、`internal/tooldispatch`、`internal/agenttask` | 现有 Registry、Dispatcher、SQLite 与 PersistedCenter 集成测试 | 自动化/集成通过 | Executor 为 Test Double；真实 Policy/Approval/Provider/MCP 未接入 |
| 参考站点采集 | `lib/capture`、`capture` 子命令 | 单元测试与 Jianye 基线实采（20 页、600 资源） | 已实跑 | 只作为不可信参考输入，不认定素材权利 |
| 结构分析与 Blueprint | `lib/analysis`、`analyze` 子命令 | 单元测试与 Jianye 基线 20 页/72 区块结果 | 自动化与案例实跑通过 | Audience/Journey/Diff/Approval 未完成 |
| 站点实例与静态预览 | `lib/rendering`、`generate` 子命令 | `render_test.go`；Jianye 60 路由与 `dist/` 输出 | 自动化与案例实跑通过 | 未形成不可变 Release |
| Jianye 仿站复原 | 站点模板、`apps/cms/site_server.go`、运行数据 `data/sites/jianyetextiles` | 120 个页面（60 路由 × 中英）均返回 200；130 个静态资源引用均返回 200；Edge/Playwright 全量页面 0 破图、0 控制台错误、0 失败请求；120 个站内链接全部 200；390px 关键页 0 横向溢出 | 本地验收通过 | 无障碍与视觉回归尚未自动化；素材权利待确认 |
| CMS SQLite 持久化 | `internal/cmsstore` | `store_test.go`：种子、更新、乐观并发、历史、恢复、站点更新 | 自动化通过 | 未覆盖多站点运营和备份恢复演练 |
| CMS API 与安全边界 | `apps/cms/handlers.go`、`module.go` | `module_test.go`：401、403、来源校验、保存、409、恢复、公开渲染 | 自动化通过 | 尚未接入 Agent Tool/MCP Parity |
| CMS WebUI | `apps/webui` 原生 ESM 页面 | `node --check`；Edge/Playwright 登录、加载 60 页、编辑并保存英文/中文标题、公开站即时生效、恢复原文、默认语言切换 | 浏览器验收通过 | 未做桌面/移动全矩阵和 WCAG 自动/人工验收 |
| 公开仿站同步 | `apps/cms/site_server.go`、`service.go` | 保存后 `19528` 即时显示修改，`preview_updated=true`；恢复后原文还原 | 端到端通过 | 模板/CSS 大规模变更、高并发和缓存策略未压测 |
| EasyAdmin 基础库 | `lib/easyadmin`（`a1a25c6`） | `go test -count=1 ./...` 全部通过；`//go:embed all:assets` 修复构建内嵌资源 | 自动化通过 | 生产部署环境未验证 |

## 二、本轮验收证据

1. `make ci`：`fmt-check`、`tidy-check`、`mod-verify`、`vet`、`test`、`race`、`build`、`diff-check` 全部通过（Windows 本地 `race` 使用 `CGO_ENABLED=1`）。
2. `lib/easyadmin`：`go test -count=1 ./...` 全部通过。
3. `node --check apps/webui/assets/pages/sitecreator/cms/index.js` 与 `git diff --check` 通过。
4. HTTP 与静态资源：`tmp/http_check.py` 检查 120 个页面 0 异常；`tmp/static_check.py` 检查 130 个唯一静态引用 0 异常。
5. 真实浏览器（Edge/Playwright）全站检查：120 个页面强制加载图片后 0 破图、0 控制台错误、0 失败请求；站内链接 0 异常；390px 视口 8 个关键路由 0 横向溢出。
6. 后台 CMS 真实浏览器流程：登录 `127.0.0.1:19527` → 进入 `/sitecreator/cms` → 加载 60 页 → 修改英文标题并保存，`127.0.0.1:19528/` 即时生效，恢复后还原 → 切换 `zh-CN` 编辑并保存中文标题，`/zh` 即时生效，恢复后还原 → 默认语言切换为 `zh-CN` 后 `/` 为中文、`/en` 为英文，再恢复 `en-US` 后 `/` 为英文、`/zh` 为中文；保存响应 `preview_updated=true`，无控制台错误与 4xx/5xx 响应。
7. 源站对比：通过本机 `127.0.0.1:7897` 代理访问 `https://jianyetextiles.com/`，对首页、About、Supply Chain、Contact、Production Center、分类、产品、博客及中文页面截图对比，结构、区块顺序、配色、卡片与页脚布局一致；源站拼写错误已修正，统计数字懒加载占位显示为真实数值。

## 三、尚未验收或未实现

- P1：真实权限策略与审批、真实 Provider/Executor、认证后的项目级 Run Submit、MCP、故障窗口与重启恢复。
- P4：通用 Content Type/Entry/Revision/关系、Asset 权利与来源、本地化、Editorial、Jianye Catalog/Inquiry。
- P5：独立 Component Registry、主题令牌、完整可视化编辑器、Preview/QA/Production 共享发布渲染。
- P6：功能/视觉/无障碍/安全/SEO 自动化质量门禁、不可变 Release、Deploy/Rollback。
- P7：Solution Pack 与第二种 Experience。

## 四、记录规则

- “未实现”只表示代码中不存在；“未验收”表示缺少充分可重复证据，不得用“基本完成”替代。
- 浏览器交互验收必须通过真实浏览器执行；API 或 DOM 单测不能替代。
- 新提交必须重新执行受影响门禁；旧提交的绿色结果不能复用。
- 已失去时效的交接、日志和分支流水账不保留在本台账中。