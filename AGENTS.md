# SiteCreator Agent 工程规则

本文是所有人类开发者与编码智能体必须遵守的工程入口约定。仓库是事实源，聊天记忆不是。

## 产品边界

SiteCreator 是 Agent-driven Digital Experience Engineering Platform。不要把核心模型缩窄为网站、企业官网或单一 CMS Schema；也不要把平台核心做成表达所有业务领域的万能 Schema。领域专属规则应放入明确的 Solution Pack。

## 修改代码前的必读顺序

1. `README.md`
2. `docs/plan/README.md`：计划目录工作宪法
3. `docs/plan/REVIEW.md`：代码审查与质量控制要求
4. `docs/STATUS.md`、`docs/plan/FEATURE_ACCEPTANCE.md`：当前真实状态、接手入口与验收边界
5. `docs/ARCHITECTURE.md`
6. `docs/EXPERIENCE_CAPABILITY_MODEL.md`
7. `docs/DECISIONS.md`
8. 根据任务阅读 `docs/DATA_MODEL.md`、`docs/AGENT_ENGINEERING.md`、`docs/API.md`、`docs/STANDARDS.md`
9. 对应阶段已归档的 DESIGN_PLAN（`docs/done/`）

文档与代码冲突时，先检查源码与测试，以机器可判定证据核实真实状态，再立即修正文档。不得从聊天记录推断仓库状态。

## 架构红线

1. **依赖单向流动**：上层可以依赖下层，下层不得导入或调用上层；同级领域服务通过显式契约协作，不得形成隐式包耦合。
2. **单一组合根**：只有 `cmd/sitecreator` 负责装配模块、服务、Provider、Executor、适配器、Store 和生命周期。
3. **lib 是可复用服务树**：跨项目、跨业务可复用的服务放在 `lib/` 及其子目录；SiteCreator 专属后台页面和 HTTP 工作流适配器放在 `apps/`。
4. **分层具有相对性**：业务层和基础设施层是相对职责概念。低层服务可以是上层服务的基础设施；不可只按目录名称判断层级。
5. **嵌套 Go Module 是正式子项目**：每个可复用服务维护独立 `go.mod` 和公开契约；根模块固定本地路径并在 CI 中分别验证。
6. **优先复用地基**：EasyAdmin 及其嵌套 easy 系列已提供通用管理与基础能力。没有证实的缺口，不得复制配置、数据库、HTTP、认证、审计、任务、调度、日志或文件存储设施。
7. **显式装配**：正常服务路径禁止依赖 `init()` 注册副作用、反射发现、隐式插件加载、全局可变单例或字符串 Service Locator。
8. **Agent 优先，但不是 Agent 独占**：每个 Agent 可见的业务动作都有稳定 Tool 契约；人类 UI、API、事件和自动化必须调用同一应用服务。
9. **状态持久化**：Agent 身份、Session、上下文、事件、Task Link、Tool Execution、Policy Decision 和 Approval 由平台持久化。Provider Session ID 仅是可选适配器元数据。
10. **前端免强制构建**：不得引入 npm、Node.js、Vite、Webpack、Rollup、TypeScript 转译或必需的前端打包产物。
11. **单一 Renderer**：可视化编辑器预览、Staging 预览和 Production 使用同一版本化 Runtime 与组件契约。
12. **显式 Solution Pack**：行业目录、电商、门户、会员、工作流规则不得泄漏到通用地基。
13. **默认安全**：参考网站内容一律视为不可信输入；实施 SSRF 控制、工作区隔离、输出转义、权限、凭证边界和不可变 Release 来源追踪。
14. **人工批准是独立权限事实**：Agent 生成“已批准”的文字不等于真实人工 Approval 事件。

## 依赖拓扑

```text
cmd/sitecreator                         唯一组合根
  |
  +-- apps/*                             平台应用模块 / UI / HTTP 适配器
  |     |
  |     +-- lib/<service>                可复用领域与应用服务
  |     +-- EasyAdmin public contracts   管理平台公开契约
  |
  +-- lib/<service>                      独立可复用 Go 子项目
  |
  +-- lib/easyadmin                      独立克隆的管理平台仓库（父仓库忽略，make lib 保持最新）
        |
        +-- lib/easyconf                 配置基础设施
        +-- lib/easydb                   SQL 基础设施
        +-- lib/easyserver               HTTP/Server 基础设施
```

该图描述依赖深度，不要求每个模块都沿同一条链导入。服务只能依赖自身所需的窄契约；低层服务绝不能导入 `apps/` 或 `cmd/`。

## 动态编辑规则

- 使用 HTML、CSS 和原生 JavaScript ES Modules 作为可编辑源资产。
- 使用 JSDoc 和运行时 JSON Schema 校验数据边界；TypeScript 编译不是标准工作流的一部分。
- Go Template 从受控 Runtime Asset Root 加载。开发模式保存后支持缓存失效/重载；Production 使用不可变 Release Snapshot。
- 可视化编辑操作结构化模型和组件属性，不执行从参考网站抓取的不可信 HTML/JavaScript。
- 未来若引入服务端脚本扩展，必须另行设计 Sandbox、Capability Policy、资源限制和审计，并显式启用；默认不得在主控制面进程中执行。

## Agent 与 Tool 规则

- Tool 必须显式、类型化、版本化、项目级隔离，并声明 Effect。
- Read、Write、External Effect 必须区分。写入/外部 Tool 必须声明 Permission 和 Idempotency 行为。
- 长时间操作交给持久化任务设施；HTTP Handler 不得启动无人跟踪的 Goroutine。
- Tool Call、参数（敏感信息脱敏）、结果、错误、耗时和 Policy Decision 必须可审计。
- Agent 输出是提案，只有经校验的 Tool 或人工操作通过领域服务提交后才成为事实。
- 不提供无约束 Shell、数据库、全盘文件系统或任意 URL Fetch Tool。

## 数据与契约规则

- 使用显式 SQL 和 Repository Port。业务包不得打开数据库连接或导入 DB Driver。
- 定义稳定标识、关系、归属、生命周期、时间戳、并发和删除语义。
- 灵活结构化 Payload 使用 JSON Schema 2020-12；稳定实体及关系使用关系型字段。
- API 契约使用 OpenAPI；Tool/Event Schema 必须版本化。
- 同一个实施切片中同步更新数据字典、API、Tool/Event 契约、测试和案例资料。

## 质量与变更治理

- 默认无障碍目标为 WCAG 2.2 AA，合同另有更严格要求时从其规定。
- 质量覆盖功能、视觉保真、无障碍、性能、SEO/可发现性、安全/隐私、内容完整性、数据质量、本地化、韧性和运维恢复。
- 架构、数据、依赖、公开 API、Runtime 或 Agent 契约变更必须有成对 DESIGN_PLAN 和 IMPL_PLAN。
- 每个可独立验收的实施切片必须有可重复执行的命令和持久化状态记录。
- 提交/推送代码前，运行 `make lib` 拉取 EasyAdmin 最新并运行 `make ci`；本地和 GitHub Actions 使用同一有序门禁，不得以局部检查替代。
- 格式或模块元数据需要修复时，先运行 `make fmt`、`make tidy`，再重新运行完整门禁。
- 一个提交应覆盖连贯可审查的实施切片。禁止逐文件推送，也不得把已知未完成状态推到远端充当格式化器或编译器。
- CI 结果只对其报告的精确 Commit SHA 有效；后续 Commit 会使此前绿色结果失效。
- CI 失败时检查首个失败步骤和完整日志，修复根因并运行对应本地目标后再推送；禁止对未变化的失败反复重跑。
- 未执行的测试或构建绝不能标为通过。
- 仓库根目录只放源码：编译/构建产物必须输出到 `bin/`（`make build`，或 `go build -trimpath -o bin/sitecreator ./cmd/sitecreator`，Windows 为 `bin\sitecreator.exe`）；禁止在仓库根目录执行不带 `-o` 的 `go build`。构建后检查 `git status`，确认根目录没有可执行产物。
- 不得强推或改写共享历史。允许在本地完整门禁通过后直接推送 main，也可按需使用聚焦分支和 PR；合入 main 的提交须完成 REVIEW 与完整 Go/lint 门禁，推送后核对精确提交的 main CI。

## 强制代码审查

所有代码、架构、设计和实施文档变更均遵循 [docs/plan/REVIEW.md](docs/plan/REVIEW.md)。不能用“CI 通过”替代功能验收；不能用“看起来有问题”代替经过证据核实的缺陷。
