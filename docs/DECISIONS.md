# 架构决策登记表

本表仅保留当前有效决策。决策被推翻时，删除旧结论并追加新结论；替代方案及取舍理由留在对应设计计划中。

| 编号 | 决策 | 理由与边界 | 状态 |
|---|---|---|---|
| D1 | SiteCreator 是通用 Agent-driven Digital Experience Engineering Platform。 | Experience Kind 包括网站、目录、门户、知识、工作流、数据、嵌入式和 API 体验；网站生成只是一个 Solution Profile。 | 当前有效 |
| D2 | 平台核心保持领域中立，行业/业务行为放在 Solution Pack。 | 避免封闭企业官网 CMS，也避免为所有领域设计一个万能 Meta Model。 | 当前有效 |
| D3 | 根应用采用 Go Modular Monolith 和唯一组合根。 | 在没有量化隔离/扩展需求前，单进程更容易理解生命周期、失败、测试和调试。 | 当前有效 |
| D4 | `cmd/sitecreator` 是唯一组合根。 | 所有模块、适配器、Provider、Executor、Service 和 Store 在此显式装配。 | 当前有效 |
| D5 | EasyAdmin 作为独立仓库克隆在 `lib/easyadmin`，父仓库忽略该目录并用 `lib.lock` 记录基线；`make lib` 拉取远程最新 `main`。 | 独立克隆保留 `.git/config` 与完整本地历史，便于单独检出、提交和配置；不再使用 Git Submodule 固定版本。 | 当前有效 |
| D6 | `lib/` 下的可复用服务使用独立嵌套 Go Module。 | 每个服务维护公开契约并可独立复用；根模块负责固定本地子项目并联合验证。 | 当前有效 |
| D7 | Go 负责静态控制面；浏览器展示使用原生 HTML/CSS/ESM 和 Runtime Go Template。 | CMS 和可视化编辑无需 npm、Node、Bundling、Transpilation、二进制重编译或通常意义上的进程重启。 | 当前有效 |
| D8 | 编辑器预览和 Production 使用同一版本化 Renderer。 | 避免两套渲染逻辑造成预览与正式页面不一致。 | 当前有效 |
| D9 | Agent Tool、HTTP API、MCP 和事件集成都调用同一应用服务。 | 防止 Agent 专用路径绕过业务校验和 Policy。 | 当前有效 |
| D10 | Agent 身份、上下文、任务状态、事件、决策和审计由平台持久化。 | Provider Session 可替换，不是项目事实源。 | 当前有效 |
| D11 | Experience Kind 和 Channel 是独立概念。 | 产品目录可以同时服务 Web 和 API，门户也可以服务 Web 和 Mobile。 | 当前有效 |
| D12 | CMS 是结构化内容基础设施，不负责所有业务交易。 | 订单、支付、客户工单、库存等属于独立 Bounded Context 或外部系统。 | 当前有效 |
| D13 | 初期持久化遵循已验证的 EasyAdmin SQLite 基线；PostgreSQL 是完成验证后的生产目标。 | 不宣称未经验证的多实例或数据库保证。 | 当前有效 |
| D14 | 对外业务声明和来源数据必须保留 Provenance、Scope、单位、审核状态和批准信息。 | Agent 不得把推断/待确认内容悄悄转成已批准事实。 | 当前有效 |
| D15 | 高风险动作必须有明确 Policy 与人工授权。 | 自主续作不代表有权发布、改域名、披露凭证或删除数据。 | 当前有效 |
| D16 | 阶段一默认关闭“发布与审批”流程（`SITECREATOR_RELEASE_APPROVAL=false`），默认仅启用英文（`SITECREATOR_ENABLED_LOCALES=en-US`）。 | 当前以“保存即生效、单语言易用”为目标，避免不可变 Release 快照与人工审批拖慢日常编辑；不可变 Release 状态机与中英双语能力完整保留，两个配置项热更新即可恢复多语言与审批流程，翻译数据在停用期间原样保留。 | 当前有效 |
