# STEP1 — Connector Registry 与凭证边界

状态：延期（2026-12-29 评估：无真实外部消费方，Jianye 询盘由人工销售跟进；批准具体集成需求后再实施）

## 目标

为外部系统定义安全、带版本的 Connector，明确操作、凭证、Scope 和失败行为。

## 变更范围

- lib/integration/connector/
- apps/factory/connections/
- docs/DATA_MODEL.md
- docs/API.md

## 实施步骤

1. 定义 Connector Manifest：Key/Version、Capabilities、Auth Schema、Scopes、Rate Limits、Timeout 和 Idempotency 行为。
2. 将 Project Connection 与 Connector 实现分开，凭证只通过不透明 Key 引用。
3. 测试凭证时不得在 API、日志、Agent Context 或前端资源中暴露凭证值。
4. 强制执行 Project/Environment 级权限。
5. 仅暴露 Health 和脱敏配置。
6. Vendor SDK 放入 Adapter，不得进入领域契约。

## 验证

- `go test ./...`
- Secret 泄漏、Scope、Connector Version 和权限测试。

## 完成标准

Connector 必须显式、最小权限、可审计，并且能够在不泄露凭证材料的情况下测试。
