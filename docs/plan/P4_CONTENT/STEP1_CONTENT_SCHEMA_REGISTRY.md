# STEP1 — 带版本的 Content Type 与 Schema Registry

状态：待实施

## 目标

实现由 JSON Schema 支撑、具备版本和兼容性规则的 ContentType Manifest。

## 变更范围

- lib/content/types/
- apps/cms/schema/
- docs/DATA_MODEL.md
- docs/STANDARDS.md

## 实施步骤

1. 定义稳定的 Content Type Key、所属 Pack、语义版本、JSON Schema 和生命周期元数据。
2. 注册前先校验 Schema 本身。
3. 每个 Content Revision 都绑定精确的 Content Type/Schema 版本。
4. 定义兼容、有条件兼容和破坏性 Schema 变更类别。
5. 定义 Schema Migration/Preview 契约；不得静默重写历史 Revision。
6. 领域专属 Type 放入 Solution Pack；通用编辑内容 Type 放入共享 Content Service。

## 验证

- `go test ./...`
- JSON Schema 有效/非法 Payload 和兼容性 Fixture 测试。

## 完成标准

每个 Content Entry 都按不可变 Schema 版本校验，Schema 变更可审查。
