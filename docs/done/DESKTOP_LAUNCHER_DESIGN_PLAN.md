# Windows 桌面启动器设计方案

状态：已实施并验收（2026-12-29；D1 拍板选方案 A）。
后续变更（2026-12-31）：固定 3 秒等待已移除；`WithReady` 在管理后台与公开站点等全部监听端口启动成功后触发，Windows 立即打开默认浏览器。下文“3 秒”为原设计与历史验收记录。

## 一、现状与证据

1. 产品运行态缺少"程序目录即运行目录"的保证：`cmd/sitecreator/main.go` 的 `enterRepoBinDir()` 只在向上找到源码仓库根（`go.mod` + `cmd/sitecreator/main.go`）时切到 `<repo>/bin`；其余情况保持启动时的当前目录。产品交付形态是一个文件夹（`sitecreator.exe` + `data/`），从快捷方式或其它目录启动时 `.env`、`data/` 会按错误目录解析。
2. 服务启动无"就绪"通知：`lib/easyadmin/easyadmin.go` 的 `run()` 依次执行加载配置（`conf.Load`，`ListenAddr` 目前可为 `0.0.0.0:19527`，见本机 `bin/.env`）、`net.Listen`、`runtime.Start`、`server.Serve`，全程阻塞至停机；宿主 `cmd/sitecreator` 无法得知"已开始监听"，也没有打开浏览器的逻辑。
3. 管理后台登录与初始化由 EasyAdmin 自带前端决定（`lib/easyadmin/webui/assets/core/boot.js`）：`GET /api/meta` 返回 `initialized:false` → `renderSetup()`（首次初始化：用户名 / 显示名称 / 密码 / 确认密码，POST `/api/auth/setup`）；`initialized:true` 且 `user:null` → `renderLogin()`（POST `/api/auth/login`）；已有会话 → 直接进入应用。
4. 数据库只保存密码哈希（`infra/auth.HashPassword`），没有明文密码，也没有预置默认账号；因此服务端不可能"读出"原密码填进登录表单。`apps/system` 的 `Setup` / `Login` / 会话签发（随机会话令牌 + `CreateSession` + 审计）均在 `lib/easyadmin/apps/system/service.go`，`IsLoopback` 可判回环来源。
5. 管理后台前端是 EasyAdmin 内嵌资源（`lib/easyadmin/webui/embed.go`）；SiteCreator 只通过 `WithWebAssets` 挂 `/assets/app/` 业务页面，登录页行为属于 EasyAdmin 的 webui 源码。
6. 现有独立部署约定（`docs/DEPLOY.md`）：运行目录放二进制、`.env`、`default.env`、`data/`；首次启动自动生成 `.env` / `default.env`，自动创建 `data/easyadmin.db` 并从 `content/*.json` 灌库。

## 二、目标与范围（OGSM）

- **目的（产品运行态）**：整个产品就是一个文件夹（`sitecreator.exe` + `data/`）。拷到任意 Windows 机器，双击 exe 即可用浏览器进入管理后台：不用命令行、不用查端口、不用输入账号密码。数据（`data/`）随文件夹走。
- **目标与验收指标**：
  1. 无论从哪个工作目录启动，进程都以 exe 所在目录为运行目录（`.env`、`data/` 相对它解析）；开发态（源码仓库内运行）仍用 `<repo>/bin`。
  2. 服务开始监听后等待 3 秒，自动用系统默认浏览器打开管理后台。
  3. 已初始化（存在启用中的超级管理员）：浏览器打开后无需输入账号密码即可进入后台（D1：一次性本地登录票据，打开即进入）。
  4. 未初始化：浏览器打开后显示现有"首次初始化"页，用户在此设置超管账号密码。
  5. 非 Windows 系统：行为与现在完全一致（不自动打开浏览器、不改变运行目录）。
  6. 监听失败（如端口被占用）：不打开浏览器，进程按现有行为报错退出。
- **非目标**：托盘、单实例锁、开机自启、Windows 服务化、macOS/Linux 自动打开、自动生成默认账号密码、修改公开站点（19528）行为、引入配置开关。

## 三、架构与模块边界

| 模块 | 职责 | 依赖 |
|---|---|---|
| `lib/easyadmin` `apps/system` | 桌面登录票据的内存表、签发方法、`POST /api/auth/desktop-login` 路由与会话签发（复用现有登录的会话创建与审计） | 既有 system 模块 |
| `lib/easyadmin` 根包 `easyadmin.go` | 新增 `ReadyInfo` / `WithReady(fn)`：监听就绪后回调宿主，提供本机可访问的基地址与发票据函数 | kernel、system |
| `lib/easyadmin` `webui/assets/core/boot.js` | 启动时识别 URL fragment 中的桌面登录票据 → 调接口换会话 → 进入应用；失败或无票据时回到现有登录/初始化流程 | 既有 api.js / boot.js |
| `cmd/sitecreator` | 运行目录判定（独立 Windows 布局取 exe 目录）；用 `WithReady` 注册回调：等待 3 秒 → 有超管取票据拼 URL → 调 Windows 打开浏览器；浏览器实现分平台文件 | `easyadmin` 公开 API、标准库 |
| `docs/DEPLOY.md`、`README.md` | 记录独立目录布局与 Windows 自动打开行为 | — |

依赖方向不变：sitecreator 依赖 easyadmin 公开契约；easyadmin 不知道 SiteCreator 的存在。

## 四、关键设计决策

| # | 决策点 | 结论 | 理由 |
|---|---|---|---|
| D1 | 已初始化时如何免输入进入 | **已拍板：方案 A**——一次性本地登录票据，浏览器打开即进入后台（不落盘任何密码） | 服务端只有密码哈希，不存在可回填的明文密码；A 不落盘密码、改密不影响、实现小。B（本机保存账号密码再填表点登录）已被否。详见 §4.1 |
| D2 | 票据形态与传递 | 32 字节 `crypto/rand`，base64url；仅存进程内存（TTL 120 秒、单次有效、只认回环来源）；经 URL fragment `#desktop-login=<ticket>` 传给前端，前端读取后 `history.replaceState` 立即清除 | fragment 不发给服务器、不进访问日志/Referer；不落盘、不改表结构；一次性把暴露窗口压到一次打开 |
| D3 | 票据对应哪个账号 | 最早创建的启用超级管理员（id 最小的超级管理员角色用户）；找不到则不发票据，打开普通首页 | 独立部署通常只有一个初始超管；超管被禁用/降级后自动退回普通登录页 |
| D4 | 登录接口 | `POST /api/auth/desktop-login`，body `{ticket}`；校验回环 + 票据后签发与 `/api/auth/login` 同款的会话 Cookie 并写审计 | 复用现有会话机制与审计；失败统一用通用错误，不泄露账号信息 |
| D5 | "监听就绪"如何获知 | easyadmin 新增 `WithReady(func(ctx, ReadyInfo))`，在 `net.Listen` 成功且 HTTP 服务开始接受请求后调用一次；`ReadyInfo` 给出本机基地址（监听为 `0.0.0.0/::` 时自动改 `127.0.0.1`）与 `DesktopTicket(ctx)` | 不靠固定盲等或轮询；能拿到真实端口；监听失败不会回调 |
| D6 | 打开时机 | 回调后固定等待 3 秒（常量），再打开浏览器；等待可被停机 ctx 中断 | 满足"监听 3 秒后"；不做配置项 |
| D7 | 打开方式 | 仅 `runtime.GOOS == "windows"`；按参考实现用 `cmd /c start "" <url>` 调系统默认浏览器，进程不等待退出，失败只记日志 | 与 `miniutils.StartBrowserByUrl` 同路，但补空标题参数与引号，避免 URL 中 `&` 被 cmd 当命令分隔；失败不影响服务 |
| D8 | 运行目录（产品运行态） | 产品运行态一律以可执行文件所在目录为运行目录（不区分操作系统、不看当前工作目录）；仅开发态（源码仓库内运行）沿用 `<repo>/bin` | 产品就是一个文件夹（exe + data），"在哪儿跑就在哪儿找 data"是产品语义，不是 Windows 特例；当前依赖"双击时 cwd 恰好是 exe 目录"的隐含前提，从快捷方式或其它目录启动即失效 |
| D9 | 初始化分流 | 未初始化时不发票据，打开 `http://127.0.0.1:<port>/`；`boot.js` 的 `initialized===false` 自动显示现有"首次初始化"页 | 初始化页已存在且已验证，不重复造 |
| D10 | 已登录会话冲突 | 浏览器已有会话时 `boot.js` 直接进入应用，忽略 fragment 票据并清除 URL | 避免无意义换票 |
| D11 | 接口安全 | 接口只接受回环来源（`IsLoopback`），并要求 Host / Origin 为回环同源（防 DNS 重绑定与跨站）；票据比较用常量时间 | 本机场景也要防跨站请求伪造票据交换 |
| D12 | 测试 | 票据表与接口在 easyadmin 内做 Go 单测（单次、过期、非回环、无超管、换到可 `Authenticate` 的会话）；`WithReady` 单测；sitecreator 对运行目录与 URL 组装做表驱动测试；WebUI 沿用 `webui/_test` 断言 | 机器可判定，覆盖安全边界 |

### 4.1 D1 已拍板：方案 A（一次性本地登录票据）

- 选定 A：启动就绪 → 有启用超管则生成一次性票据 → 浏览器打开 `http://127.0.0.1:19527/#desktop-login=<票据>` → 前端取散列里的票据并清掉地址栏 → `POST /api/auth/desktop-login` → 服务端验回环与票据 → 发会话 Cookie → 前端 `boot()` 直接进入后台。用户不输入，也不点击。
- 否决的方案 B（本机保存用户名与明文密码、登录页填好后点"登录"）：需要在本机持久化凭据，改密码/重置后失效，安全与维护代价都不划算。

## 五、数据模型

- 不新增数据库表、不改现有表。
- 新增的运行时内存结构（easyadmin `system.System` 内，进程退出即消失）：
  - `desktopTickets map[string]desktopTicket`；`desktopTicket{userID int64, expiresAt time.Time}`；由 `sync.Mutex` 保护；最多 32 条，签发时清除过期项；定长比较。
- 方案 A 不落盘任何凭据（票据在内存，会话是现有会话表的正常记录）；不新增本地文件。

## 六、API 契约（新增，位于 lib/easyadmin）

| 方法 路径 | 请求 | 响应 | 说明 |
|---|---|---|---|
| `POST /api/auth/desktop-login` | `{"ticket":"<base64url>"}` | 与 `POST /api/auth/login` 相同的成功结构，并 `Set-Cookie` 会话 | 仅回环同源来源；票据一次性；失败统一为通用错误（`AUTH_DESKTOP_TICKET_INVALID` / `AUTH_DESKTOP_FORBIDDEN` / `AUTH_DESKTOP_UNAVAILABLE`） |

Go 公开契约（`lib/easyadmin` 根包）：

```go
type ReadyInfo struct {
    BaseURL       string // 本机可达的管理后台根地址，如 http://127.0.0.1:19527
    DesktopTicket func(ctx context.Context) (ticket string, err error) // 无可用超管时返回错误
}
func (a *App) WithReady(fn func(ctx context.Context, info ReadyInfo)) *App
```

## 七、执行流程

1. `sitecreator.exe` 启动：判定运行目录（仓库布局 → `<repo>/bin`；Windows 独立布局 → exe 目录）。
2. easyadmin 装配：加载配置 → 打开 SQLite → 注册模块 → `net.Listen` → `runtime.Start` → 启动 `Serve` → 调用 `Ready` 回调。
3. 回调（仅 Windows，独立 goroutine）：等待 3 秒 → 取票据：成功 → `BaseURL + "/#desktop-login=" + ticket`；失败（未初始化/无超管）→ `BaseURL + "/"` → 调系统默认浏览器 → 记录日志。
4. 浏览器请求 `/` → `boot.js` → `GET /api/meta`：
   - `initialized === false` → 现有初始化页（创建超管）；
   - `initialized === true && user === null` 且有 fragment 票据 → `POST /api/auth/desktop-login` → 成功后重新 `boot()` 进入后台；失败则显示登录页并提示"本机快捷登录已失效，请手动登录"；
   - 票据缺失或已登录 → 现状。
5. 用户关闭浏览器不影响服务；进程收到退出信号照常优雅停机（回调 goroutine 随 ctx 取消）。

## 八、验收标准

- easyadmin 单测：票据单次有效、超时失效、非回环拒绝、无超管不签发、换到可 `Authenticate` 的会话 Cookie、成功/失败写审计；`WithReady` 在监听成功后只调用一次（可用随机端口验证 `BaseURL`）。
- sitecreator 单测：运行目录判定（开发态仓库布局 → `<repo>/bin`；产品运行态从任意 cwd 启动 → exe 目录）；`0.0.0.0:19527`、`:19527`、`127.0.0.1:19527` 的 URL 还原；有票/无票 URL 组装；3 秒常量与 ctx 取消。
- WebUI：`boot.js` 对 fragment 的解析与清除有 `webui/_test` 断言。
- Windows 隔离验收（真实启动）：独立目录仅 `sitecreator.exe` + `data/`：
  - 已有超管：启动 3 秒后默认浏览器打开，直接进入管理后台；
  - 空库：浏览器显示"首次初始化"页，创建超管后进入后台；
  - 从其它工作目录启动：仍以 exe 目录为运行目录（stderr 打印 `运行目录: ...`）；
  - 端口被占用：不打开浏览器，报错退出。
- 非 Windows：`make ci` 通过且不触发自动打开（单测保证）。
- 文档同步：`docs/DEPLOY.md`、`README.md`。

## 九、已知边界

- 仅 Windows 自动打开浏览器；macOS/Linux 保持现状。
- 不实现单实例、托盘、服务化、开机自启。
- 无默认账号密码；空库必须经"首次初始化"页创建超管。
- 方案 A 依赖浏览器支持 ES Modules 与 `history.replaceState`（现管理后台已依赖）。

## 十、验收结论（2026-12-29）

- 自动化：`lib/easyadmin` 新增 `apps/system/desktop_test.go`（票据签发/单次使用/过期/最早超管/接口回环与 Origin 校验/审计）与 `ready_test.go`（监听就绪回调只触发一次）；`cmd/sitecreator/desktop_test.go`（URL 组装、运行目录判定、3 秒后打开浏览器、有票/无票分支）；`webui/_test/cases_core.js` 新增 fragment 票据解析与清除断言。`cd lib/easyadmin && go test ./...` 全绿；`go test ./cmd/sitecreator/...` 全绿；`webui/_test` 浏览器测试 53/53 通过；Linux 交叉编译通过。
- 实机（Windows，独立目录仅 `sitecreator.exe` + `data/`，从 `C:\Windows\Temp` 启动）：stderr 打印 `运行目录: <独立目录>`；监听就绪 3 秒后日志 `已在系统默认浏览器打开管理后台 url=http://127.0.0.1:19527/ desktop_login=true`；浏览器自动进入后台，`POST /api/auth/desktop-login` 返回 200，`sys_audit_log` 新增 `auth.desktop_login=success`，`sys_session` 新增 1 条。
- 空库（删除 `easyadmin.db`）：`/api/meta initialized=false`，日志 `desktop_login=false`，浏览器打开首页显示“首次初始化”页。
- 端口 19527 被占用：进程以退出码 1 退出，未触发打开浏览器。
- 真实 `bin/` 目录（`0.0.0.0:19527` 监听）从其它工作目录启动：`运行目录: D:\projects\sitecreator\bin`，打开 `http://127.0.0.1:19527/`，票据换会话成功并写审计。
