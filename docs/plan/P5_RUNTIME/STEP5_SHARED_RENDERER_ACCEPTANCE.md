# STEP5 — 共享 Renderer、SEO 与无障碍验收

状态：待实施

## 目标

证明 Preview、视觉 QA 和 Production 使用相同的版本化渲染器及 Component 契约。

## 变更范围

- lib/rendering/
- apps/delivery/
- tests/browser/
- docs/QUALITY_MODEL.md
- docs/STANDARDS.md

## 实施步骤

1. Editor Preview、Staging 和 Production 使用同一 Renderer Interface 和 Component Version。
2. 在来源数据支持时增加 Canonical、Meta Title/Description、Social Metadata、Sitemap 和 Schema.org JSON-LD。
3. 保留服务端语义 HTML 和 Progressive Enhancement。
4. 增加链接、响应式、键盘/焦点和无障碍测试 Hook。
5. 对相同 Release Snapshot 比较 Preview/Production DOM 和截图。
6. 确保缺失/不确定数据不会转换为无依据的结构化声明。

## 验证

- `go test ./...`
- 指定 Viewport 下的浏览器截图对比。
- WCAG 2.2 AA 质量配置及链接/SEO 测试。

## 完成标准

相同不可变输入产生相同的 Preview 和 Production 渲染；质量报告绑定到精确 Runtime/Component/Content 版本。
