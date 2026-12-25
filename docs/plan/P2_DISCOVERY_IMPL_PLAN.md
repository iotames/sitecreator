# P2 — 参考站点采集与结构分析实施计划

状态：采集、结构分析、Blueprint 初版、站点实例生成与 Jianye 本地 CMS 闭环已实现并验收；来源登记/EasyAdmin 关联和完整发布链路待补齐。

## 一、实施切片顺序

| STEP | 交付物 | 依赖 | 验证方式 | 状态 |
|---|---|---|---|---|
| 1 | 来源登记、URL 规范化与采集范围/限额 | — | 单元测试 | 部分实施（`lib/capture` 已承载采集参数与范围；来源登记持久化待接入） |
| 2 | Web 检查：HTTP + 浏览器渲染采集；`lib/analysis` 结构分析初版 | STEP1 | Fixture 采集与实采验证 | 已实施（STEP 文档已删；`lib/capture`、`lib/analysis`、`cmd/sitecreator capture`/`analyze`） |
| 3 | 不可变采集件与证据存储 | STEP2 | 存储、校验和与权限测试 | 待实施 |
| 4 | 文档/仓库/数据集/API 多源适配器 | STEP3 | 适配器契约 Fixture 测试 | 待实施 |
| 5 | Jianye 仿站采集与重建基线 | STEP2 | 重建样例与人工审查 | 已实施（STEP 文档已删；`tools/mirror/build.py`、`lib/rendering`、CMS API/WebUI） |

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

1. 补齐来源登记、采集件校验和与 EasyAdmin 关联；
2. 扩展结构分析契约和固定样本回归，补齐页面/组件/设计令牌/内容模型边界；
3. 完善 Blueprint 映射与人工审查；
4. 在现有本地 CMS 闭环上补齐质量门禁、不可变 Release 和发布一致性。
