状态：已归档（2026-12-28；现行实现见 docs/done/SITE_TEMPLATE_LAYER_DESIGN_PLAN.md 与 docs/STATUS.md）

# 管理后台 Codex 智能助手设计方案

状态：设计已确认并实施（2026-12-28）。本文与 `AGENT_WORKBENCH_IMPL_PLAN.md` 成对；执行状态汇入 `docs/plan/TODO.md`，验收事实见 `docs/plan/FEATURE_ACCEPTANCE.md`。

## 一、现状与问题（证据）

1. 平台已有 Agent 地基但未接入：`lib/agent` 提供 Executor/Registry/Session/Event 契约，`internal/agentstore` 持久化 `sc_agent_*` 表，`internal/agenttask` 适配 EasyAdmin 任务中心，`apps/factory` 暴露 `/api/sitecreator/agent/{tools,executors}`。全仓没有任何对话 UI、对话 HTTP API 或真实 Provider 适配器。
2. 管理后台 `工作台`（`/sitecreator/cms`）已有五个域：页面装修 / 内容管理 / 品牌与全局 / 素材库 / 站点设置。全部是表单与可视化点击编辑，无法用自然语言完成跨文件（模板、CSS/JS、静态图片）或批量内容的修改。
3. 本机已安装 `codex` CLI（实测 `codex-cli 0.170.0`）：`codex exec --json --skip-git-repo-check -C <dir> -s workspace-write -` 可非交互执行并以 JSONL 输出事件；实测可写文件、执行命令并返回结构化事件（`thread.started` / `item.started` / `item.completed` / `turn.completed`）。`codex login status` 在自定义 provider 配置下显示未登录但 `exec` 可用，因此可用性判定不能只依赖登录状态。
4. 站点数据目录 `data/` 包含 `easyadmin.db`（CMS 事实源）、`data/sites/<key>/{templates,static,content,dist,runtime-manifest.json}`。`cmd/sitecreator` 已有 `export` / `import` 命令读写 CMS 快照并同步站点文件与 `dist/` 预览。

## 二、目标与范围

- 在站点装修工作台新增第六个域「智能助手」：`/sitecreator/cms?tab=agent`。管理员用自然语言描述修改需求，服务端调用本机已安装的 Codex CLI 子进程执行，结果写回站点文件与 CMS 数据，并可在界面查看变更摘要、取消运行、回滚本次文件与内容修改。
- 修改范围：
  - 站点模板与静态资源/脚本：`data/sites/<key>/templates/**`、`static/**`（直接改文件，动态站点与 `dist/` 预览随渲染刷新生效）；
  - CMS 数据（页面文案、站点设置、内容条目、集合区块、素材槽位）：通过既有 `sitecreator export` / `import` 命令修改数据库（与 Web 编辑共用同一 `cmsstore` 校验、版本与修订链路），不让模型直接编辑 SQLite 文件。
- 明确非目标（本轮不做）：通用多 Provider / 模型选择、MCP 接入、把对话接入 EasyAdmin 任务中心、对任意仓库目录的修改、多用户并发会话隔离、长期记忆与知识库。

## 三、架构与模块边界

| 模块 | 职责 | 依赖 |
|---|---|---|
| `lib/codexcli`（新嵌套 module） | Codex CLI 可执行文件探测、`exec --json` 子进程执行、JSONL 事件解析、超时/取消/输出上限、进程树终止 | 仅标准库 |
| `internal/agentchatstore` | 对话会话、消息、运行记录与事件/变更的 SQLite 持久化（`sc_chat_*` 三表） | EasyAdmin `db` |
| `apps/agentchat` | HTTP 适配器、鉴权与同源校验、提示词与上下文构造、运行编排（单并发槽）、站点文件快照/差异/回滚、CMS 快照/回滚、审计 | `lib/codexcli`、`internal/agentchatstore`、`internal/cmsstore`、`lib/rendering` |
| `apps/webui` | `cms/views/agent.js` 对话视图、`cms/index.js` 第六标签、CSS | 复用 `core.js` 的 `state.ctx.api` |
| `cmd/sitecreator` | 唯一组合根：读取 `dataDir`、装配 `agentchat.New(...)` | `apps/agentchat` |

依赖单向：`lib/codexcli` 不依赖仓库内其他包；`apps/agentchat` 不导入 `apps/cms`（权限常量字符串与 `protected` 中间件各自持有，站点目录由组合根通过 `cms.Module.SiteDir()` 读取函数注入）。

## 四、关键设计决策

| 决策点 | 结论 | 理由 |
|---|---|---|
| 入口 | 站点装修工作台第六标签 `agent`（`?tab=agent`），不新增菜单页 | 与现有“站点装修为统一入口”一致；上下文可直接取当前站点/页面/标签 |
| 执行器 | 子进程调用系统 `codex`：`codex exec --json --skip-git-repo-check -C <dataDir> -s workspace-write -`，提示词经 stdin 传入 | 满足“Go 编译发布二进制后连接系统已安装 codex”；不禁用沙箱、不使用 danger-full-access |
| 工作根 | `data` 目录（绝对路径），提示词限定只改 `sites/<key>/...` 与通过 CLI 改 CMS；禁止编辑 `easyadmin.db` 与 `agent-chat/` | 模板、静态资源、数据库文件都在 data 内；`workspace-write` 限制越界写 |
| CMS 数据修改 | 提示词给出当前二进制路径与 `export` / `import --replace` 命令用法；运行前自动导出一份 CMS 快照到本次运行的快照目录 | 复用既有统一入口（校验/版本/修订/预览同步），避免模型裸改 SQLite |
| 可用性检测 | `exec.LookPath("codex")` + `codex --version`（5s 超时）；不以 `login status` 判死 | 实测自定义 provider 下 `login status` 未登录但 `exec` 正常 |
| 并发 | 全局单并发槽（同一时间只运行一个 Codex 任务）；同一会话运行中拒绝新消息（409） | 单管理员场景，避免两个任务同时写站点文件导致快照/回滚冲突 |
| 运行持久化 | 自管 `sc_chat_run` 状态机（running/succeeded/failed/cancelled）+ 事件/变更 JSON；前端 1.2s 轮询会话详情 | 不引入任务中心改造；刷新页面不丢消息、事件与变更摘要 |
| 文件快照/回滚 | 运行前记录 `templates`/`static`/`runtime-manifest.json` 的 `(size, mtime)` 清单；结束后 diff 得出 add/modify/delete，修改/删除文件的原内容备份到 `data/agent-chat/snapshots/<runID>/files/`（单文件 ≤20MB、总 ≤200MB）；回滚按清单恢复原内容并删除新增文件，路径校验限定在站点目录内 | 不复制 240MB 全量静态目录；正常改动（模板/几张小图）可精确回滚 |
| CMS 快照/回滚 | 运行前 `cmsstore.ExportSnapshot` 写 `snapshots/<runID>/cms.json`；回滚时 `ImportSnapshot(replace=true)` 后重建站点内容文件与 `dist/` | 用同一事实源回滚数据库改动；素材表不在快照内（界面与文档说明） |
| 安全 | 复用 `sitecreator.cms.read/write` 权限与 `protected` 同源/CSRF 校验；提示词声明只读不改的边界与不得泄露密钥；stderr/stdout 限额；取消/超时杀进程树；关键动作写审计 | 与 CMS 写接口同一安全基线 |
| 输出语言 | 提示词要求用简体中文回复，先结论后改动清单 | 与后台语言一致 |

## 五、数据模型（`sc_chat_*`）

- `sc_chat_session (id PK, project_key, title, created_by, created_at, updated_at)`，索引 `(project_key, updated_at DESC)`。
- `sc_chat_message (id PK, session_id, seq, role[user|assistant], content, run_id, created_at)`，唯一索引 `(session_id, seq)`。
- `sc_chat_run (id PK, session_id, status[running|succeeded|failed|cancelled], prompt, context_json, thread_id, events_json, changes_json, reply, error, snapshot_dir, created_by, started_at, finished_at)`，索引 `(session_id, started_at DESC)`。

## 六、API 契约（均在 `/api/sitecreator/agent-chat` 下）

| 方法 路径 | 权限 | 说明 |
|---|---|---|
| `GET /status` | cms.read | `{available, version, executable, reason, model, busy}`：码运行状态与并发占用 |
| `GET /sessions?project=` | cms.read | 最近会话列表（含最后一条消息摘要与时间） |
| `POST /session` | cms.write | `{project_key?, title?}` → 创建会话 |
| `GET /session?id=` | cms.read | 会话详情：消息列表 + 最近 20 条运行（事件、变更、状态、reply、error） |
| `POST /message` | cms.write | `{session_id, text, context?}` → 保存用户消息并启动运行；运行中返回 409 |
| `POST /cancel` | cms.write | `{run_id}` → 取消进行中的运行（幂等） |
| `POST /rollback` | cms.write | `{run_id}` → 恢复该次运行的文件与 CMS 快照；运行中 409 |

所有响应沿用 EasyAdmin `httpapi.WriteOK` 包裹（`{data: ...}`）；错误使用稳定错误码（`SITECREATOR_CHAT_*`）。写接口要求 `X-Requested-With: fetch` 且同源。

## 七、执行流程

1. `POST /message`：校验会话与文本（≤8000 字符）→ 获取单并发槽（忙则 409）→ 写用户消息与 running 运行记录 → 后台执行。
2. 执行前：生成 `snapshots/<runID>/files` 清单 + `cms.json` 快照；构造提示词（系统约束 + 站点/页面/标签上下文 + 用户消息 + 命令用法）。
3. 调 `codexcli.Runner.Run`（默认超时 10 分钟）；JSONL 事件实时写入运行记录（`thread.started` / `command_execution` / `agent_message` / `error` / `turn.*`）。
4. 结束后：文件 diff → 备份改动前内容 → 写变更清单、最终回复（`agent_message` 最后一条）、状态与结束时间；追加 assistant 消息。
5. 轮询 `GET /session` 更新界面；`POST /cancel` 取消（进程树终止）；`POST /rollback` 恢复快照并追加一条 assistant 提示。
6. 审计：`sitecreator.agentchat.message`、`.cancel`、`.rollback`。

## 八、验收标准

- 自动测试：`lib/codexcli` JSONL 解析/超时/取消/上限；`internal/agentchatstore` CRUD；`apps/agentchat` 路由注册、鉴权 401/403、同源 403、fake runner 全流程（消息→运行→变更→回滚→CMS 快照恢复）、并发 409。
- 隔离实例真实 Codex 浏览器验收：工作台第六标签可用，发送自然语言请求（修改模板/静态文件、通过 import 改 CMS 数据），得到真实回复与变更清单，公开站点生效；点击回滚后文件与页面内容恢复。
- `make ci`、`golangci-lint`、前端 `node --check` 全部通过；文档同步。