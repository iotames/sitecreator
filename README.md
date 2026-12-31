# SiteCreator

> **Agent-driven Digital Experience Engineering Platform（智能体驱动的数字体验工程平台）**：通过受治理的智能体协作，工程化地发现、设计、构建、交付和持续演进各类数字体验。

SiteCreator 不是只能生成企业官网的工具，也不是试图用一个万能 Schema 表达所有业务的通用低代码平台。它提供一套可复用的数字体验工程体系。网站只是交付形态之一；产品目录、客户门户、知识库、活动体验、工作流应用、数据体验、嵌入式界面和 API 产品同样属于平台范围。

## 当前项目状态

P0 平台基础、P1 Agent Runtime 与 P2 Discovery（均已验收归档至 `docs/done/`）已进入 `main`。现已补齐 Jianye 试点的本地 CMS 闭环（当前运行实例 64 条路由，默认仅启用 `en-US` 单语言；中英双语能力保留，可通过 `SITECREATOR_ENABLED_LOCALES` 开启 `zh-CN`）：

- `tools/mirror/build.py` 用无头 Edge 经本机代理渲染参考站点，把每个路由的 DOM、CSS、图片和字体镜像到本地（`static/source/**`），剥离源站脚本与第三方组件，并把可见文本替换为 CMS 可编辑的文本块占位标记（页面 3439 条 + 页头/页脚全局 45 条）；
- `lib/rendering` 支持镜像模板渲染（按语言替换文本块、缺失翻译回退默认语言、切换 `html lang`、本地化站内链接、注入语言切换器），同时保留 Go 模板渲染、内容导入/导出与 `dist/` 静态预览；
- `apps/cms` 与 `internal/cmsstore` 提供 SQLite 内容存储、页面/站点版本历史与恢复、乐观并发控制、受权限保护的 HTTP API，以及 `127.0.0.1:19528` 公开仿站运行时；
- 来源登记与证据：`lib/discovery`、`internal/discoverystore` 与 `apps/factory` 提供项目级来源规范化（禁止 URL 内嵌凭证、拒绝本机/私网地址、固化 allowed_hosts 与采集限额）、SQLite 持久化、受权限保护的 `/api/sitecreator/projects/{project}/sources` 接口，以及不可变 Capture/Asset/Finding/CrawlEdge 证据存储（EasyAdmin Storage 按 SHA-256 内容寻址、保留期/法律保全/引用保护）和文档、仓库快照、OpenAPI/JSON Schema、数据集多源适配器；
- `apps/webui` 在 EasyAdmin 中提供两个并列后台菜单：“站点装修”（`/sitecreator/cms`，旧入口 `/sitecreator/cms/visual` 302 跳转）负责视图模板层，顶部按“页面装修 / 品牌与全局 / 素材库 / 站点设置 / 智能助手”组织；“数据管理”（`/sitecreator/data`）负责结构化内容层。页面装修支持可视化 / 结构 / 表单 / JSON 四模式共用草稿、保存编排与 409 冲突提示，支持 64 页搜索、镜像文案、页头/页脚、版本恢复、修订对比与站点设置；
- 结构化数据管理：并列菜单“数据管理”（`/sitecreator/data`）按“产品 / 产品分类 / 文章 / 单页”四个集合管理条目，产品列表带缩略图、关键词搜索与正式分页（默认 12 条/页，可切 24/48，显示总条数与总页数），可编辑标题、摘要及产品 Composition/Weight/Width 等结构化字段，并支持新建与删除（单页与导航引用条目受保护）；数据层与视图模板层共用同一份页面记录但入口分离，页面装修“结构化内容 →”跳转数据管理并定位当前条目，数据条目可跳回站点装修；
- 集合模板层（商品/分类/文章共用模板）：页面装修右侧面板显示“<集合>模板 · N 页共用”，可停用/恢复模板区块（影响全部成员页，其他集合不受影响）、编辑模板共享文案（按原文摘要跨页聚合，单页修改自动成为本页覆盖，恢复原文重新跟随模板）；所有商品套用同一套商品详情模板，商品名称/规格等数据字段不进入模板共享文案；公开站、预览与 `dist/` 共用同一渲染器；
- 可视化装修用与公开站点相同的 Renderer 做实时预览（预览插入文本块定位注释与图片槽位标记、剥离脚本并加 CSP），点击文字即可修改页面/全站文案、中文翻译与 SEO 标题摘要，点击图片即可识别槽位并替换或恢复原图；草稿即时回显，支持 1440/768/390 视口、内链切页、放弃修改与 409 冲突提示，保存沿用乐观锁并同步公开站点与 `dist/`；
- 结构化页面编辑（`composition`）：内置 Component/Section Registry 由组合根注入 `apps/cms`，`GET /api/sitecreator/cms/components` 发布组件目录；页面“结构”模式支持 Section/组件树、Slot 子组件、JSON Schema 属性面板、素材与页面引用；保存时服务端校验未知组件/非法属性（422），公开站、预览与 `dist/` 共用组合渲染路径并注入 `design_tokens` CSS 变量；站点设置可结构化编辑主题令牌；
- 资产槽位与品牌套装：镜像模板中的图片引用（`<img src/srcset>`、`<link rel="icon">`、内联 `url()`）自动扫描为槽位，绑定素材后公开站点、预览与 `dist/` 同步生效；`brand:logo` / `brand:favicon` 一次替换全站（64 页 192 处 Logo 与 64 处 Favicon）；素材库支持 PNG/JPEG/WebP/GIF（≤ 8 MB）上传、SHA-256 内容寻址去重、引用计数与被引用删除保护（409）；页面装修与品牌与全局共用同一个素材选择器：服务端搜索（文件名/素材编号）、全部/已使用/未使用筛选、最近上传/文件名/大小排序、每页 24 条加载更多、方向键 + Enter 键盘选择、当前素材高亮，并可在选择器内直接上传新图片（上传后自动入素材库并选中）；
- `sitecreator export` / `sitecreator import` 提供 CMS 当前内容与 JSON 快照之间的导出和导入，用于内容版本化、迁移和备份恢复；
- 保存内容后写入数据库，并同步更新站点内容文件、静态预览与公开仿站，无需重启进程；默认 `SITECREATOR_RELEASE_APPROVAL=false` 时保存草稿即时生效，“发布与审批”标签隐藏，设为 `true` 后才走不可变 Release + 人工审批/发布/回滚流程。
- 智能助手（Codex 对话）：站点装修工作台「智能助手」（`/sitecreator/cms?tab=agent`）。管理员用自然语言描述修改需求，服务端调用系统中已安装的 `codex` CLI（`codex exec --json`，工作根为 `data/`，`workspace-write` 沙箱）直接修改站点模板（`templates/**`）、静态资源与脚本（`static/**`），并通过 `sitecreator export` / `import` 修改 CMS 内容并同步公开站；运行使用进程内单并发槽，运行前保存站点文件与 CMS 快照，界面展示事件时间线、变更清单和最终回复，支持取消运行与一键回滚本次的文件与 CMS 改动。未安装 `codex` 或调用失败时界面给出原因，不影响其他域。

仍未完成/工程边界：P1/P2 已验收归档，仅剩工程边界（P1 人类审批入口随首批受门禁 Tool 提供；P2 定时巡检/远程拉取未接入）。P3/P4/P5/P6/P7 的领域能力均已接入 SQLite Repository/HTTP API 并由组合根装配并验收归档：P3 仍无 Blueprint WebUI；P4 仍无 Content Type 自定义字段 WebUI、批量操作与集合关系筛选；P5 仍余完整 WCAG 2.2 AA 人工审查、拖拽排序与 Jianye 生产发布；P6 仍无质量/Release WebUI，真实 Jianye 基线与 Production 发布需人工授权，Connector/Webhook 延期；P7 仍无 Pack 管理 WebUI，第二种 Experience 通用性验证因无真实第二站点需求延期（详见 `docs/done/P7_SOLUTION_PACKS_DESIGN_PLAN.md`）。请勿将本地 CMS 闭环等同于整个平台生命周期已经验收。

接手工作必须以仓库文档为准，而不是依赖聊天记录：

1. [当前状态](docs/STATUS.md)
2. [功能验收台账](docs/plan/FEATURE_ACCEPTANCE.md)
3. [计划目录工作宪法](docs/plan/README.md)
4. [代码审查与质量控制规范](docs/plan/REVIEW.md)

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

- 管理后台：<http://127.0.0.1:19527>；首次访问按页面引导创建管理员账号，之后从并列菜单进入：“SiteCreator / 站点装修”（`/sitecreator/cms`，视图模板与全局）或“SiteCreator / 数据管理”（`/sitecreator/data`，结构化内容）；旧地址 `/sitecreator/cms/visual` 自动跳转到页面装修域。
- Windows 自动打开浏览器：管理后台与公开站点等全部监听端口就绪后立即打开默认浏览器；已初始化（存在启用超管）时凭一次性本机登录票据直接进入后台，未初始化时显示“首次初始化”页；监听失败（如端口被占用）不打开。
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

当前二进制包含平台基础、Agent 领域契约、持久化与工具分发基础设施、参考站点采集器、结构分析与 Blueprint 初版、独立站点实例生成、镜像模板渲染、EasyAdmin CMS 内容管理、版本历史/恢复、内容快照导出/导入、原生 ESM 编辑页面、管理后台 Codex 智能助手（自然语言修改站点模板/静态资源与 CMS 内容，支持快照回滚）和公开仿站运行时；镜像采集脚本在 `tools/mirror/`。CMS API 与权限边界见 [API 契约](docs/API.md)。

## 验证

```bash
make lib
make ci
```

本地和 GitHub Actions 使用同一条 `make ci` 完整质量门禁，覆盖 gofmt、Go 模块元数据与校验和、测试、Race Detector、vet、生产构建和提交差异空白检查。独立 lint 矩阵覆盖根模块、`lib/agent`、`lib/analysis`、`lib/capture`、`lib/codexcli`、`lib/experience` 和 `lib/rendering`；CI 会拉取 EasyAdmin 最新 `main`。

前端不需要构建工具链。`lib/` 下的可复用 Go 服务属于独立嵌套模块，由根仓库 CI 分别验证。

针对 CMS 的聚焦测试：

```bash
go test ./internal/cmsstore ./apps/cms
Push-Location lib/rendering; go test ./...; Pop-Location
```

针对管理后台智能助手的聚焦测试：

```bash
go test ./apps/agentchat ./internal/agentchatstore
Push-Location lib/codexcli; go test ./...; Pop-Location
```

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
