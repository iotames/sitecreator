# STEP5 — Blueprint Diff、审查与审批

状态：待实施

## 目标

为精确的 Blueprint 候选版本提供人工审查和不可变审批。

## 变更范围

- apps/factory/blueprints/review/
- apps/factory/policy/
- db/migrations/
- docs/API.md
- docs/DATA_MODEL.md

## 实施步骤

1. 对目标、Audience、Journey、Route、Schema、Token、集成、质量和验收生成结构化 Diff。
2. 将未解决假设、缺失证据与已批准事实分开显示。
3. 支持审查意见，以及 approve/reject/request-changes 结果。
4. 审批绑定 Blueprint 版本和规范化 Digest。
5. 任何编辑都创建新候选，并使变更内容对应的旧审批失效。
6. 将 Actor、时间、决定、原因和策略版本作为只追加审批历史记录。

## 验证

- `go test ./...`
- 审批权限、Digest 不匹配、并发和审计测试。

## 完成标准

Agent 不能自行将 Blueprint 标记为已批准；只有获授权的人类可以批准精确的不可变版本。
