# STEP5 — Jianye B2B 面料目录与询盘领域方案

状态：待实施

## 目标

使用共享 Content、Asset 和 Workflow 基础设施，实现 Jianye 专属纺织产品目录及寄样/询盘模型。

## 变更范围

- lib/solutionpacks/b2b-catalog/
- apps/cms/
- docs/case-studies/jianye-textiles/
- testdata/solutionpacks/jianye/

## 实施步骤

1. 定义 FabricProduct 和 FabricCollection，使用稳定 Key，并保证 SKU 唯一。
2. 定义有序 FiberComposition 记录和结构化 FabricConstruction 属性。
3. 定义 FabricMeasurement，包含 Decimal Value、Unit、Measurement Basis、Scope、Verification Status 和 Source Evidence。
4. 总宽度与可用宽度分别建模；未知依据/单位必须保持未确认。
5. 定义 SamplingPolicy，包含样品类型、费用、快递责任、发货窗口、预计送达、MOQ 范围、有效期和证据。
6. 定义 GarmentApplication、BuyingGuide、CompanyClaim、CertificationEvidence 和 ContactPerson。
7. 定义 Inquiry/SwatchRequest，包含产品引用、颜色、服装需求、数量、目的地、需求日期、Consent 和联系信息。
8. 本切片不实现 Order、库存预留、Payment 和 ERP。

## 验证

- `go test ./...`
- JSON Schema 和关系完整性测试。
- 端到端测试：采购方发现产品、对比规格、提交完整询盘，并创建人工销售跟进任务。

## 完成标准

Jianye 产品信息规范化且可复用；不确定声明可见并保持未确认；询盘数据可供销售跟进，但不暗示存在在线结账。
