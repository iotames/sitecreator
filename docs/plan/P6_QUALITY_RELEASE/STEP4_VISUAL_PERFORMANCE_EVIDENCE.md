# STEP4 — 视觉、响应式、性能与 SEO 证据

状态：待实施

## 目标

采集可复现的浏览器证据，并将实现质量与已批准的设计和体验要求进行对比。

## 变更范围

- lib/quality/browser/
- apps/delivery/quality/browser/
- testdata/visual/
- docs/QUALITY_MODEL.md

## 实施步骤

1. 固定每次运行的 Browser Version、OS Image、字体、Locale、Timezone 和 Viewport。
2. 采集整页/区域截图、DOM、Console/Network 错误和 Route 状态。
3. 对比 Pixel/区域/Layout Diff；只允许对真实动态区域使用经过审查的 Mask。
4. 测试 Mobile/Tablet/Desktop 响应式行为及交互状态。
5. 收集 Navigation/Render Timing 和资源预算证据。
6. 校验 Canonical/Meta/Structured Data 和站内链接。
7. 将截图和 Diff 作为不可变 Artifact 保存，并关联 Commit/Runtime/Content 标识。

## 验证

- `go test ./...`
- 浏览器 Fixture Suite 和确定性截图基线测试。

## 完成标准

视觉/性能报告可复现，并绑定 Source、Build、Browser、Viewport 和测试内容。
