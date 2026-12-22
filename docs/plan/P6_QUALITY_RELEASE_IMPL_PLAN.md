# P6 — 集成、质量、Release 与运维实施计划

状态：待实施。

| STEP | 交付物 | 依赖 | 验证 |
|---|---|---|---|
| 1 | Connector Registry、认证 Schema 和凭证边界 | P1 | 最小权限和 Secret 泄漏测试 |
| 2 | 持久化 Sync/Webhook 投递和对账 | STEP1 | 重复/重试/顺序/重放测试 |
| 3 | Quality Profile 及功能/数据/安全/无障碍 Runner | P3–P5 | 注入失败和 Fail-closed 测试 |
| 4 | 浏览器视觉/响应式/性能/SEO 报告 | P5 | 截图及性能 Fixture 测试 |
| 5 | 不可变 Release、审批、部署和回滚 | STEP1–4 | Digest 可重现、门禁拒绝和回滚测试 |

Jianye 初期可以把询盘转入人工销售工作流。CRM/ERP 同步属于可选能力，只有在批准具体集成需求后才实施。
