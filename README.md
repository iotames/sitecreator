# SiteCreator

> **Agent-driven Digital Experience Engineering Platform（智能体驱动的数字体验工程平台）**：通过受治理的智能体协作，工程化地发现、设计、构建、交付和持续演进各类数字体验。

SiteCreator 不是只能生成企业官网的工具，也不是试图用一个万能 Schema 表达所有业务的通用低代码平台。它提供一套可复用的数字体验工程体系。网站只是交付形态之一；产品目录、客户门户、知识库、活动体验、工作流应用、数据体验、嵌入式界面和 API 产品同样属于平台范围。

## 当前状态

当前项目状态、能力清单、验证证据、未完成边界与工作交接统一维护在 [项目状态](docs/STATUS.md)；功能验收事实见 [功能验收台账](docs/plan/FEATURE_ACCEPTANCE.md)。

## 产品模型

- **平台核心**：项目/工作区管理、Agent 执行、证据发现、Experience Blueprint、内容与素材、运行时交付、集成、质量门禁、发行和运维。
- **Experience Kind**：内容网站、品牌体验、产品目录、电商 Storefront、客户/合作伙伴门户、知识库、文档站、营销活动、社区、数据体验、工作流体验、嵌入式体验和 API 体验。
- **Capability Pack**：搜索、结构化内容、表单、身份、国际化、工作流、分析等可复用能力。
- **Solution Pack**：面向某行业或场景的能力、领域模型、模板和工作流组合。Solution Pack 不是平台分叉。

首个完整实战案例为 Jianye Textiles 的 B2B 面料发现与询盘体验，覆盖品牌内容、产品目录、服装应用指南、供应链说明、编辑内容以及寄样/询盘流程。公开参考站未显示购物车、在线支付或订单管理，因此不擅自推定存在这些能力。

## 技术与运行时基线

- **Go** 负责静态控制面：应用服务、授权、数据访问、Agent 生命周期、任务编排、安全和发行控制。
- **HTML、CSS、原生 JavaScript ES Modules** 负责动态展示与编辑；正常编辑和预览不依赖 npm、Node.js、Bundler、Transpiler 或前端产物生成。
- **Go html/template** 负责 SEO 关键页面的服务端渲染；模板从受控目录运行时加载。开发预览可在保存后刷新缓存，无需重新编译 Go 二进制或通常意义上的重启进程。
- **结构化内容和 Blueprint** 使用带版本的 JSON 契约，并在边界进行 JSON Schema 校验。
- **EasyAdmin** 作为管理后台与通用基础设施，以独立仓库克隆在 `lib/easyadmin`，通过 `make lib` 持续跟随远程 `main` 最新；父仓库用 `lib.lock` 记录同步基线。

镜像模板由参考站点 DOM 离线转换而来：构建时已移除全部源站脚本、noscript 与内联事件处理器，资源改写为本地文件，交互只由自带的 `static/js/mirror.js` 提供；运行时不会执行参考站点的 JavaScript。CMS 编辑只改变文本块的值与翻译，渲染时做 HTML 转义。可视化装修页的预览直接复用公开站点 Renderer，仅在预览响应里插入文本块定位注释并剥离 `<script>`；后续结构化编辑器修改的是页面文档、区块、内容和主题数据，编辑预览与正式发布必须使用同一套渲染器和组件契约。

## 快速开始

前置：Go 1.26.0（见 `go.mod`）；`make` 目标需 POSIX shell（Linux / macOS / Git Bash）。克隆父仓库后执行 `make lib` 获取 EasyAdmin 及其嵌套依赖，再构建并从 `bin/` 运行：

```bash
git clone https://github.com/iotames/sitecreator.git
cd sitecreator
make lib              # 克隆或更新 lib/easyadmin 及嵌套子模块，刷新 lib.lock
make build            # Linux / macOS 产出 bin/sitecreator；Windows 产出 bin/sitecreator.exe
cd bin
./sitecreator          # Linux / macOS；Windows Git Bash 用 ./sitecreator.exe
```

Windows PowerShell 不装 make 时的等价命令：

```powershell
git clone https://github.com/iotames/easyadmin.git lib\easyadmin
git -C lib\easyadmin submodule update --init --recursive
go build -trimpath -o bin\sitecreator.exe .\cmd\sitecreator
cd bin
.\sitecreator.exe
```

`make lib` 会将 `lib/easyadmin` 克隆或拉取到远程最新 `main`，同步其嵌套子模块，并刷新 `lib.lock`。其余 Go 依赖由 `go build` 自动下载，也可在根目录先执行 `go mod download`。

运行目录：开发态（源码仓库内）固定为 `bin/`，从仓库内任意目录启动（`bin\sitecreator.exe` 或 `go run ./cmd/sitecreator`）都会先切换到 `bin/`；产品运行态（可执行文件不在源码仓库内）一律以可执行文件所在目录为运行目录，不看启动时的工作目录。启动时会在 stderr 打印 `运行目录: ...`，`.env`、`data/` 等相对路径均相对运行目录解析。

独立目录运行：把 `sitecreator.exe` 与完整的 `data/`（含 `data/easyadmin.db` 与 `data/sites/jianyetextiles/` 站点资源包）放到同一目录，双击 exe 即可；`.env` / `default.env` 首次启动自动生成。Windows 下管理后台与公开站点等全部监听端口启动成功后，会立即用系统默认浏览器打开管理后台（监听 `0.0.0.0` 时地址取 `127.0.0.1`）：已有启用中的超级管理员时凭一次性本机票据直接进入后台，空库则进入“首次初始化”页；非 Windows 不自动打开。

首次启动前必须单独准备站点资源包 `bin/data/sites/jianyetextiles/`（源码仓库不含，属于本地运行数据）：从已有部署复制整个目录，或用下文 `python tools/mirror/build.py` 重建；至少含 `runtime-manifest.json`、`templates/`、`content/site.json`、`content/pages.json`、`static/`，`dist/` 可省略。数据库不用手工建：首次启动自动创建 `bin/data/easyadmin.db`，把 `content/*.json` 中不存在的站点和页面灌入（已有页面不覆盖）；已有快照或整库则用 `sitecreator import` / 直接复制 `data/easyadmin.db`，详见 [部署与运维](docs/DEPLOY.md)。`.env` 与 `default.env` 也在首次启动时于 `bin/` 自动生成。

以下采集、分析、生成与内容命令均在 `bin/` 目录执行（`go run ../cmd/sitecreator` 用于运行最新源码，也可直接使用 `.\sitecreator.exe`）。启动后：

- 管理后台：<http://127.0.0.1:19527>；首次访问按页面引导创建管理员账号，之后从并列菜单进入：“SiteCreator / 站点装修”（`/sitecreator/cms`，视图模板与全局）或“SiteCreator / 数据管理”（`/sitecreator/data`，内容数据）；旧地址 `/sitecreator/cms/visual` 自动跳转到页面装修域。
- 智能助手：工作台「智能助手」标签（`/sitecreator/cms?tab=agent`），需要本机已安装且在 PATH 中可用的 `codex` CLI（`codex --version` 可探测）；服务通过子进程调用，无需重新编译 Go 二进制。
- 公开仿站：<http://127.0.0.1:19528>。
- CMS 相关配置项：`SITECREATOR_SITE_DIR`（默认 `data/sites/jianyetextiles`，相对 `bin/`）、`SITECREATOR_SITE_KEY`（默认 `jianyetextiles`）、`SITECREATOR_SITE_LISTEN`（默认 `127.0.0.1:19528`），修改后需重启；`SITECREATOR_RELEASE_APPROVAL`（默认 `false`，`true` 才启用发布审批流程）与 `SITECREATOR_ENABLED_LOCALES`（默认 `en-US`，当前仅支持 `en-US`/`zh-CN`）支持热更新。启动时 EasyAdmin 会在运行目录 `bin/` 生成 `.env` 与 `default.env`：`default.env` 覆盖全部已注册配置项的默认值，`.env` 保存本地覆盖值；也可用 `EASYADMIN_CONFIG` 指定额外配置文件。二者是本地运行产物，不提交到仓库。

参考站点采集（浏览器渲染，可选代理）：

```bash
go run ../cmd/sitecreator capture https://jianyetextiles.com/ \
  --render --proxy http://127.0.0.1:7897 \
  --out data/captures/jianyetextiles \
  --max-pages 20 --max-depth 2 --max-assets 600
```

输出 `manifest.json` 以及 `raw/pages`、`raw/assets/{css,js,images,icons,fonts,other}`。默认使用 HTTP 采集；依赖 JS 渲染的站点加 `--render`。直连不稳定时可显式指定 `--proxy`。

结构分析并生成 Blueprint：

```bash
go run ../cmd/sitecreator analyze data/captures/jianyetextiles \
  --project jianyetextiles --name "Jianye Textiles"
```

输出 `analysis.json` 与 `blueprint.json`。分析器只读取已落盘 HTML/CSS，不执行参考站点 JavaScript，不提交参考表单。

生成独立免编译站点实例与静态预览：

```bash
go run ../cmd/sitecreator generate data/captures/jianyetextiles \
  --out data/sites/jianyetextiles \
  --project jianyetextiles --name "Jianye Textiles"
```

输出 `runtime-manifest.json`、`templates/`、`content/`、`static/` 与 `dist/`。模板使用 Go `html/template`，样式为普通 CSS，交互为原生 ESM，无需 npm、Node.js 或前端打包。

当前 Jianye 仿站实例改用镜像构建脚本产出（`capture → analyze → generate` 链路保留为 P2 基线与通用站点实例生成路径）。`tools/mirror/build.py` 是 Jianye 试点专用脚本，硬编码了目标站点、代理和页面排除规则，不是平台通用采集器；通用能力见 `capture` / `analyze` / `generate` 子命令。

```bash
python tools/mirror/build.py
# 仅调试某些路由
python tools/mirror/build.py --only /,/about-us-3
```

脚本依赖 Python 3.11+、`playwright`、`lxml`、`requests` 与本机 Microsoft Edge，默认经 `http://127.0.0.1:7897` 代理访问 `https://jianyetextiles.com/`。产出 `templates/mirror/*.html`、`static/source/**`、`content/pages.json`、`content/site.json`、`content/assets.json` 与带 `mirror_templates` 的 `runtime-manifest.json`；重复执行会保留 CMS 中已保存的文本修改，规则见 `tools/mirror/README.md`。

注意：CMS 首次灌库只补齐不存在的页面（`INSERT OR IGNORE`），不会覆盖已存在的页面文档。镜像内容基线重建（文本块结构变化）后，需要清空 `sc_cms_*` 表（或删除运行目录下的 `data/easyadmin.db`，即 `bin/data/easyadmin.db`）再重启服务，让 CMS 重新灌入 `pages.json` / `site.json`。

## 内容备份与恢复

把数据库中的当前站点和页面文档导出为可版本化的 JSON 快照，或从快照恢复：

```bash
# 默认输出到 data/backups/<project>-<UTC时间>.json
go run ../cmd/sitecreator export --project jianyetextiles --out data/backups/jianyetextiles-content.json

# 导入到空项目，或加 --replace 覆盖已有当前内容；同时同步 content/ 并重建 dist/
go run ../cmd/sitecreator import \
  --from data/backups/jianyetextiles-content.json \
  --site-dir data/sites/jianyetextiles --replace
```

快照只含当前站点与页面内容，不含账号、审计、修订历史和媒体文件；完整备份方式、运行所需文件清单、端口配置和部署步骤见 [部署与运维](docs/DEPLOY.md)。

CMS API 与权限边界见 [API 契约](docs/API.md)；镜像采集脚本见 `tools/mirror/`。

## 验证

```bash
make lib
make ci
```

本地和 GitHub Actions 使用同一条 `make ci` 完整质量门禁，覆盖 gofmt、Go 模块元数据与校验和、测试、Race Detector、vet、生产构建和提交差异空白检查。前端不需要构建工具链；`lib/` 下的可复用 Go 服务属于独立嵌套模块，由根仓库 CI 分别验证。

## 工程文档

- [部署与运维](docs/DEPLOY.md)
- [项目状态](docs/STATUS.md)
- [功能验收台账](docs/plan/FEATURE_ACCEPTANCE.md)
- [产品与架构](docs/ARCHITECTURE.md)
- [Experience 能力模型](docs/EXPERIENCE_CAPABILITY_MODEL.md)
- [数据模型](docs/DATA_MODEL.md)
- [Agent 工程契约](docs/AGENT_ENGINEERING.md)
- [API 契约](docs/API.md)
- [标准与互操作基线](docs/STANDARDS.md)
- [数字体验质量模型](docs/QUALITY_MODEL.md)
- [路线图](docs/ROADMAP.md)
- [CI/CD 工程契约](docs/CI_CD.md)
- [Jianye 参考网站审计](docs/case-studies/jianye-textiles/REFERENCE_AUDIT.md)
- [Agent 工程规则](AGENTS.md)
- [计划目录工作宪法](docs/plan/README.md)
- [代码审查与质量控制规范](docs/plan/REVIEW.md)
- [平台总体设计方案](docs/plan/SITECREATOR_DESIGN_PLAN.md)
