# P2 — 参考站点采集与结构分析设计方案

状态：已实施并验收（2026-12-30）。采集内核、结构分析、Blueprint 初版、来源登记持久化、站点实例生成、不可变证据存储与多源适配器均已落地（`lib/capture`、`lib/analysis`、`lib/discovery`、`lib/discovery/adapters`、`internal/discoverystore`、`lib/rendering`）。

## 一、目标

P2 是 SiteCreator“参考站 → 站点实例”链路的第一段：给定参考网站，采集其可观察的前端内容，形成带校验和的资产清单，供智能体分析页面结构、规划前端模块与 CMS 数据结构，最终生成独立、免编译的站点模板并由 EasyAdmin 管理内容。

该能力服务所有数字体验类型，不限于企业官网；网站模板重建只是当前首个落地场景。

## 二、职责边界

P2 只负责：

1. 登记参考来源与采集参数；
2. 采集页面 HTML 与静态资源（CSS、JS、图片、字体、图标、媒体等）；
3. 生成 `manifest.json`（页面、资源、跳过原因、统计、SHA-256）；
4. 为上层结构分析提供稳定、可追溯的输入。

P2 不负责内容权利认定、Blueprint 审批、CMS 写入、发布与运行时渲染。采集器只对自身请求做必要的范围与资源约束（允许的页面域名、超时、字节数和数量上限），不承担独立安全网关职责。

## 三、采集模型

- **ReferenceSource**：`start_url`、`allowed_hosts`、采集模式与限额。
- **CaptureRun**：一次采集的清单，含 `mode`（`http` / `browser`）、`limits`、`pages`、`assets`、`skipped`、`stats`。
- **Page**：URL、最终 URL、深度、状态码、内容类型、标题、本地路径、SHA-256、大小、引用的资源。
- **Asset**：URL、类别（stylesheet/script/image/icon/font/other）、状态码、内容类型、本地路径、SHA-256、大小、引用页面、错误信息。
- **Skipped**：未采集的 URL 与明确原因（站外、超页数、超资源数、超深度等）。

输出目录：

```text
<out>/
  manifest.json
  raw/pages/*.html
  raw/assets/{css,js,images,icons,fonts,other}/
```

两种采集后端产出同一份 manifest：

- **HTTP 后端**（默认）：纯 HTTP 抓取与 CSS `@import` / `url()` 递归，适合静态站与自动化测试。
- **浏览器后端**（`--render`）：调用本机 Edge/Chrome 无头渲染，通过 CDP 获取渲染后的 DOM、网络响应体，以及通过 `Network.loadNetworkResource` 读取未自动加载的资源（字体、未命中的 `srcset` 候选等）。支持 `--proxy` 显式代理，适配直连不稳定或需要代理出网的网络环境。

## 四、从采集到站点实例

```text
参考站点 → 采集（P2）→ 结构分析（P2 下一步）→ Blueprint（P3）
        → 独立前端模板 + CMS 内容模型（P4–P5）→ 站点实例
```

结构分析从采集结果中产出：

- 页面与路由分类、导航关系、公共头尾；
- 页面区块与可复用组件清单（Hero、产品网格、应用场景、联系表单等）；
- 设计令牌（颜色、字体、间距、圆角、断点）与响应式差异；
- 内容字段与关系（产品、分类、文章、FAQ、表单等）；
- 原始资源到模板资源的映射与替代建议。

实现约束沿用平台红线：前端为 HTML/CSS/原生 ESM + Go 模板，不引入 npm 构建；预览、编辑与生产共用同一 Runtime；参考站点内容视为不可信输入，不把其中脚本作为控制面逻辑执行。

## 五、Jianye 实战结果（2026-12-23）

通过本机代理对 `https://jianyetextiles.com/` 执行浏览器渲染采集（20 页 / 深度 2 / 资源上限 600）：

- 页面 20、资源 600：成功 598、失败 2（源站 WooCommerce `star.eot?`、`WooCommerce.eot?` 返回 HTTP 错误）；
- 分类：CSS 84、JS 77、图片 393、字体 39、其他 7，总量约 120MB；
- 全部文件落入 `data/captures/jianyetextiles/raw/`，`manifest.json` 记录 SHA-256 与引用关系；
- 跳过原因：资源上限 252、页面上限 73、站外链接 22、深度上限 6。

该结果验证了采集、渲染、资源流读取与清单落盘链路；页面结构分析、Blueprint 与站点实例随后在 `lib/analysis`、`lib/experience`、`lib/rendering` 落地，来源登记持久化于 2026-12-30 补齐。

## 六、验收标准

- HTTP 与浏览器两种后端在 Fixture 站点上可重复采集页面与各类资源，SHA-256 与落盘文件一致；
- 外链、非页面链接、超额与超深度情况在 manifest 中记录准确原因；
- 浏览器后端可读取字体等非渲染资源，不因浏览器下载行为丢失；
- Jianye 采集结果可复跑并生成同样的目录结构与资源分类；
- 下游结构分析只依赖 manifest 与 raw 文件，不依赖聊天上下文。

## 七、不可变证据与多源适配（2026-12-30 落地）

### 证据存储

- 领域模型（`lib/discovery/evidence.go`）：`SourceCapture`（不可变快照：来源、定位符、采集时间、MIME、对象键、SHA-256、大小、提取器版本、权利状态、保留期与法律保全）、`SourceAsset`、`CrawlEdge`、`EvidenceFinding`，以及页面、DOM Selector、行、页码、Commit/File/Line 与 JSON Pointer 等稳定证据锚点。
- 持久化（`internal/discoverystore`）：SQLite 表 `sc_source_capture`、`sc_source_asset`、`sc_crawl_edge`、`sc_evidence_finding`；二进制内容经 EasyAdmin `storage.Local` 内容寻址对象存储保存，按 SHA-256 去重；Capture 创建后不可修改，修正必须新建 Capture；删除受保留期、法律保全与引用保护约束；所有记录按项目隔离。
- HTTP（`apps/factory/evidence_http.go`）：`GET/POST /api/sitecreator/projects/{project}/sources/{sourceKey}/captures`、`GET/DELETE .../captures/{captureID}`、`GET .../captures/{captureID}/content`、`.../assets`、`.../findings`、`.../edges`；沿用权限、CSRF 校验与写审计。

### 多源适配器

- 契约（`lib/discovery/adapters`）：`SourceAdapter` 与 `EvidenceSink` 统一输出 Capture、Finding 与来源特有的证据锚点，保留来源版本（Commit、Tree、ETag、时间）与校验和；所有输入视为不可信并受来源限额约束。
- 适配器：文本文档（TXT、Markdown、PDF、DOCX、PPTX，段落/页码锚点）、代码仓库快照（Commit/Tree/Path/Line）、OpenAPI/JSON Schema（Operation/Schema 清单）、CSV/TSV/JSON/JSONL 数据集（编码、表头、类型与异常）。

## 八、验收结论与已知边界

- 验收结论（2026-12-30）：P2 全部实施切片（STEP1–5）完成并验证；来源登记、Web 采集与结构分析、不可变证据存储、多源适配器与 Jianye 仿站基线均有可重复测试或既有实采证据。
- 已知边界：
  - 采集器只对自身请求做范围与资源约束，不承担独立安全网关；DNS 解析后的私网地址与重定向拒绝由采集器在建立连接前执行。
  - 参考站点内容始终视为不可信输入，不认定素材权利；`rights_state` 只记录状态，不构成法律判断。
  - 多源适配器消费调用方提供的内容快照（上传或 API），本轮不包含自动定时巡检、远程凭据托管或自动拉取调度。
  - P2 不负责 Blueprint 审批、CMS 写入、发布与运行时渲染（分别归属 P3、P4、P5、P6）。

