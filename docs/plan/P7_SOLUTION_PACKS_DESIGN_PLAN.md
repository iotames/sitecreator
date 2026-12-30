# P7 — Solution Pack 与平台通用性验证设计方案

状态：STEP1/2/4 领域层已验收（2026-12-29），SQLite Repository/HTTP API/组合根接入在办（见 docs/plan/TODO.md）；STEP3 第二种 Experience 经评估延期（当前无真实第二站点需求，通用性由 Pack 装载/依赖/升级测试覆盖，出现真实需求后再实施）。

## 一、目标

通过将 Jianye B2B 目录/询盘方案提取为受治理的 Pack，并在不复制试点代码或内容的情况下验证一种明显不同的 Experience Kind，证明 SiteCreator 是可复用平台。

## 二、范围

- Pack Manifest、Owner/License、Kind、版本、兼容性和依赖规则。
- Pack Registry、解析和激活。
- Pack Service、Tool、Event、Schema、Migration、Component、Template、Permission 和 Acceptance Fixture。
- 从 Jianye 试点提取 B2B Catalog/Inquiry Pack。
- 第二个独立 Experience 证明，例如知识/文档门户或客户门户。
- Pack Upgrade、Migration Preview、兼容性检查、弃用和回滚。

## 三、设计决策

1. Pack 源码在 Git 中版本化；客户专属配置和数据属于 Instance State。
2. Pack 必须显式注册；不使用 init Hook、反射或目录扫描。
3. 激活前解析 required/optional/conflicting 依赖。
4. Pack 声明与 SiteCreator API、Runtime、Component 和 Schema 版本的兼容关系。
5. Pack Migration 必须显式且可预览；历史 Release 引用的旧 Pack 版本必须保留。
6. Jianye 品牌、内容、图片、产品记录、声明和凭证不得进入可复用 Pack 源码。
7. 第二个验证项目必须在领域数据和用户旅程上明显不同；再做一个相似企业官网不能证明平台通用性。
8. Commerce 是独立 Solution Pack，不是 B2B Catalog 试点的必需能力。

## 四、验收标准

- 全新 Project 无需复制 Jianye 数据/代码即可安装和配置 B2B Catalog/Inquiry Pack。
- 明显不同的 Experience 复用平台基础设施，不导入 Jianye 专属代码。
- Pack 兼容性和升级过程可审查、可测试。
- 低层平台包不得反向导入具体 Solution Pack。
