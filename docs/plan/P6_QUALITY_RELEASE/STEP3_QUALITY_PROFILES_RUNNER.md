# STEP3 — Quality Profile 与验收 Runner

状态：待实施

## 目标

构建适用于不同数字体验类型的可复用质量评估器，明确必需维度并执行 Fail-closed Release 规则。

## 变更范围

- lib/quality/profile/
- lib/quality/runner/
- apps/delivery/quality/
- docs/QUALITY_MODEL.md

## 实施步骤

1. 定义 Quality Profile Schema 和 Project Binding。
2. 注册功能、内容/数据、无障碍、安全/隐私、本地化、韧性和 SEO Evaluator。
3. 定义严重级别、证据要求和策略阈值。
4. 区分自动化通过/失败、不适用、跳过、需要人工审查和无法判定。
5. Critical/High 级策略发现必须阻止 Candidate Approval。
6. 持久化精确 Tool/Evaluator 版本、输入 Artifact Digest 和报告。
7. 禁止 Agent 自行批准 Quality 或 Release。

## 验证

- `go test ./...`
- 注入发现项、虚假全绿、跳过测试和策略门禁测试。

## 完成标准

质量结果可复现、有证据支撑，并强制执行配置的 Release Gate。
