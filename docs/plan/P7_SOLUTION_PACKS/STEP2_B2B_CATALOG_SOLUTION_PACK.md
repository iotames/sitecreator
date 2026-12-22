# STEP2 — 提取 B2B Catalog 与 Inquiry Solution Pack

状态：待实施

## 目标

提取可复用的 B2B 产品目录和询盘能力，同时将 Jianye 品牌/内容/数据保留为项目专属 Instance State。

## 变更范围

- lib/solutionpacks/b2b-catalog/
- docs/case-studies/jianye-textiles/
- tests/solutionpacks/b2b-catalog/

## 实施步骤

1. 提取通用 Catalog Entity、Filter、Product Attribute/Specification Schema 和 Inquiry Workflow。
2. 纺织专属 FabricProduct 扩展放入纺织子 Pack，不得污染通用 Catalog Core。
3. 分别保存测量值、单位、依据、范围、状态和证据。
4. MOQ/样品/报价策略与 Cart/Order/Checkout 分离。
5. 增加可复用 Component、Agent Tool、API、Event、Permission 和 Sample Fixture。
6. Jianye 产品、内容、媒体、声明和品牌放入项目 Fixture/Data，绝不进入 Pack 源码。
7. 验证全新 Project 安装和采购方用户旅程。

## 验证

- `go test ./...`
- 全新 Project Pack 安装和 Catalog-to-Inquiry 端到端测试。

## 完成标准

干净的新 Project 可以使用 Pack，而不导入 Jianye 专属数据、品牌或业务声明。
