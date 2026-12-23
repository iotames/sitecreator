# P2 — 参考站点采集与结构分析实施计划

状态：采集内核已实现；结构与重建链路待实施。

## 一、实施切片顺序

| STEP | 交付物 | 依赖 | 验证方式 | 状态 |
|---|---|---|---|---|
| 1 | 来源登记、URL 规范化与采集范围/限额 | P1 | 单元测试 | 部分实现（`lib/capture` 已承载采集参数与范围） |
| 2 | 参考站点采集器：HTTP + 浏览器渲染 | STEP1 | Fixture 采集与实采验证 | 已实现（`lib/capture`、`cmd/sitecreator capture`） |
| 3 | 站点结构分析器（页面、组件、设计令牌、内容模型） | STEP2 | 固定采集样本回归测试 | 待实施 |
| 4 | 采集件持久化与 EasyAdmin 关联 | STEP2 | 存储、校验和与权限测试 | 待实施 |
| 5 | Blueprint 映射与站点实例生成（独立模板 + CMS） | STEP3–4 | 重建样例与人工审查 | 待实施 |

## 二、已落地范围（STEP2）

- `lib/capture`：`Collector`、`Options`、`Manifest`、`LoadManifest`；HTTP 与浏览器采集；SHA-256 落盘；跳过原因记录。
- `cmd/sitecreator capture`：`--out`、`--render`、`--browser`、`--proxy`、`--max-pages`、`--max-depth`、`--max-assets`、`--allowed-hosts`、`--timeout`。
- 输出目录与 `manifest.json` 契约见 `P2_DISCOVERY_DESIGN_PLAN.md`。
- 自动化测试：HTTP Fixture 采集、浏览器 Fixture 采集、WebSocket 帧编解码、CSS/URL 解析、文件名生成、CLI 参数顺序。

## 三、风险与处理

- 目标站响应慢或直连不稳定：显式 `--proxy` 与 `--timeout`，HTTP 与浏览器后端均支持。
- 依赖 JS 渲染与懒加载：使用 `--render`，加载后滚动触发懒加载；未自动加载的资源用 `Network.loadNetworkResource` 补抓。
- 资源被浏览器当下载处理而中止：已改用资源流读取，字体等资源不再走新标签页导航。
- 采集结果是事实输入，不是最终结构：结构分析中的推断与原始证据分离，进入 Blueprint 前人工确认。

## 四、完成证据

- `cd lib/capture && go test -count=1 ./... && go vet ./... && go test -race -count=1 ./...`
- `go test -count=1 ./cmd/sitecreator`
- Jianye 实采：`data/captures/jianyetextiles/manifest.json` 及 `raw/` 文件（20 页、600 资源、598 成功）。

## 五、下一步顺序

1. 定义站点结构分析契约与确定性 Fixture 样本；
2. 实现页面/区块/组件/设计令牌/内容字段提取，输出 `analysis.json`；
3. 将分析结果映射到 Blueprint（前端模块 + CMS 数据模型 + 路由）；
4. 生成独立免编译前端模板与 EasyAdmin CMS 内容实例，联调同一 Renderer 的预览与发布。
