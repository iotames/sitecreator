# STEP4 — Editorial 工作流与本地化

状态：待实施

## 目标

实现 Editorial 状态迁移、审查/审批及显式 Locale Variant，避免把内容发布与站点部署混为一谈。

## 变更范围

- lib/content/workflow/
- lib/content/localization/
- apps/cms/workflow/
- docs/DATA_MODEL.md
- docs/API.md

## 实施步骤

1. 定义 Workflow 状态及迁移 Manifest。
2. 支持 Author、Reviewer、Approver 和 Publisher 权限角色。
3. 增加定时发布和不可变迁移历史。
4. 定义 BCP 47 Locale 标识、Locale Variant、翻译状态和回退策略。
5. 将源语言、翻译 Revision 和 Reviewer 分别记录。
6. 防止回退内容被误表示为已翻译/已批准。
7. Content Publish 与 Build、Release Approval 和 Deploy 保持分离。

## 验证

- `go test ./...`
- 状态机、未授权迁移、Locale 回退和翻译完整性测试。

## 完成标准

内容状态可审计；每个 Locale 都明确显示已翻译、已审查、已批准或使用显式回退。
