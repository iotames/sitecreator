# P4 — 结构化内容、素材与工作流实施计划

状态：部分实施。当前已有站点/页面结构化内容、SQLite 版本历史与恢复、CMS API/WebUI 和公开 Runtime；通用 Content Type Registry、Entry/关系、Asset 权利/来源、本地化与 Editorial 尚未实现。

| STEP | 交付物 | 依赖 | 验证 |
|---|---|---|---|
| 1 | Content Type Registry 和带版本 JSON Schema 校验 | P3 | 有效/非法 Payload 及 Schema 兼容测试 |
| 2 | Entry/Revision/类型化关系/Taxonomy Repository | STEP1 | 事务、乐观并发和关系完整性 |
| 3 | Asset Storage 元数据、权利/来源和 Rendition | STEP1 | 校验和、MIME、权利、保留和授权测试 |
| 4 | Editorial 状态迁移、本地化和表单/工作流基础能力 | STEP1–3 | 状态机、Locale 和 Submission 测试 |
| 5 | Jianye B2B Catalog/Inquiry 领域方案 | STEP1–4 | Product → Swatch → Inquiry 端到端验收 |

## 实施红线

- 不得将产品属性压平为自由文本字段。
- 不得把所有内容都建模成通用 Page 记录。
- 未经独立批准的 Commerce 范围，不得创建 Checkout/Order/Payment。
- 不得公开暴露存储路径或权利未知的素材。
- Content Publish 必须与 Release/Deploy 分离。

## 完成证据

Schema、Migration 和 CRUD 测试通过；Jianye 产品和分类在各用户旅程间正确关联；未确认产品声明仍然保留；Inquiry 工作流和素材来源可验证。
