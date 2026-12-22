# STEP3 — Design Token 与 Component 映射契约

状态：待实施

## 目标

定义可复用、带版本的 Design Token 和 Component/Interaction 契约，使其不依赖某一个站点模板。

## 变更范围

- lib/experience/designsystem.go
- lib/rendering/manifest/
- docs/EXPERIENCE_CAPABILITY_MODEL.md
- tests/designsystem/

## 实施步骤

1. 定义语义 Token 分组：颜色、字体、间距、尺寸、边框、层级、动效和断点。
2. 定义 Component 身份/版本、Slots、Variants、Properties、States 和响应式行为。
3. 定义无障碍契约，包括名称、角色、键盘和焦点预期。
4. 将 Blueprint 的 Component 需求映射到精确 Manifest 版本。
5. 记录用于推导 Token 和模式的视觉证据引用。
6. 区分全局品牌 Token 与组件局部默认值。

## 验证

- `go test ./...`
- Token Schema、Component Manifest 兼容性和缺失 Token 测试。

## 完成标准

Blueprint 中每个 Component 和 Token 引用都能解析到兼容版本及证据来源。
