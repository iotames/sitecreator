# STEP1 — Runtime Manifest 与 Route 解析

状态：实施中

当前进展：`lib/rendering` 已实现实例内 `runtime-manifest.json` 与确定性 Route 渲染；Environment/Host/Locale/Release 解析待实施。

## 目标

定义 Runtime 兼容性，并按 Experience、Environment、Channel、Host、Locale 和 Route 确定性解析请求。

## 变更范围

- lib/rendering/runtime/
- apps/delivery/runtime/
- docs/DATA_MODEL.md
- docs/API.md

## 实施步骤

1. 定义 RuntimeManifest，包含 Runtime Version、支持的 Component Contract、Channel 和 Template 能力。
2. 将每个 ExperienceInstance 绑定到 Environment、Pack Set Digest、Runtime Version 和 Content Snapshot 策略。
3. 按明确顺序解析 Domain/Host、Channel、Locale、Route Pattern 和访问策略。
4. 激活前检测重复/歧义 Route Pattern。
5. Preview Route 解析与公开 Production Environment 隔离。
6. 公开请求只解析不可变 Release；不得读取可变工作区。

## 验证

- `go test ./...`
- Route 冲突、Host 绑定、Locale 和 Runtime 兼容性测试。

## 完成标准

公开请求可确定性地解析到一个兼容的不可变 Experience Instance 和 Route。
