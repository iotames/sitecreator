# P2 — 参考站点采集与结构分析设计方案

状态：采集内核、结构分析、Blueprint 初版与站点实例生成已实现（`lib/capture`、`lib/analysis`、`lib/rendering`）；来源登记持久化、证据存储与多源适配待实施。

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

该结果验证了采集、渲染、资源流读取与清单落盘链路；页面结构分析、Blueprint 与站点实例尚待后续阶段完成。

## 六、验收标准

- HTTP 与浏览器两种后端在 Fixture 站点上可重复采集页面与各类资源，SHA-256 与落盘文件一致；
- 外链、非页面链接、超额与超深度情况在 manifest 中记录准确原因；
- 浏览器后端可读取字体等非渲染资源，不因浏览器下载行为丢失；
- Jianye 采集结果可复跑并生成同样的目录结构与资源分类；
- 下游结构分析只依赖 manifest 与 raw 文件，不依赖聊天上下文。
