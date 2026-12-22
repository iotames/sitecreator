# STEP3 — 带版本的 Component 与 Section Registry

状态：待实施

## 目标

定义显式可复用的 Component 和 Page Section，使用带版本 Manifest、Slots、States 和属性校验。

## 变更范围

- lib/rendering/components/
- lib/rendering/sections/
- Pack Manifest
- docs/EXPERIENCE_CAPABILITY_MODEL.md

## 实施步骤

1. 定义 Component Key/Version、Description、Slots、Variants、Property Schema 和 Asset 引用。
2. 定义无障碍契约和响应式行为。
3. 定义 Section Composition Schema 以及允许嵌套/关联的 Component 规则。
4. 在组合/Instance 激活时，从已选 Pack 显式登记 Manifest。
5. 拒绝未知 Component Key、不兼容版本和非法属性。
6. Component 身份与具体 Route/Page Type 分离。
7. 增加确定性 Fixture Renderer 供测试使用。

## 验证

- `go test ./...`
- Manifest 兼容性、非法属性、组件缺失和 Registry 确定性测试。

## 完成标准

每个 Page Section 都引用明确且兼容的 Component 版本；不需要反射或目录扫描。
