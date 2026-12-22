# STEP1 — Pack Manifest 与版本 Registry

状态：待实施

## 目标

定义显式的 Capability/Solution Pack Manifest，并实现确定性的兼容性和依赖解析。

## 变更范围

- lib/solutionpacks/manifest/
- lib/solutionpacks/registry/
- docs/EXPERIENCE_CAPABILITY_MODEL.md
- docs/DATA_MODEL.md

## 实施步骤

1. 定义 Pack Key、Version、Kind、Owner、License 和 Description。
2. 声明支持的 Experience Kind、Channel 及 Runtime/API 兼容范围。
3. 声明 required、optional 和 conflicting 依赖。
4. 声明 Service、Tool、Event、Route、Schema、Migration、Component、Permission 和 Acceptance Suite。
5. 激活前校验 Manifest 和依赖图。
6. 确定性解析不可变版本；输出冲突报告和激活计划。
7. 在 Composition/Instance 边界显式注册；不允许 init/反射扫描。

## 验证

- `go test ./...`
- Manifest 校验、依赖图、冲突和兼容性测试。

## 完成标准

Pack 激活前可检查和解析；不兼容 Pack 必须给出可操作的诊断信息并拒绝激活。
