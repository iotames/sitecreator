# SiteCreator 部署与运维

本文说明如何部署当前 Jianye 仿站（EasyAdmin 管理后台 + CMS + 公开站点运行时），以及运行所需的文件、数据、配置、备份和更新方式。仓库根目录只放源码；`bin/`（二进制、`.env`、`default.env`、`data/`、`tmp/`）是仓库开发布局下的唯一运行目录，均为本地产物，不进入 Git。

## 一、部署形态

- 运行产物是一个 Go 进程 `sitecreator`（Windows 为 `sitecreator.exe`），同时提供 EasyAdmin 管理后台、SiteCreator CMS 和公开仿站 HTTP 服务，数据默认存 SQLite。
- 管理后台与 CMS API 默认监听 `127.0.0.1:19527`，公开仿站默认监听 `127.0.0.1:19528`。对公网提供服务时放在带 TLS 的反向代理之后，不要直接暴露管理后台。
- 管理后台的 WebUI 与 EasyAdmin 页面资源已内嵌在二进制中；公开站点的模板与静态资源由站点目录提供。运行不需要 Node.js、npm、Python、Edge 或源码目录。
- 进程运行目录：产品运行态一律以可执行文件所在目录为运行目录（不看启动时的工作目录）；源码仓库内（开发态）固定为仓库的 `bin/`。启动时在 stderr 打印 `运行目录: ...`；`.env`、`data/` 与站点目录均相对运行目录解析。下文以运行目录 `/opt/sitecreator` 为例，Windows 下对应 `D:\sitecreator`。
- 独立目录运行（Windows 桌面形态）：目录里只有 `sitecreator.exe` 与 `data/`（含 `easyadmin.db` 与 `data/sites/<project>/` 资源包）即可，`.env` / `default.env` 首次启动自动生成。管理后台与公开站点等全部监听端口启动成功后立即用系统默认浏览器打开 `http://127.0.0.1:<端口>/`（监听 `0.0.0.0` 时取 `127.0.0.1`）：存在启用中的超级管理员时签发一次性本机登录票据（120 秒有效、仅可使用一次、只认回环来源）直接进入后台；没有超管或未初始化时打开首页（首次初始化页）。监听失败不打开；非 Windows 不自动打开。

## 二、运行需要的文件和数据

### 最小运行清单

| 路径（相对工作目录） | 必需 | 用途 | 来源 |
|---|---|---|---|
| `sitecreator`（Windows 为 `sitecreator.exe`） | 是 | 唯一可执行文件 | `make build`；Windows 建议显式执行 `go build -trimpath -o bin/sitecreator.exe ./cmd/sitecreator` |
| `.env` | 是（建议显式准备） | EasyAdmin 与 CMS 的监听地址、数据目录、DSN 等本地配置 | 首次运行会生成默认文件；生产环境应人工检查并修改，不提交 Git |
| `data/easyadmin.db` | 首次启动后需要 | SQLite：管理员、会话、CMS 当前内容与历史版本、审计、任务等 | 首次启动自动创建；空库可从站点 `content/*.json` 种子灌入，或由 `sitecreator import` 导入内容快照 |
| `data/sites/<project>/runtime-manifest.json` | 是 | 站点入口清单：路由、模板列表、镜像模板映射、内容文件位置 | `sitecreator generate`、`tools/mirror/build.py` 或已有部署复制 |
| `data/sites/<project>/templates/` | 是 | 页面模板；Jianye 仿站为 `templates/mirror/*.html`（64 个） | 同上 |
| `data/sites/<project>/content/site.json`、`content/pages.json` | 是 | 启动时由 `rendering.LoadContent` 读取，用于首次灌库和静态构建；CMS 保存或导入后会写回为数据库当前内容 | 生成脚本产出；`import` 或 CMS 保存时覆盖为数据库内容 |
| `data/sites/<project>/static/` | 是 | 公开站点 `/static/*` 资源：`static/source/**`（CSS、图片、字体等）与 `static/js/mirror.js` | 生成脚本产出或已有部署复制；Jianye 约 230 MB |
| `tmp/dist/` | 否 | 由数据库内容、模板和静态资源渲染出的静态预览/纯静态托管产物（与 `data/` 并列，默认由 `SITECREATOR_PREVIEW_DIR` 指定） | 可省略；CMS 保存、启动或 `import` 时重建，旧布局 `data/sites/<project>/dist/` 会在重建成功后清理。公开动态服务不读取 `dist/` |
| `data/sites/<project>/releases/<sha256>/` | 自动创建 | 不可变 Release 快照（`runtime-manifest.json`、`content/*.json`、`templates/`、`static/`、`release-manifest.json`）；有 active Release 时公开站点与 `/static/` 只读该快照 | 在“发布与审批”页提交发布候选时生成；发布/回滚只在 `sc_cms_release` 中切换 active 状态，可保留历史快照用于回滚 |
| `data/files/` | 自动创建 | EasyAdmin 上传文件存储目录 | 启动时自动创建；当前 Jianye 仿站未使用上传功能 |
| `data/logs/` | 否 | 文件日志目录，仅当 `EASYADMIN_LOG_TO_FILE=true` 时使用 | 启动时按配置写入；否则输出到标准输出/错误流 |

### 运行时不需要的内容

- `data/captures/`：参考站点原始采集产物，只用于分析和重建，不参与运行。
- `tools/mirror/` 及其 Python 依赖：仅用于重建 Jianye 镜像，属于构建工具，不是运行依赖。
- `lib/`、`apps/`、`internal/` 等源码：运行二进制不需要，构建时才需要（`make lib` 会拉取 `lib/easyadmin`）。
- `tmp/dist/`：公开动态站点不需要；如果直接把 `tmp/dist/` 当静态站托管，则它自身就是交付产物，仍需同时保留站点源码目录以便后续重建。

## 三、配置项

EasyAdmin 按“命令行 > 环境变量 > 活动配置文件 > `.env` > `default.env` > 代码默认值”读取配置。`EASYADMIN_CONFIG` 非空时，指定的配置文件优先级高于工作目录 `.env`；全部已注册配置项（含后注册的业务模块项）如下：

| 配置项 | 默认值 | 说明 |
|---|---|---|
| `EASYADMIN_LISTEN` | `127.0.0.1:19527` | 管理后台与 CMS API 监听地址 |
| `EASYADMIN_CONFIG` | 空 | 额外配置文件路径；空表示使用工作目录 `.env` 与 `default.env`，非空时覆盖工作目录 `.env` |
| `EASYADMIN_DATA_DIR` | `./data` | 运行数据目录；未显式覆盖 DSN 或日志文件时，默认数据库和日志路径跟随该目录 |
| `EASYADMIN_DB_DRIVER` | `sqlite` | 当前仅支持并验证 SQLite |
| `EASYADMIN_DB_DSN` | `data/easyadmin.db` | SQLite 文件路径；显式传 `--data-dir` 且 DSN 仍为默认值时会解析为 `<data-dir>/easyadmin.db` |
| `EASYADMIN_LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |
| `EASYADMIN_LOG_TO_FILE` | `false` | 是否同时写入文件日志；关闭时仅输出标准输出，开启后日志文件无法打开会启动失败 |
| `EASYADMIN_LOG_FILE` | `data/logs/easyadmin.log` | 日志文件路径；默认值跟随 `EASYADMIN_DATA_DIR` 解析为 `<data-dir>/logs/easyadmin.log`，显式配置后按原路径 |
| `EASYADMIN_LOG_MAX_SIZE` | `50` | 单个日志文件上限（MB，0 表示不限）；超限清空后继续写入，不保留历史备份 |
| `EASYADMIN_ADMIN_PASSWORD` | 空 | 非回环地址首次初始化管理员时必填，同时作为确认口令；敏感项不回显 |
| `APP_CREDENTIAL_KEY` | 空 | base64 编码的 32 字节随机值，服务器密码凭据加密用；敏感项不回显 |
| `SITECREATOR_SITE_DIR` | `data/sites/jianyetextiles` | 站点实例目录，必须存在 `runtime-manifest.json` |
| `SITECREATOR_SITE_KEY` | `jianyetextiles` | CMS 站点项目标识 |
| `SITECREATOR_SITE_LISTEN` | `127.0.0.1:19528` | 公开仿站监听地址 |
| `SITECREATOR_RELEASE_APPROVAL` | `false` | 是否启用“不可变 Release + 人工审批/发布/回滚”流程；`false` 时保存草稿即时生效，Release 写接口返回 409；支持热更新 |
| `SITECREATOR_ENABLED_LOCALES` | `en-US` | 允许启用的语言集合（逗号分隔，当前支持 `en-US`/`zh-CN`）；默认仅英文，单语言站点不渲染语言切换器；支持热更新 |
| `SITECREATOR_PREVIEW_DIR` | `tmp/dist` | 静态预览 `dist` 输出目录，相对运行目录或绝对路径；默认与 `data/` 并列，不放在 `data/` 内 |

`.env` 示例（按实际环境修改）：

```dotenv
EASYADMIN_LISTEN = "127.0.0.1:19527"
EASYADMIN_DATA_DIR = "./data"
EASYADMIN_DB_DRIVER = "sqlite"
EASYADMIN_DB_DSN = "data/easyadmin.db"
SITECREATOR_SITE_DIR = "data/sites/jianyetextiles"
SITECREATOR_SITE_KEY = "jianyetextiles"
SITECREATOR_SITE_LISTEN = "127.0.0.1:19528"
SITECREATOR_RELEASE_APPROVAL = "false"
SITECREATOR_ENABLED_LOCALES = "en-US"
SITECREATOR_PREVIEW_DIR = "tmp/dist"
```

`SITECREATOR_SITE_DIR` / `SITECREATOR_SITE_KEY` / `SITECREATOR_SITE_LISTEN` / `SITECREATOR_PREVIEW_DIR` 修改后需要重启进程生效；`SITECREATOR_RELEASE_APPROVAL` 与 `SITECREATOR_ENABLED_LOCALES` 支持热更新（语言集合变更会使工作区渲染缓存按签名失效）。启动时会把全部已注册配置项的默认值写入 `default.env`，并把缺失项追加到活动配置文件；已有值不会被覆盖，环境变量和命令行覆盖值也不会被写入文件。`.env` 可能包含环境相关路径和后续凭证，不提交到 Git。

## 四、从 git clone 到构建

在仓库根目录执行（前置：Go 1.26.0，见 `go.mod`；`make` 目标需 POSIX shell，Windows 本地在 Git Bash 中运行）：

```bash
git clone https://github.com/iotames/sitecreator.git
cd sitecreator
make lib      # 拉取 EasyAdmin 及其嵌套依赖，刷新 lib.lock
make ci       # 完整质量门禁，包含 fmt、tidy、vet、test、race、build、diff-check
make build    # 产出 bin/sitecreator（Linux/macOS）或 bin/sitecreator.exe（Windows；make 目标需 POSIX shell）
```

Windows PowerShell 不装 make 时，用等价命令取依赖再构建（Go 依赖由 `go build` 自动下载，也可先在根目录执行 `go mod download`）：

```powershell
git clone https://github.com/iotames/easyadmin.git lib\easyadmin
git -C lib\easyadmin submodule update --init --recursive
go build -trimpath -o bin\sitecreator.exe .\cmd\sitecreator
```

只构建二进制时，确保已执行 `make lib`，再运行 `go build -trimpath -o bin/sitecreator ./cmd/sitecreator`；Windows PowerShell 下用 `go build -trimpath -o bin\sitecreator.exe .\cmd\sitecreator`（先停止占用该文件的进程）。二进制已内嵌 WebUI 资源，可单独拷贝到目标机器。源码仓库开发布局下，采集、分析、生成、导入导出等命令都在 `bin/` 下执行，命令参数与配置里的相对路径均相对 `bin/` 解析。

## 五、首次部署

源码仓库不包含站点资源包与数据库，`bin/`（源码布局下的运行目录）首次启动前须具备：

1. 二进制 `sitecreator` / `sitecreator.exe`（见第四节）。
2. 站点资源包 `data/sites/jianyetextiles/`：从已有部署复制，或用 `python tools/mirror/build.py` 重建；至少含 `runtime-manifest.json`、`templates/`、`content/site.json`、`content/pages.json`、`static/`，`dist/` 可省略。缺少 `runtime-manifest.json` 时 CMS 启动报“站点目录 ... 尚未生成”。
3. 数据库 `data/easyadmin.db`：不用手工创建。首次启动自动生成，并把 `content/*.json` 中不存在的站点和页面灌入（方式 B）；需要已有内容、账号或历史时用方式 A 或 C。
4. `.env`：首次启动自动在运行目录生成 `.env` 与 `default.env`，需要改端口/路径时再编辑。

### 方式 A：用内容快照初始化（推荐）

1. 安装二进制（Linux 为 `sitecreator`，Windows 为 `sitecreator.exe`）和 `.env`，准备站点目录中的模板与静态资源：`data/sites/jianyetextiles/runtime-manifest.json`、`templates/`、`static/`。
2. 导入内容快照（会创建数据库、写入 CMS 内容、同步 `content/` 并重建 `dist/`）：

```bash
./sitecreator import \
  --from /path/to/jianyetextiles-content.json \
  --site-dir data/sites/jianyetextiles
```

3. 在工作目录启动：`./sitecreator`。
4. 首次访问 `http://127.0.0.1:19527/`，按页面引导创建管理员账号，再从并列菜单进入：“SiteCreator / 站点装修”（`/sitecreator/cms`）维护视图模板、品牌与全局、素材、站点设置与智能助手；“SiteCreator / 数据管理”（`/sitecreator/data`）维护产品、分类、文章等结构化内容。旧地址 `/sitecreator/cms/visual` 自动跳转到页面装修域。对公网开放前必须完成管理员创建并确认管理后台不可匿名写入。
5. 检查 `http://127.0.0.1:19527/` 与 `http://127.0.0.1:19528/` 均返回 200。

### 方式 B：首次由站点内容文件灌库

准备完整站点目录（含 `content/site.json`、`content/pages.json`、`runtime-manifest.json`、`templates/`、`static/`），不准备数据库。首次启动时 CMS 会把 `content/*.json` 中不存在的站点和页面写入数据库（已有页面不会覆盖），并重建 `dist/`。

### 方式 C：迁移已有完整数据（保留管理员、历史和审计）

停掉源环境服务后，复制 `data/easyadmin.db` 与整个 `data/sites/jianyetextiles/`（包括 `templates/`、`static/`、`content/`、`runtime-manifest.json`；`tmp/dist/` 可省略），复制并按需修改 `.env`，然后启动新环境。此方式保留账号、CMS 修订历史、审计和任务记录；仅导入内容快照不会迁移这些数据库表。

## 六、内容导出、导入与备份

当前提供三层备份手段，按目的选择：

| 目的 | 内容 | 命令/位置 | 是否包含账号与历史 |
|---|---|---|---|
| 内容版本化、跨环境迁移 | 当前站点文档与全部页面文档 | `sitecreator export` / `sitecreator import` | 否 |
| 站点外观与媒体备份 | `templates/`、`static/`、`content/`、`runtime-manifest.json` | 复制 `data/sites/<project>/`（`tmp/dist/` 可省略） | 否 |
| 灾难恢复 | 完整 SQLite 数据库文件 | 停服务后复制 `data/easyadmin.db`（若同目录存在 `-wal`/`-shm` 一并处理） | 是 |

### 导出内容快照

```bash
# 默认输出到 <EASYADMIN_DATA_DIR>/backups/<project>-<UTC时间>.json
./sitecreator export --project jianyetextiles

# 指定输出文件
./sitecreator export --project jianyetextiles --out data/backups/jianyetextiles-content.json
```

导出命令复用 EasyAdmin 配置，支持 `--data-dir`、`--db-driver`、`--db-dsn`、`--config`，默认读取工作目录的 `.env` 与环境变量。

`--project` 留空时，如果数据库只有一个 CMS 站点会自动选择；数据库存在多个站点时必须显式指定项目标识。

快照是单个 UTF-8 JSON 文件，Jianye 当前约 1.3 MB，包含：

- 元信息：`format`（`sitecreator.cms.snapshot`）、`format_version`（当前为 `1`）、`exported_at`、`project_key`、`site_version`；
- `site`：站点设置、语言、导航、`mirror_blocks` 等当前站点文档；
- `pages`：全部页面当前文档，包括镜像页面的 `mirror.text_blocks`。

快照不包含账号、审计、任务、修订历史、模板和媒体文件。解码时拒绝未知字段与多个 JSON 对象；导入时复用 CMS 的站点/页面校验规则（语言、文本块 key、路由重复等）。

### 导入内容快照

```bash
./sitecreator import \
  --from data/backups/jianyetextiles-content.json \
  --site-dir data/sites/jianyetextiles \
  --replace
```

语义：

- 目标项目不存在：直接导入为 v1；不需要 `--replace`。
- 目标项目已存在且未传 `--replace`：拒绝导入，数据库不变。
- 传入 `--replace`：站点和同名页面追加新版本写入，快照中不存在的当前页面被移除；页面历史版本保留（重新导入同一路由时版本号会接在历史最大版本之后）。快照本身不携带历史版本。
- 导入成功后，如果 `--site-dir` 存在 `runtime-manifest.json`（未指定时按 `SITECREATOR_SITE_DIR` 解析，来源优先级为命令行 > 环境变量 > 活动配置文件/`.env`；仍未配置时默认 `data/sites/<project>`），命令会把数据库当前内容写回 `content/`，清理并重建 `dist/`；`dist` 默认输出到与 `data/` 并列的 `tmp/dist/`（由 `SITECREATOR_PREVIEW_DIR` 配置），并清理旧布局 `data/sites/<project>/dist/`。加 `--no-preview` 可只导入数据库。
- 建议恢复时先停服务，再执行导入并重启；在线导入虽然会被公开站点在后续请求中按数据库版本感知，但与 CMS 保存并发时仍可能产生写竞争。
- 如果快照页面引用的镜像模板在目标站点目录中不存在，导入的数据库写入仍会完成，但渲染/静态重建会报错；应先把匹配版本的 `templates/` 与 `static/` 部署到位并验证。

典型备份与恢复流程：

```bash
# 备份内容；快照文件可提交到私有仓库或放入对象存储
./sitecreator export --project jianyetextiles --out data/backups/jianyetextiles-content.json

# 恢复（建议先停止服务）
./sitecreator import --from data/backups/jianyetextiles-content.json \
  --site-dir data/sites/jianyetextiles --replace
```

## 七、更新、重建与回退

- **升级程序**：替换 `sitecreator` 二进制并重启；CMS 表创建是幂等的，已有 `data/` 保持不变。升级前先执行一次内容快照与数据库备份。
- **更新内容**：通过 CMS 页面/API 修改；保存后数据库、`content/*.json` 与 `dist/` 同步更新。重启不会用旧的 `content/*.json` 覆盖数据库已有页面。
- **重建 Jianye 镜像**：`python tools/mirror/build.py` 需要 Python 3.11+、`playwright`、`lxml`、`requests`、本机 Edge 和代理，属于构建环境工具，不属于生产运行时。重复执行会保留已有 CMS 编辑值；如果文本块结构（key 集合）变化，需要先导出快照并备份，再清空 `sc_cms_*` 表或删除 `data/easyadmin.db`，重启后由新的 `content/*.json` 重新灌库。
- **回退程序**：恢复旧二进制并重启；如果旧版本不识别新写入的字段或数据，回退结构化数据时使用对应版本的完整数据库备份或内容快照。CMS 发布闭环与 P6 `apps/factory/release_http.go` 已提供不可变 Release、审批、部署与回滚能力；本机部署脚本尚未自动接管这些发布操作，当前二进制回退仍按上述流程执行。

## 八、反向代理与安全边界

- 默认监听均绑定 `127.0.0.1`。公网展示由反向代理提供 HTTPS，将公开域名转到 `127.0.0.1:19528`；管理后台限制来源 IP 或走内网/VPN。
- 如果确需修改监听地址，必须同时配置防火墙与访问控制；不要把未完成管理员初始化的管理后台暴露到公网。
- 参考站点素材的复用权利尚未确认；对外发布前需要确认图片、Logo、文章和证书的使用授权。
- 当前为单机 SQLite 架构，不支持多节点共享写入，也没有自动备份调度；生产值班需按上文自行安排快照、数据库与媒体的定期备份。

## 九、常见问题

- `数据库文件不可用`：检查 `EASYADMIN_DATA_DIR` / `EASYADMIN_DB_DSN` 是否与主程序一致；首次部署先启动主程序或用 `import` 创建数据库。
- `站点目录 ... 尚未生成` 或缺少 `runtime-manifest.json`：先准备站点实例目录，或导入时加 `--no-preview` 仅恢复数据库。
- `目标项目已有内容`：确认目标正确后再加 `--replace`；该操作会替换当前内容，但不会删除历史版本。
- 样式、图片 404：确认 `data/sites/<project>/static/source/**` 与 `static/js/mirror.js` 已复制；仅部署静态预览时确认 `tmp/dist/static/**` 完整。
- `tmp/dist/` 缺失或过期：公开动态站点不依赖它；保存任一 CMS 页面、执行不带 `--no-preview` 的 `import` 或 `sitecreator generate` 即可重建（`generate` 默认输出到 `tmp/dist/`，可用 `--preview-dir` 覆盖）。
- 浏览器没有自动打开：仅 Windows 支持自动打开；端口被占用等监听失败会直接报错退出、不会打开；管理后台与公开站点等全部监听端口启动成功后立即打开，不再固定等待。可查看 stderr 的 运行目录: ... 与 已在系统默认浏览器打开管理后台 日志，或手动访问 http://127.0.0.1:19527/（以 .env 的 EASYADMIN_LISTEN 端口为准）。
