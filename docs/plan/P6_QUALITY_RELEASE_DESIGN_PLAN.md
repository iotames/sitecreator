# P6 — 集成、质量、Release 与运维设计方案

状态：STEP3–5 领域层已验收（2026-12-29），SQLite Repository/HTTP API/组合根接入与真实站点基线在办（见 docs/plan/TODO.md）；STEP1 Connector Registry/安全与 STEP2 持久化 Sync/Webhook 经评估延期（无真实外部消费方，Jianye 询盘由人工销售跟进，待批准具体集成需求后再实施）。

## 一、目标

通过安全集成、可重复的质量评估、不可变 Release Candidate、明确审批、部署、可观测性和回滚，闭合工程交付链路。

## 二、范围

- 带版本的 Connector 定义和 Project Connection。
- Secret Reference 和受限凭证。
- Import/Export/Sync Mapping、Checkpoint、Webhook Subscription 和持久化投递。
- 质量配置及 Runner，覆盖功能、视觉、无障碍、性能、SEO、内容/数据完整性、安全/隐私、本地化和韧性。
- 可重复 Build Manifest 和不可变 Release Artifact。
- Approval、Deploy、Health Check、Observe 和 Rollback。
- 运维 Trace/Metric/Log 关联及持久化审计。

## 三、设计决策

1. Connector 声明支持的操作、认证 Schema、Scope、速率限制、幂等性和失败行为。
2. Secret Value 保留在凭证设施中；Connector 只保存引用。
3. Sync 和 Webhook 处理必须持久化、可重放且幂等；不得宣称 Exactly-once Delivery。
4. Quality Profile 定义必需测试、证据、阈值和人工审查。
5. Critical/High 级策略失败阻止 Release；Agent 不得批准自己的 Release。
6. Release 绑定 Source Commit、Pack Set Digest、Runtime/Component 版本、Content Snapshot、Config Digest、Quality Report 和 Approver。
7. 草稿保存、内容发布、Build、QA、审批、环境切换和回滚是独立状态迁移。
8. OpenTelemetry 用于运维可观测性，不是审计账本。
9. Production Publish、DNS、凭证披露和破坏性操作仍需人工授权。

## 四、验收标准

- Connector Scope 和 Secret 不会泄露到 Agent 输出或浏览器资源。
- Sync 可在进程重启后恢复，不产生重复业务副作用。
- Quality Finding 可复现并绑定到精确 Artifact/Input。
- Release 可重现、可追溯。
- Production Deployment 需要授权，并能回滚到已有不可变 Release。
