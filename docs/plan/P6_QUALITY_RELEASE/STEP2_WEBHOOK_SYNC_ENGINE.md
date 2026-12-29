# STEP2 — 持久化同步与 Webhook 投递

状态：延期（2026-12-29 评估：无真实外部消费方，Jianye 询盘由人工销售跟进；批准具体集成需求后再实施）

## 目标

实现可重放、可观测、具备幂等和对账能力的集成流程。

## 变更范围

- lib/integration/sync/
- lib/integration/webhook/
- db/migrations/
- docs/DATA_MODEL.md

## 实施步骤

1. 校验 Inbound Webhook 签名、时间戳和重放窗口。
2. 网络投递前先持久化 Delivery/Sync 意图。
3. 通过经过校验的 Schema 应用字段映射。
4. 跟踪 Cursor/Checkpoint、Attempt、Response Class、Retry Time 和对账报告。
5. 在本地 Application Service 实施幂等；下游支持时传递幂等键。
6. 支持 Dead-letter/人工审查状态。
7. 需要互操作时使用 CloudEvents 兼容 Envelope。

## 验证

- `go test ./...`
- 重复、重放、乱序、超时、重试和进程重启测试。

## 完成标准

通过幂等处理实现 At-least-once Delivery 安全；不得作出 Exactly-once 保证。
