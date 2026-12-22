# STEP2 — Audience、Journey 和信息架构模型

状态：待实施

## 目标

将 Audience、用户/机器 Journey 和 Route/Resource 信息架构建模为有类型、可追溯的实体。

## 变更范围

- lib/experience/journey.go
- lib/experience/ia.go
- apps/factory/blueprints/
- docs/DATA_MODEL.md

## 实施步骤

1. 定义 Audience 的需求、限制、访问类别和 Locale 范围。
2. 定义 Journey 的 Actor、Trigger、有序步骤、决策、替代/失败路径及可衡量成功结果。
3. 定义 Route、Resource、Navigation Group、Search Surface 和外部目标等信息节点。
4. 校验唯一 Key、父级归属、循环引用、重复 Route 和缺失引用。
5. 将 Journey Step 绑定到 Route/Resource/Capability 引用。
6. 确保一个 Project 可以包含多个 Experience，一个 Experience 可以提供多个 Channel。

## 验证

- `go test ./...`
- 图循环、重复 Key、Route 唯一性和孤立引用测试。

## 完成标准

每个主要 Journey 都映射到信息架构，并至少包含一种失败或替代行为。
