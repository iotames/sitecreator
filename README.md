# SiteCreator

> **Agent-driven Digital Experience Engineering Platform（智能体驱动的数字体验工程平台）**：通过受治理的智能体协作，工程化地发现、设计、构建、交付和持续演进各类数字体验。

SiteCreator 不是只能生成企业官网的工具，也不是试图用一个万能 Schema 表达所有业务的通用低代码平台。它提供一套可复用的数字体验工程体系。网站只是交付形态之一；产品目录、客户门户、知识库、活动体验、工作流应用、数据体验、嵌入式界面和 API 产品同样属于平台范围。

## 当前项目状态

P0 平台基础、P1 Agent Runtime 初始实现和 P2 的采集/分析/站点实例链路已进入 `main`。现已补齐 Jianye 试点的本地 CMS 闭环（当前运行实例 60 条路由，仅启用 `en-US` / `zh-CN` 双语）：

- `lib/rendering` 支持从站点实例加载内容、按 CMS 内容渲染并原子导出 `site.json`、`pages.json`、`runtime-manifest.json`、派生集合与 `dist/` 静态预览；
- `apps/cms` 与 `internal/cmsstore` 提供 SQLite 内容存储、页面/站点版本历史与恢复、乐观并发控制、受权限保护的 HTTP API，以及 `127.0.0.1:19528` 公开仿站运行时；
- `apps/webui` 在 EasyAdmin 中提供“SiteCreator / 站点内容管理”页面，支持页面列表、区块与卡片/按钮编辑、完整 JSON 编辑、版本恢复，以及站点名称、默认语言、启用语言与导航设置；
- 保存内容后写入数据库，并同步更新站点内容文件、静态预览与公开仿站，无需重启进程。

仍未完成：P1 的生产级权限与审批适配器、真实模型执行器、项目级认证入口和 MCP；P4 的完整内容类型、素材权利/来源和本地化工作流；P5 的独立组件注册表与完整可视化编辑能力；P6 的不可变 Release、发布与回滚；P7 的 Solution Pack。请勿将本地 CMS 闭环等同于整个平台生命周期已经验收。

接手工作必须以仓库文档为准，而不是依赖聊天记录：

1. [当前状态](docs/STATUS.md)
2. [功能验收台账](docs/plan/FEATURE_ACCEPTANCE.md)
3. [执行 TODO](docs/plan/TODO.md)
4. [计划目录工作宪法](docs/plan/README.md)
5. [代码审查与质量控制规范](docs/plan/REVIEW.md)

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

可视化编辑器修改的是结构化页面、区块、内容和主题数据。它不执行从参考网站抓取的任意 HTML/JavaScript。编辑预览与正式发布必须使用同一套渲染器和组件契约。

## 快速开始

克隆父仓库后执行 `make lib`，获取 EasyAdmin 及其嵌套依赖：

```bash
git clone https://github.com/iotames/sitecreator.git
cd sitecreator
make lib
go run ./cmd/sitecreator --listen 127.0.0.1:19527 --data-dir data
```

`make lib` 会将 `lib/easyadmin` 克隆或拉取到远程最新 `main`，同步其嵌套子模块，并刷新 `lib.lock`。

CMS 启动时要求站点实例目录存在 `runtime-manifest.json`；首次运行前先执行下面的采集、分析、生成步骤，默认输出到 `data/sites/jianyetextiles`。启动后：

- 管理后台：<http://127.0.0.1:19527>；首次访问按页面引导创建管理员账号，之后从“SiteCreator / 站点内容管理”进入 CMS。
- 公开仿站：<http://127.0.0.1:19528>。
- CMS 相关配置项：`SITECREATOR_SITE_DIR`（默认 `data/sites/jianyetextiles`）、`SITECREATOR_SITE_KEY`（默认 `jianyetextiles`）、`SITECREATOR_SITE_LISTEN`（默认 `127.0.0.1:19528`）；修改后需重启。EasyAdmin 会在工作目录生成 `.env` 与 `default.env`，二者是本地运行产物，不提交到仓库。

参考站点采集（浏览器渲染，可选代理）：

```bash
go run ./cmd/sitecreator capture https://jianyetextiles.com/ \
  --render --proxy http://127.0.0.1:7897 \
  --out data/captures/jianyetextiles \
  --max-pages 20 --max-depth 2 --max-assets 600
```

输出 `manifest.json` 以及 `raw/pages`、`raw/assets/{css,js,images,icons,fonts,other}`。默认使用 HTTP 采集；依赖 JS 渲染的站点加 `--render`。直连不稳定时可显式指定 `--proxy`。

结构分析并生成 Blueprint：

```bash
go run ./cmd/sitecreator analyze data/captures/jianyetextiles \
  --project jianyetextiles --name "Jianye Textiles"
```

输出 `analysis.json` 与 `blueprint.json`。分析器只读取已落盘 HTML/CSS，不执行参考站点 JavaScript，不提交参考表单。

生成独立免编译站点实例与静态预览：

```bash
go run ./cmd/sitecreator generate data/captures/jianyetextiles \
  --out data/sites/jianyetextiles \
  --project jianyetextiles --name "Jianye Textiles"
```

输出 `runtime-manifest.json`、`templates/`、`content/`、`static/` 与 `dist/`。模板使用 Go `html/template`，样式为普通 CSS，交互为原生 ESM，无需 npm、Node.js 或前端打包。

当前二进制包含平台基础、Agent 领域契约、持久化与工具分发基础设施、参考站点采集器、结构分析与 Blueprint 初版、独立站点实例生成、EasyAdmin CMS 内容管理、版本历史/恢复、原生 ESM 编辑页面和公开仿站运行时。CMS API 与权限边界见 [API 契约](docs/API.md)。

## 验证

```bash
make lib
make ci
```

本地和 GitHub Actions 使用同一条 `make ci` 完整质量门禁，覆盖 gofmt、Go 模块元数据与校验和、测试、Race Detector、vet、生产构建和提交差异空白检查。独立 lint 矩阵覆盖根模块、`lib/agent`、`lib/analysis`、`lib/capture`、`lib/experience` 和 `lib/rendering`；CI 会拉取 EasyAdmin 最新 `main`。

前端不需要构建工具链。`lib/` 下的可复用 Go 服务属于独立嵌套模块，由根仓库 CI 分别验证。

针对 CMS 的聚焦测试：

```bash
go test ./internal/cmsstore ./apps/cms
Push-Location lib/rendering; go test ./...; Pop-Location
```

## 工程文档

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
- [SiteCreator 分期计划索引](docs/plan/SITECREATOR_PLAN_INDEX.md)
