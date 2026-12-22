# STEP4 — 集成、质量配置与验收模型

状态：待实施

## 目标

让集成需求和质量要求成为设计输入，而不是实施阶段才暴露的意外。

## 变更范围

- lib/experience/integration.go
- lib/experience/acceptance.go
- apps/factory/blueprints/
- docs/QUALITY_MODEL.md
- docs/STANDARDS.md

## 实施步骤

1. 建模集成方向、外部系统、操作、数据类别、认证 Scope、信任级别、速率限制和失败模式。
2. 建模项目质量配置，包括必需维度和策略阈值。
3. 定义验收用例：前置条件、步骤、预期结果、证据类型及自动执行/人工审查模式。
4. 将每个 Journey 和需求关联到一个或多个验收用例。
5. 确保 Blueprint 不嵌入秘密或凭证本身。
6. 提供覆盖功能、视觉、无障碍、性能、可发现性、内容/数据、安全/隐私、本地化和韧性的基础质量配置。

## 验证

- `go test ./...`
- 针对缺失质量维度、无效集成 Scope 和未绑定主要 Journey 的 Schema 测试。

## 完成标准

Blueprint 能生成实施计划和可追溯的验收用例集。
