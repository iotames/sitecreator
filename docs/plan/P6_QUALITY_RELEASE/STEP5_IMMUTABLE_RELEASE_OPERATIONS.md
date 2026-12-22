# STEP5 — 不可变 Release、审批、部署与回滚

状态：待实施

## 目标

将每次 Production Deployment 绑定到可重现的不可变 Release，并提供可审计的回滚路径。

## 变更范围

- lib/delivery/release/
- lib/delivery/deploy/
- apps/delivery/
- db/migrations/
- docs/DATA_MODEL.md
- docs/API.md

## 实施步骤

1. 构建规范化 Release Manifest，绑定 Source Commit、Pack Set、Runtime、Components、Content、Config 和 Artifact Digest。
2. 校验必需 Quality Report 和人工审查证据。
3. Approval 绑定 Release Digest、目标 Environment 和策略。
4. 打包不可变 Assets，并在激活前校验校验和。
5. 通过显式 Deployment Adapter 切换 Environment。
6. 切换后执行 Health Check 并记录结果。
7. 通过选择先前已批准的 Release 回滚；保留 Deployment/Rollback 事件历史。
8. 运维信息通过 OpenTelemetry 关联，但审计记录独立保存。

## 验证

- `go test ./...`
- Artifact 可重现、Approval 拒绝、部署失败和回滚集成测试。

## 完成标准

Release 可追溯、经过质量门禁和授权、不可变，并能恢复到先前已知良好的版本。
