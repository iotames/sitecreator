# 数字体验质量模型

Build 成功不代表体验成功。质量必须依据已接受的 Blueprint 和证据评估，覆盖以下维度。

## 一、质量维度

| 维度 | 评估内容 | 证据 |
|---|---|---|
| 功能 | Route、交互、表单、校验、状态迁移、API 行为 | 自动化浏览器/API 测试和任务记录 |
| 视觉 | 布局、字体、间距、图片裁切、响应式断点、组件一致性 | 截图基线、视觉 Diff、已批准 Design Token |
| 无障碍 | 键盘、焦点、语义、名称/角色、对比度、字幕、错误识别 | 自动化检查及人工辅助技术审查 |
| 性能 | Navigation、Rendering、Assets、API 延迟、资源预算 | 现场/实验室指标和可复现 Trace 数据 |
| 可发现性 | Metadata、Canonical URL、Structured Data、站内链接、Sitemap、可索引性 | Crawl 和结构化数据报告 |
| 内容完整性 | 事实准确性、完整性、一致性、来源、有效期 | 声明台账、来源证据、Editorial Approval |
| 数据质量 | Schema 有效性、单位、必填字段、重复、关系、置信度 | 校验报告和 Source-to-Target 对账 |
| 安全与隐私 | 认证、授权、输入校验、Secret、SSRF、CSP、Consent、数据最小化 | 威胁模型、安全测试、审计和隐私检查 |
| 本地化 | Locale 完整性、格式、翻译 URL、语言 Metadata、文本膨胀 | Locale 矩阵和浏览器检查 |
| 韧性 | 错误状态、重试、取消、速率限制、降级和恢复 | 故障注入和恢复报告 |
| 运维 | 日志、指标、Trace、Release 可追溯、恢复/回滚 | Release Manifest 和运维证据 |

## 二、质量配置

每个 Project 选择命名质量配置，并可追加更严格约束。基线配置至少要求：

- WCAG 2.2 AA 目标；
- 覆盖移动和桌面 Viewport；
- 所有主要 Journey 都有可执行验收用例；
- 不存在损坏的站内链接或无出口的主要 CTA；
- 所有表单具备校验、可访问错误提示、防垃圾信息和安全提交处理；
- 所有公开内容声明都有来源和审查状态；
- 不存在未解决的 Critical/High 安全发现；
- Preview 和 Production 使用同一 Runtime 契约；
- Release Artifact 记录 Source、Data Snapshot、测试报告和 Approver。

已知流量和 Hosting 需求后，Quality Profile 可以增加性能预算和可用性目标。不得为某类 Experience 臆造普适阈值。

## 三、视觉验证

1. 在有记录的 Viewport 和 Browser Version 下采集基线。
2. 使用相同内容 Fixture 和 Environment 采集 Candidate Build。
3. 比较页面几何、区域图像 Diff 和关键 Component 区域。
4. 只忽略经过审查的动态区域；不得全局模糊或遮挡失败项。
5. 将截图、Diff、Viewport、字体状态、Browser Version 和 Commit 作为 Artifact 保存。
6. 自动 Pixel Compare 不足以判断主观设计保真度时，必须由人工 Reviewer 签字。

## 四、内容与声明验证

每个可能影响信任或采购决策的事实声明必须包含：

- Claim Key 和精确断言值；
- 实体及范围（公司、设施、产品、批次、时间段）；
- 单位和测量依据；
- 来源 URL 或上传证据引用；
- 观察/验证日期及到期/复审日期；
- 置信度/状态：observed、source-stated、verified、disputed、pending、expired；
- Owner 和 Approver；
- 允许发布的范围。

单位未知的值不得静默标准化。来源陈述不自动等于已验证事实。Agent 可以识别缺口并建议修正，但不能把未经验证的值变为已批准声明。

## 五、Release Gate

- 实施范围冻结前完成 Blueprint Acceptance。
- Release Candidate Approval 前完成功能、视觉、无障碍、数据、安全和 SEO 检查。
- Production Publish、Domain/DNS 变更、凭证披露、破坏性数据操作及具有不可逆后果的外部动作必须人工批准。
- 回滚必须指向先前已批准的不可变 Release，并验证回滚行为。

## 六、P3 Quality Profile 与 Acceptance 模型（2026-12-29）

- `experience.QualityProfile` 是设计输入：`profile_key`、`policy`（`fail_closed` 默认 / `warn`）、`dimensions[]` 每项含 name、required、threshold、rule。
- 九个基础维度必须全部出现：functional、visual、accessibility、performance、discoverability、content_data、security_privacy、localization、resilience；未知或重复维度被拒绝（`Blueprint.Validate` 返回错误）。
- `experience.BaseQualityProfile()` 返回覆盖九维度的默认 fail-closed 配置。
- `experience.AcceptanceCase` 把 Journey/Goal 与验收步骤、预期结果、证据类型（screenshot/dom/network/accessibility/performance/seo/content/manual_review/log）和 automated/manual 模式绑定；只要 Blueprint 声明了验收用例，每个 Journey 必须至少被一个用例覆盖。
- 质量 Runner 与浏览器证据在 P6 STEP3–4 落地，读取同一 QualityProfile/Acceptance 契约。
## 七、共享 Renderer 与 SEO/无障碍验收（P5 STEP5，2026-12-29）

- Editor Preview、视觉 QA 与 Production 复用同一 `rendering.Renderer` 渲染路径（预览仅追加定位注释与剥离脚本，见 `apps/cms/preview.go`）。
- `BuildSEOMetadata` + `InjectSEOHead` 生成 canonical、meta description、Open Graph、Twitter Card 与 Schema.org `WebPage` JSON-LD；所有字段仅来自页面/站点已有数据，缺失时不输出。
- `SitemapXML` 生成含 `hreflang` 的 sitemap；`RobotsTxt` 指向 sitemap。
- 无障碍 Hook：`ComponentRegistry.AccessibilityContract(key, version)` 返回 Name/Role/Keyboard/Focus，供浏览器验收脚本使用。
## 八、P6 质量 Runner、浏览器证据与 Release 门禁（2026-12-29）

- 契约在 `lib/quality/profile`：`Profile`（key、语义版本、policy=fail_closed/warn、九个基础维度、阈值、是否需人工审查）、`Finding`（维度、规则、严重级别、状态、证据引用、Evaluator 名称/版本、InputDigest）、`Report`（Profile/Input 摘要、必需维度、Evaluator 版本、Findings、Gate）。`Report.Digest()` 不含 `GeneratedAt`/Gate/HumanReview，同一输入可重现同一摘要。
- 状态明确区分 `pass / fail / not_applicable / skipped / manual_review / inconclusive`。Gate 为 Fail-closed：必需维度无适用证据、required 测试被 skip、Evaluator 报错/未注册、`inconclusive`、critical 失败（任意策略）、fail_closed 下的 high 失败都会阻断；`warn` 仅放宽 high 级失败，证据缺失与 critical 仍阻断。
- 内置九维度 Evaluator（`lib/quality/runner`）：functional（路由状态、Console/Network 错误、站内链接）、content_data（必填字段、公开声明必须 verified 且有来源）、accessibility（扫描证据、违规 impact、图片 alt、Component 无障碍契约四要素）、performance（TTFB/FCP/Load 阈值）、discoverability（title/description/absolute canonical/单一 H1/JSON-LD/链接）、security_privacy（Secret 泄漏、安全响应头、混合内容）、localization（必需 locale 覆盖率）、resilience（健康检查、404 页）、visual（像素 Diff 比例、布局变化、遮罩审查、人工签核）。Evaluator 未运行或无证据时不得给出 pass。
- 人工审查：`runner.ApplyHumanReview` 只接受 `actor_kind=human`、`role=quality-reviewer`、`report_digest` 与当前报告完全一致、decision=approved/rejected 的审查；Agent 审查返回 `ErrAgentCannotApprove`，摘要不一致返回 `ErrDigestMismatch`。
- 浏览器证据在 `lib/quality/browser`：固定 `Environment`（BrowserVersion/OSImage/Fonts/Locale/Timezone）与 `Viewport`（默认 Mobile 390×844@2 / Tablet 768×1024 / Desktop 1440×900）；`Collector` 把截图与 DOM 写入内容寻址 `ArtifactStore`，证据包绑定 SourceCommit/RuntimeVersion/ContentDigest 并计算 Digest。
- 视觉对比：`ComparePNG` 做确定性像素对比并输出 Diff PNG；`Mask` 必须带原因与批准人；`CompareLayout` 比较元素盒模型（带像素容差）；`CheckSEO`/`CheckPerformance`/`CheckLinks` 做 SEO、性能预算与站内链接判定。
- 真实采集底座：`lib/capture.CaptureShot` 通过本机 Edge/Chrome CDP 单页采集（viewport/locale/timezone 模拟、整页截图、DOM、布局盒、SEO 事实、Console 异常、Network 失败、导航/渲染耗时）；`lib/quality/browser/cdpcapture` 适配为 `browser.Capturer`。本地无浏览器时相关测试自动 skip。
- Release 门禁在 `lib/delivery`：`release.Manifest` 绑定 SourceCommit/PackSetDigest/RuntimeVersion/ComponentVersions/ContentDigest/ConfigDigest/QualityReportDigest/Environments/Artifacts，规范化后 Digest 可重现；`Package` 生成固定顺序与时间戳的确定性 zip，`VerifyPackage` 激活前校验 manifest 与全部文件校验和。
- `release.Registry.Approve` 只接受 `actor_kind=human` + `role=release-approver`，且必须携带 Gate 通过、摘要与 Manifest 中 `quality_report_digest` 完全一致的质量报告，环境必须在 Manifest 声明范围内；审批绑定 Release Digest + Environment + QualityReportDigest。
- `deploy.Service` 要求人类 `release-operator` 授权：校验审批与 Bundle → `Adapter.Activate` → `HealthCheck`；健康检查失败记录 `unhealthy` 并返回错误；`Rollback` 只能指向先前已审批且已有不可变 Bundle 的 Release；Deployment 与只追加 Event 形成审计历史（与 OpenTelemetry 运维数据分离）。
- 当前边界：2026-12-30 已接入 `internal/releasestore` SQLite 仓储（`0002_quality_release.sql` + `0005_delivery_runtime.sql`）与 `apps/factory/release_http.go` HTTP API，并在 `cmd/sitecreator` 组合根装配；仍无 WebUI，Jianye 站点的真实质量基线尚未采集（属需人工确认的运维操作）。