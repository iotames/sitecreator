# 工作日志

所有时间均为 UTC。本日志只记录仓库可核验的变更和测试结果。

## 2026-12-22 — 主分支交接与 CI 基础

- 核实最初 main 只有简短 README 和 CI 工作流，没有 docs 交接和计划目录宪法。
- 在 main 补齐 README、STATUS、BRANCHES、WORK_LOG、CI 契约、计划宪法和 TODO。
- 修正 Push 事件映射和 golangci-lint Action 引用；用临时 Runner Probe/Actionlint 定位工作流启动问题。
- 根据真实 CI 修复 gofmt、staticcheck、errcheck、Module Checksum 顺序、架构依赖方向、权限测试夹具和 Make/Shell 变量展开。
- 清除 `git diff --check` 报告的 Markdown 行尾空格。

## 2026-12-22 — EasyAdmin 地基

- 合并 PR #4：Context-aware DB/Task Hook 和模块 SQL 注册，提交 `17744e75bb63af0292fd1a322dd48d7dd5e29fe2`。
- 合并 PR #5：每次 Task 提交独立 MutexKey，提交 `ee04335fd9ad7673bcc237fb42617c9942071501`。
- SiteCreator 固定 `lib/easyadmin` 到 PR #5 不可变合并提交。

## 2026-12-22 — SiteCreator 平台与验收合并

- PR #1 合并 P0 平台基础及 P1 初始 Agent Runtime，实现提交 `4526848ccaa90e56c763be1cb44233df67db7ccd`。
- PR #6 合并 REVIEW、全仓 Markdown 中文化、功能验收台账及真实 PersistedCenter/SQLite 集成测试，提交 `e581ba4703e254d7d053388abeb758893194a806`。
- PR #6 精确 HEAD `4286101cd7cce0aa43d602068dd207b62a502c16` 的 Go 和三个 lint Job 通过：[CI #51026078340](https://github.com/iotames/sitecreator/actions/runs/51026078340)。
- PR #6 合并后 main CI #51026611325 通过。

## 2026-12-22 — 环境切换交接及最终清理

- PR #7 增加 `docs/HANDOFF.md`，提交 `64e8d41b90e93ca9d35691866d0582b2ecc93ae1`。
- PR #7 合并后 main CI #51027144428 通过，Go 和三个 lint Job 全部成功。
- PR #7 合并分支清理运行 #51027144399 通过；复查远端后，SiteCreator 仅 main 和开放 Dependabot 分支，EasyAdmin 仅 main。
- 当前没有未合并的智能体功能分支。下一阶段从最新 main 创建单一 P1 聚焦分支。

## 2026-12-23 — 参考站点采集器与 Jianye 实采

- 新增嵌套模块 `lib/capture`：`Collector`/`Options`/`Manifest`/`LoadManifest`，HTTP 与浏览器两种采集后端，统一输出目录与 `manifest.json`、SHA-256、跳过原因与统计。
- 浏览器后端自实现最小 WebSocket + CDP 客户端，支持 Edge/Chrome 自动探测、渲染 DOM、网络响应体、滚动触发懒加载、`Network.loadNetworkResource` 补抓字体等未自动加载资源，以及显式 `--proxy`。
- `cmd/sitecreator` 新增 `capture` 子命令：`--out`、`--render`、`--browser`、`--proxy`、`--max-pages`、`--max-depth`、`--max-assets`、`--allowed-hosts`、`--timeout`。
- 自动化验证：`lib/capture` 的 `go test`、`go vet`、`go test -race`、`go mod tidy -diff` 通过；`cmd/sitecreator` 参数解析测试通过。
- Jianye 实采（经 `127.0.0.1:7897` 代理）：20 页、600 资源、598 成功、2 个源站 `.eot` 请求失败；CSS 84、JS 77、图片 393、字体 39、其他 7，约 120MB，落盘 `data/captures/jianyetextiles/`。
- 根模块 `internal/agenttask` 的 `TestPersistedCenterSQLiteAllowsDifferentSessionsAndCancelsOneRun` 在 EasyAdmin 仓库形态改造后出现低概率 `SQLITE_BUSY`；当时未处理，后续在 P2 收尾阶段修复。

## 2026-12-23 — 结构分析、Blueprint 与独立站点实例

- 新增嵌套模块 `lib/analysis`：从采集目录读取 HTML/CSS，识别模板、标题层级、导航、表单、CTA、卡片、表格、FAQ、设计令牌与组件；生成 `analysis.json` 与通用 `blueprint.json`。
- 修复真实样本假信号：过滤 WhatsApp 分享表单与搜索表单，区分评论表单与联系表单，支持 `details` 与 `wd-accordion` 问答结构，并把复合区块拆成规格表、FAQ、卡片网格。
- 新增嵌套模块 `lib/rendering`：基于 Go `html/template`、普通 CSS、原生 ESM 与 JSON 内容生成独立站点实例，输出 `runtime-manifest.json`、`templates/`、`content/`、`static/`、`dist/`。
- 站点实例复制引用媒体到 `static/media/`，记录来源 URL、本地 SHA-256 与 `rights_state: unknown`；内部链接转换为本地路由，参考表单动作被隔离，不直接提交。
- `cmd/sitecreator` 新增 `analyze`、`generate` 子命令；根 Makefile 与 CI 纳入 `lib/analysis`、`lib/rendering`。
- Jianye 实跑：20 页分析为 72 区块、8 类结构组件、7 个内容类型；站点生成 20 条路由、157 个引用媒体并产出完整静态预览。
- 本轮明确收敛边界：不继续扩展到 CMS 编辑器或发布系统，先提交可复现切片并交接；下一步接 EasyAdmin CMS 与受控管理 API。

## 2026-12-23 — P2 合入 main、规则调整与交接收尾

- 取消“禁止直接推送 main / 强制 PR”的仓库规则：main 允许本地完整门禁通过后直推，PR 为可选协作方式；同步 AGENTS、CI/CD、分支台账、HANDOFF、STATUS、TODO 和计划文档，保留强推保护、REVIEW、完整门禁和推送后 main CI 核对。
- 修复 `internal/agenttask` SQLite 并发集成测试锁冲突：DSN 增加 `_txlock=immediate`；目标用例连续 30 次压力复跑与完整包测试通过。
- 本地完整 `make ci` 在功能分支 HEAD `e6ec31912de5f9dffc241b4d7ac4848d76688fab` 通过（Windows 本机 Go 默认 `CGO_ENABLED=0`，Race Detector 需显式设置 `CGO_ENABLED=1`）。
- 将 `feat/p2-capture-analysis-sitegen` 以 `--no-ff` 合入 main，合并提交 `d3437836efa0a422f570425d2bdad873f6a81701`；随后删除本地和远端功能分支，远端只保留 main 和 Dependabot。
- 更新交接与验收文档，记录 P2 实际边界、下一步 P1 优先顺序和后续 CMS 接入条件。
- 首次直推 main 后，CI 运行 `#51266448162` 的 `go` 通过，但 `lib/analysis`、`lib/capture`、`lib/rendering` 三个新增模块的 lint Job 失败；已删除死代码、简化布尔判断并显式处理 Close 错误，三个模块以 `golangci-lint v2.16.0` 复验 0 issues，随后重跑完整 `make ci` 通过。

## 交接规则

新会话从 README、HANDOFF、STATUS、FEATURE_ACCEPTANCE、BRANCHES、TODO、WORK_LOG、计划宪法和 REVIEW 开始。先核验精确 Commit、远端分支和最新 CI，再改代码。聊天历史不是项目事实源。
