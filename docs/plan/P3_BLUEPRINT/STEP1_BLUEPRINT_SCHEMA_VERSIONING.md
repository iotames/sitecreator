# STEP1 — Blueprint Schema 与版本化 Repository

状态：待实施

## 目标

将当前技术中立的 Experience Blueprint 扩展为完整、不可变、可审查的工程规格。

## 变更范围

- lib/experience/blueprint.go
- lib/experience/schema/
- apps/factory/blueprints/
- docs/EXPERIENCE_CAPABILITY_MODEL.md
- docs/DATA_MODEL.md

## 实施步骤

1. 为 Blueprint Envelope 和每个主要章节定义 JSON Schema 2020-12。
2. 覆盖问题/结果、Kinds/Channels/Locales/Environments、Audience、Journey、IA、领域 Schema 引用、Design System、集成、质量和验收。
3. 增加规范化和 Digest 计算，保证 Map/Key 处理确定性。
4. 增加 BlueprintVersion Repository Port 和不可变 Candidate 状态。
5. 区分 Schema 校验错误与业务完整性警告。
6. 为所有来源声明保留 Evidence 引用、Confidence 和 Status。
7. 为目录、知识/文档、门户和工作流体验增加 Fixture Blueprint。

## 验证

- `cd lib/experience && go test ./...`
- JSON Schema Fixture 测试和规范化 Digest 稳定性测试。

## 完成标准

Blueprint 往返序列化后 Digest 稳定；非法 Schema 被拒绝；所有引用都有版本并能追溯来源证据。
