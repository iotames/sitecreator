# SiteCreator

> **Agent-driven Digital Experience Engineering Platform（智能体驱动的数字体验工程平台）**：通过受治理的智能体协作，工程化地发现、设计、构建、交付和持续演进各类数字体验。

SiteCreator 不是只能生成企业官网的工具，也不是试图用一个万能 Schema 表达所有业务的通用低代码平台。它提供一套可复用的数字体验工程体系。网站只是交付形态之一；产品目录、客户门户、知识库、活动体验、工作流应用、数据体验、嵌入式界面和 API 产品同样属于平台范围。

## 当前项目状态

P0 平台基础已合并到 `main`。首个 P1 Agent Runtime 基础实现也已随 [PR #1](https://github.com/iotames/sitecreator/pull/1) 合入主分支，合并提交为 `4526848ccaa90e56c763be1cb44233df67db7ccd`。

P2 首条可验证链路的初版已直接合入 `main`，合并提交为 `d3437836efa0a422f570425d2bdad873f6a81701`：参考站点采集（`lib/capture`）、结构分析与 Blueprint 初版（`lib/analysis`）、独立免编译站点实例与静态预览（`lib/rendering`）。Jianye 案例已跑通 20 页采集、72 个区块分析和 20 条路由预览；EasyAdmin CMS 接入、内容 Revision、模板热重载、可视化编辑器、质量发布与回滚尚未实现。

P1 仍在进行中：真实模型执行器、生产权限与审批适配器、真实 EasyAdmin PersistedCenter/SQLite 故障恢复验收、受保护的项目级任务提交入口及 MCP 适配尚未完成。请勿将基础实现或 CI 通过等同于整个 Agent 生命周期已经验收。

接手工作必须以仓库文档为准，而不是依赖聊天记录：

1. [环境切换交接记录](docs/HANDOFF.md)
2. [当前状态](docs/STATUS.md)
3. [功能验收台账](docs/plan/FEATURE_ACCEPTANCE.md)
4. [分支与 PR 台账](docs/BRANCHES.md)
5. [工作日志](docs/WORK_LOG.md)
6. [执行 TODO](docs/plan/TODO.md)
7. [计划目录工作宪法](docs/plan/README.md)
8. [代码审查与质量控制规范](docs/plan/REVIEW.md)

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
go run ./cmd/sitecreator
```

`make lib` 会将 `lib/easyadmin` 克隆或拉取到远程最新 `main`，同步其嵌套子模块，并刷新 `lib.lock`。

默认管理地址沿用 EasyAdmin：<http://127.0.0.1:19527>。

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

当前已实现的只读接口：

- `GET /api/sitecreator/factory/status`
- `GET /api/sitecreator/agent/tools`
- `GET /api/sitecreator/agent/executors`
- `GET /api/sitecreator/experience/kinds`

当前二进制包含平台基础、Agent 领域契约、持久化与工具分发基础设施、参考站点采集器（HTTP 与浏览器渲染）、结构分析与 Blueprint 初版、独立站点实例生成与静态预览。尚未接入 EasyAdmin CMS 内容编辑、模板开发热重载、可视化编辑器、生产发布与回滚系统。

## 验证

```bash
make lib
make ci
```

本地和 GitHub Actions 使用同一条 `make ci` 完整质量门禁，覆盖 gofmt、Go 模块元数据与校验和、测试、Race Detector、vet、生产构建和提交差异空白检查。独立 lint 矩阵覆盖根模块、`lib/agent`、`lib/analysis`、`lib/capture`、`lib/experience` 和 `lib/rendering`；CI 会拉取 EasyAdmin 最新 `main`。

前端不需要构建工具链。`lib/` 下的可复用 Go 服务属于独立嵌套模块，由根仓库 CI 分别验证。

## 工程文档

- [项目状态](docs/STATUS.md)
- [功能验收台账](docs/plan/FEATURE_ACCEPTANCE.md)
- [分支与 PR 台账](docs/BRANCHES.md)
- [工作日志](docs/WORK_LOG.md)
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
