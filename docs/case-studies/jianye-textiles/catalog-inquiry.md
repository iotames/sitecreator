# Jianye 纺织目录与询盘领域方案（P4 STEP5）

- 领域包：`lib/solutionpacks/b2b-catalog`（独立 Go Module）。
- 产品：`FabricProduct` 以稳定 Key + 唯一 SKU 标识；`FiberComposition` 有序且合计不超过 100%；`FabricConstruction` 为结构化字段。
- 测量：`FabricMeasurement` 保留 Value/Unit/Basis/Scope/Verification/Evidence；总宽 `fabric.width.total` 与可用宽 `fabric.width.usable` 分列；未知值/单位/依据必须 `unverified`。
- 采样与询盘：`SamplingPolicy` 需要完整字段和证据才能用于 active 产品；`Inquiry` 必须绑定目录产品、填写颜色或服装需求、数量、目的地、Consent 与联系人；`SubmitSwatchRequest` 只创建 `sales-manual-followup` 人工任务，不创建订单/支付/库存预留。
- 不确定声明：`CompanyClaim`/`CertificationEvidence` 标为 verified 时必须有证书号、签发方、有效期（不能过期）和证据。
- 验证：`cd lib/solutionpacks/b2b-catalog && go test ./...`。