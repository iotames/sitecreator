# 管理后台 Codex 智能助手实施计划

状态：已实施（2026-12-28）。由 `AGENT_WORKBENCH_DESIGN_PLAN.md` 指导，冲突时设计文档优先；执行状态汇入 `docs/plan/TODO.md`。

## 一、实施切片

| 切片 | 内容 | 验证 |
|---|---|---|
| S1 Codex CLI 适配器 | `lib/codexcli`：`Probe`、`Runner`、`Request`/`Event`/`Result`、JSONL 解析（thread/turn/item/error）、stdout/stderr 上限、超时/取消、Windows 进程树终止（`taskkill /T /F`） | `go test ./lib/codexcli`（helper 进程模拟：成功/工具事件/失败/取消/超时/非法行/超大输出） |
| S2 对话存储 | `internal/agentchatstore`：`sc_chat_session`、`sc_chat_message`、`sc_chat_run` 三表与 `Store` CRUD（会话/消息/运行/进度更新/结束/列表/详情） | `go test ./internal/agentchatstore` |
| S3 编排与快照 | `apps/agentchat`：`snapshot.go`（文件清单/diff/备份/回滚 + CMS 快照导入导出）、`prompt.go`、`service.go`（单并发槽、运行状态机、取消、回滚、事件节流落库） | `go test ./apps/agentchat`（fake runner：完整运行、变更清单、文件回滚、CMS 回滚、取消、并发 409） |
| S4 HTTP 与装配 | `apps/agentchat/module.go`、`handlers.go`（7 个路由、权限、同源校验、审计）；`apps/cms` 暴露 `SiteDir()`/`ProjectKey()`；`cmd/sitecreator/main.go` 装配（从 EasyAdmin 配置读取 `dataDir`） | `go test ./apps/agentchat ./apps/cms ./cmd/sitecreator`；路由注册、401/403、同源 403、CSRF 头校验 |
| S5 工作台前端 | `cms/views/agent.js`（会话列表、消息流、事件时间线、变更摘要与回滚、状态条、快捷指令、上下文条、轮询、取消）；`cms/index.js` 第六标签；`styles/app.css` | `node --check`；Edge/Playwright 隔离实例验收 |
| S6 文档与验收 | `docs/API.md`、`docs/DATA_MODEL.md`、`docs/STATUS.md`、`docs/plan/TODO.md`、`docs/plan/FEATURE_ACCEPTANCE.md`、`README.md`；隔离实例真实 Codex 验收；`make ci`、lint、远程 CI | 文档与代码一致；精确 SHA 远程 CI success；重启正式服务并只读烟测 |

## 二、红线摘录

- 前端仅原生 HTML/CSS/ESM，不引入 npm/构建。
- 依赖单向：`lib/codexcli` 只依赖标准库；`apps/agentchat` 不导入 `apps/cms`；`internal/agentchatstore` 只通过 EasyAdmin `db` 访问 SQLite。
- Codex 子进程固定 `-s workspace-write`，工作根为 `data` 目录绝对路径；禁用 `--dangerously-bypass-approvals-and-sandbox`。
- 所有写接口鉴权、同源校验并写审计；不把 `.env`、凭证、Cookie 写入提示词或事件。
- 回滚路径必须规范化并校验位于站点目录内；运行中禁止回滚与重复发送。
- 不引入新的外部 Go 依赖。

## 三、风险与回退

- 对话数据独立于 CMS 表（`sc_chat_*`），不修改既有表结构；回退功能入口只需移除标签与模块装配。
- Codex 未安装或执行失败：`/status` 返回 `available=false` 与原因，界面显示引导，不影响工作台其他五个域。
- 单并发槽是进程内状态；服务重启后残留的 `running` 记录在启动时标记为 `failed`（“服务重启，运行已中断”），避免界面永久转圈。
- 文件快照超限（单文件 >20MB 或总量 >200MB）时该次运行仍完成，但变更清单标记 `rollback_ready=false`，回滚接口返回 409 并说明原因。

## 四、验收记录

- 自动化：`go test ./apps/agentchat ./internal/agentchatstore ./apps/cms ./cmd/sitecreator` 与 `lib/codexcli` 单测通过；根模块与 `lib/codexcli` golangci-lint 0 issues；前端 `node --check` 通过；`CGO_ENABLED=1 make ci` 通过。
- 隔离实例真实 Codex 浏览器验收（`tmp/accept-chat-1`，端口 19537/19538，`codex-cli 0.170.0`）：文件修改/回滚 10/10、CMS 修改/回滚 10/10，均无 console error、页面异常与 HTTP≥400；详情见 `docs/plan/FEATURE_ACCEPTANCE.md`。
