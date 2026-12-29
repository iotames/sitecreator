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