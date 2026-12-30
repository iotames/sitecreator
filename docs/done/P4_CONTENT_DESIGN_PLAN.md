# P4 — 结构化内容、素材与工作流设计方案

状态：已验收归档（2026-12-30）。领域层（2026-12-29）+ 接入（SQLite 仓储 `internal/contentstore`、Workflow/Localization/Asset 持久化、`apps/factory/content_http.go` HTTP API、`cmd/sitecreator` 组合根）均已完成并有自动化测试；P4 范围不含 WebUI 表单与 Jianye 数据迁移。验收台账见 `docs/plan/FEATURE_ACCEPTANCE.md`。

## 一、目标

提供可复用的结构化内容、媒体/素材、本地化和编辑工作流基础设施，同时将业务交易及行业专属实体保留在 Solution Pack 中。

## 二、范围

- 带版本的 Content Type Schema 及兼容性。
- Entry、Revision、类型化关系、Taxonomy 和查询契约。
- Asset、元数据、Rendition、权利、来源、校验和和保留策略。
- 编辑草稿/审查/审批/发布工作流。
- Locale Variant 和回退策略。
- Schema 驱动表单及 Inquiry 工作流基础能力。

P4 不创建承载所有业务数据的万能 CMS 表。稳定且可查询的领域实体仍由所属 Solution Pack 使用关系模型定义。Commerce 订单/支付/库存属于独立 Bounded Context。

## 三、设计决策

1. ContentType 携带带版本的 JSON Schema；Entry Revision 必须绑定创建时所用 Schema 版本。
2. Content Entry 是可复用实体；页面组合引用它，不得将事实复制到多个页面。
3. Revision 不可修改；草稿更新使用乐观并发控制。
4. Content Publish 与 Build、Release Approval、Deployment 分离。
5. Asset 元数据必须保留来源和权利状态；权利未知不等于权利已批准。
6. 数据模型区分 source-stated、inferred、verified、disputed 和 pending。
7. 产品规格必须使用类型化的 value、unit、measurement basis、scope、status 和 evidence。
8. 表单与 Inquiry Submission 是工作流记录，具备 consent、validation、spam protection 和 audit。
9. Locale 和翻译状态显式建模；回退展示不代表翻译已通过审核。

## 四、数据模型

ContentType、ContentEntry、ContentRevision、ContentRelation、Taxonomy、TaxonomyTerm、Asset、AssetRendition、LocaleVariant、EditorialTransition、FormDefinition、FormSubmission 和 WorkflowInstance。精确 DDL 和迁移行为在实施阶段引入。

## 五、Jianye Solution 需求

FabricProduct、FabricCollection、FiberComposition、FabricMeasurement、FabricConstruction、SamplingPolicy、GarmentApplication、CompanyClaim、CertificationEvidence、ContactPerson、Inquiry 和 SwatchRequest。面料商业元数据与订单/交易分离。

## 六、验收标准

- Content Schema 校验和 Revision 完整性在重启后保持有效。
- 产品数据可复用于 Collection、Detail 和 Application 页面。
- 未知单位和未确认测量口径必须显式保留，并阻止不受支持的标准化。
- 权利未知的素材在没有明确权利决定前，不得进入已批准的生产 Release。
- Swatch/Inquiry 捕获足以供人工销售跟进的信息，但不假定存在在线结账。

## 验收结论（2026-12-29）

- STEP1–STEP5 的领域层已落地于 `lib/content` 与 `lib/solutionpacks/b2b-catalog`，验证命令 `cd lib/content && go test ./...`、`cd lib/solutionpacks/b2b-catalog && go test ./...` 通过。
- 已知边界：版本仓储/内容仓储/素材服务/工作流与本地化为进程内实现，SQLite DDL 已提供但 Repository 适配与 HTTP API/WebUI 尚未接入。
