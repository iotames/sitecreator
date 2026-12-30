# 标准与互操作基线

本文选择契约和质量所需的标准，不要求实现每项标准的全部能力。

| 关注点 | 基线 | 采用规则 |
|---|---|---|
| HTML 语义 | WHATWG HTML Living Standard | 使用语义文档结构、原生表单和可预测浏览器行为 |
| CSS | 目标浏览器支持范围内的当前 W3C CSS 规范 | 使用原生 CSS、Design Token 和渐进增强 |
| 无障碍 | WCAG 2.2 AA | 默认产品验收目标；合同要求更严格时从其规定 |
| API 描述 | OpenAPI 3.2.1 | 为公开和内部 HTTP 契约保存受版本控制的描述 |
| 结构化 Schema | JSON Schema 2020-12 | 用于 Blueprint、Content、Tool Input、Component Props 和 Integration Payload 校验 |
| Web 结构化数据 | Schema.org 词汇，适用时使用 JSON-LD | 用于搜索和实体语义；不得输出无依据声明 |
| Agent 集成 | MCP Specification 2026-07-28 | 可选的互操作协议 Adapter；内部 Service 不依赖 MCP Wire Type |
| Event Envelope | 兼容 CloudEvents 1.0.2 的属性 | 需要跨服务/Webhook 互操作时使用；内部 Event Store 可携带额外类型字段 |
| 可观测性 | OpenTelemetry Semantic Conventions | 统一控制面和 Worker 的 Trace、Span、Metric、Log 关联 |
| 安全工程 | OWASP ASVS 和 OWASP Top 10 指南 | 建立威胁模型和可验证控制；具体版本在每个安全配置中固定 |
| 本地化 | BCP 47 Language Tag 和 Unicode | 显式记录 Locale、Timezone、Currency 和文本方向；不得根据 IP 推测 |
| 数据交换 | 带 Manifest 的 CSV、JSON、JSONL、ZIP | 显式定义 Schema、Encoding、Provenance 和校验报告 |

## 契约规则

1. OpenAPI、JSON Schema、Tool Manifest、Event Schema 和 Data Dictionary 都是带版本的源文件。
2. Schema 变更必须分类为兼容、有条件兼容或破坏性变更。破坏性变更需要 Migration 或新的 Major Contract Version。
3. HTTP API 默认采用增量演进。不得依赖未文档化 Response Field 或运行时自省。
4. MCP 是边界 Adapter。领域 Service 和 Policy Check 必须在没有 MCP Client 时仍可工作。
5. CloudEvents 规范化 Event Metadata/交换格式，不取代平台 Durable Event Store、Sequence、Idempotency 或 Task State Machine。
6. OpenTelemetry 服务于运维遥测，不是审计账本。业务审计记录必须持久化且可查询。
7. 有选择地采用标准。不得仅因某标准存在就引入 Broker、Schema Registry、Identity Provider 或第三方 Runtime。

## 版本复核

上列版本于 2026-12-22 对照其官方规范检查。主要 Release 前应重新复核，因为标准和 Draft 会演进。

## 官方参考

- WHATWG HTML：<https://html.spec.whatwg.org/>
- W3C WCAG 2.2：<https://www.w3.org/TR/WCAG22/>
- W3C CSS Snapshot 2026：<https://www.w3.org/TR/css/>
- OpenAPI 3.2.1：<https://spec.openapis.org/oas/latest.html>
- JSON Schema 2020-12：<https://json-schema.org/specification>
- Schema.org：<https://schema.org/>
- MCP 2026-07-28：<https://modelcontextprotocol.io/specification/2026-07-28>
- CloudEvents Releases：<https://github.com/cloudevents/spec>
- OpenTelemetry Semantic Conventions：<https://opentelemetry.io/docs/specs/otel/semantic-conventions/>
- OWASP：<https://owasp.org/>

## P3 Acceptance 契约（2026-12-29）

- 设计阶段必须产出 `AcceptanceCase`，覆盖每条 Journey，并绑定 Goal；证据类型限定为 screenshot/dom/network/accessibility/performance/seo/content/manual_review/log。
- 集成需求只声明 `auth_scopes` 名称，不得内嵌秘密；`experience.Validate` 会拒绝含 secret/password/api_key/token 等字段名的 Blueprint。
- 自动化验收优先 `mode=automated`，人工审查使用 `mode=manual` 且必须绑定 `manual_review` 证据。
## P4 Content/Asset 契约（2026-12-29）

- ContentType 使用语义版本，Revision 永远绑定精确 ContentType 版本；历史 Revision 不可重写，Schema 变更用 `ClassifyChange` 分类并用 Migration 预览后写新 Revision。
- 业务实体（Entry）使用稳定公开 Key，不复制到多个 Page；PageComposition 与 Content Entity 分离。
- 上传素材必须通过内容嗅探校验 MIME 且扩展名与嗅探一致；禁止 SVG 等可执行内容；素材对象只存私有 BlobStore，读取必须经 `ReadAuthorized`。
- 权利未知或过期素材禁止进入 production 读取/发布；删除遵循引用策略并保留审计。
- 内容 Workflow 状态与 Build/Release 审批/Deploy 分离；未审查的 Locale Variant 不得批准，回退内容必须显式标记 fallback。
## P5 Runtime/组件契约（2026-12-29）

- 生产请求只能解析到不可变 Release（`immutable_release` + `release_digest`）；Preview 可使用可变工作区。
- 模板/静态资源来源必须经 `AssetSource`；路径必须留在批准根目录内，拒绝 `..`、绝对路径与 Symlink 逃逸；不可变 Release 不监听文件变化。
- Go html/template 仅允许白名单函数；不使用反射或目录扫描发现组件。
- Component/Section 使用显式版本 Manifest，Section 必须声明 AllowedComponents；每个 Page Section 引用明确且兼容的 Component 版本。
- SEO 结构化数据仅由已有数据生成，缺失/不确定数据不得转换为无依据的结构化声明。
## P6 Quality/Release 契约（2026-12-29）

- Quality Profile 必须声明全部九个基础维度；Policy 默认 `fail_closed`，`warn` 不得放宽 critical 与证据缺失。
- Evaluator 必须声明 Name + 语义版本；Finding 必须带 Evaluator 版本与 InputDigest；Report Digest 不含时间戳，供人工审查与 Release 精确绑定。
- 必需维度无适用证据、skip、inconclusive、Evaluator 异常一律阻断；禁止以“基本通过”或空结果标记通过。
- 质量人工审查与 Release 审批都必须 `actor_kind=human` 并绑定精确摘要；Agent 不得批准质量报告或 Release。
- Release Manifest 不含时间戳，同一输入必须得到相同 Digest；Bundle 为确定性 zip（固定顺序、固定 1980-01-01 时间戳），激活前必须 `VerifyPackage`。
- Production 部署与回滚需要人类 `release-operator` 授权；回滚只能指向已审批且已有不可变 Bundle 的 Release；Deployment/Event 只追加。
- 审计记录与 OpenTelemetry 运维数据分离，不得以运维日志替代审计账本。
## P7 Solution Pack 契约（2026-12-29）

- Pack 必须通过显式 `Manifest` 与 `Registry.Register` 注册；禁止 init Hook、反射或目录扫描发现 Pack。
- 激活前必须解析 required/optional 依赖、区间冲突、conflicts、ExperienceKind/Channel 与宿主 API/Runtime 兼容；不兼容必须给出可操作诊断并拒绝激活。
- 低层 `lib/solutionpacks`（manifest/registry/upgrade）不得导入具体 Solution Pack（如 `b2b-catalog`）；具体 Pack 依赖核心契约。
- 通用 Catalog Core 不得包含纺织专属字段；纺织扩展与客户品牌/内容/产品记录/声明/凭证不得进入可复用 Pack 源码。
- 有状态或非可逆迁移必须先备份 Checkpoint 并经人类 `pack-approver` 批准；升级与回滚事件只追加；旧 Pack 版本永久保留。
- 持久化通过 `internal/packsstore` 写穿 SQLite 并在进程重启后恢复不可变版本、激活计划、升级记录与事件；同一 `pack_key + version` 内容不一致、同一 `plan_digest` 内容不一致必须冲突拒绝；升级检查点使用 EasyAdmin 内容寻址存储，回滚前校验摘要。
- 项目级 HTTP 权限固定为：读取 `sitecreator.factory.read`、显式注册 `sitecreator.factory.write`、激活 `sitecreator.pack.activate`、升级预览/应用/回滚 `sitecreator.pack.upgrade`，应用与回滚另需 `sitecreator.pack.approve`；写请求校验 CSRF/同源并写审计，人工审批人只取认证会话身份，Agent 不得批准 Pack 升级。
