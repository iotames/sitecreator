# STEP2 — 受限网站检查器与浏览器采集

状态：待实施

## 目标

构建受限爬虫和浏览器检查器，采集页面结构与交互证据，但不执行外部业务动作。

## 变更范围

- lib/discovery/web/
- apps/factory/discovery/web/
- testdata/discovery/

## 实施步骤

1. 实现 Crawl Frontier、Canonical URL、Sitemap/robots 处理及链接分类。
2. 采集响应状态/Headers、Title、Canonical、语言、元数据和内容类型。
3. 提取链接、标题、表单、控件、导航、图片引用和结构化 DOM 锚点。
4. 通过 Browser Worker 采集渲染后的 DOM 和指定 Viewport 截图。
5. 在安全前提下采集表单空值/非法值状态；不得提交真实联系、注册或购买表单。
6. 实施页面数、深度、主机数、资源数等预算，并记录每个跳过原因。
7. 对动态区域做证据归一化，但不得掩盖有意义的页面变化。

## 验证

- `go test ./...`
- 确定性 Fixture Crawl 和浏览器快照测试。

## 完成标准

Fixture 网站能够可重复扫描，明确报告覆盖情况、失败 URL 和跳过原因；不存在真实表单提交。
