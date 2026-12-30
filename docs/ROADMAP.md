# SiteCreator 路线图

路线图以能力为驱动，不绑定某一种 Experience Kind。Jianye 是第一个真实验收项目，不是平台边界。

| 阶段 | 重点 | 主要交付物 | Jianye 验证 | 详细计划 |
|---|---|---|---|---|
| P0 | 平台架构和基础 | Go 入口/组合、EasyAdmin、嵌套 Go 服务、Agent 基础契约、通用 Experience Kind/Blueprint 基础、CI 和审计基线 | B2B 产品目录画像和初始证据 | SITECREATOR_* |
| P1 | 持久化 Agent Runtime | Executor、Session/Event、Dispatcher、权限、幂等、任务/审计集成、恢复、MCP | 扫描、Blueprint、CMS 和 QA 的 Agent 角色与受治理工作 | `docs/done/P1_AGENT_RUNTIME_DESIGN_PLAN.md`（已验收归档） |
| P2 | 多源发现 | Web/文档/仓库/API 检查、安全采集、证据图和发现项 | Jianye 完整路由/产品/素材/交互/声明清单 | `docs/done/P2_DISCOVERY_DESIGN_PLAN.md`（已验收归档） |
| P3 | Experience Blueprint | 目标、Audience、Journey、IA、领域模型、Design System、集成、质量和审批 | 已批准 Jianye B2B 发现/询盘 Blueprint | `docs/done/P3_BLUEPRINT_DESIGN_PLAN.md`（领域层已验收，接入待办） |
| P4 | 内容、素材和工作流 | JSON Schema 内容、Revision、关系、本地化、素材权利/来源、编辑和表单工作流 | 面料目录、服装应用、公司声明和寄样申请 | `docs/done/P4_CONTENT_DESIGN_PLAN.md`（领域层已验收，接入待办） |
| P5 | 动态 Runtime 与编辑 | Runtime Manifest、可重载 Go Template、原生 ESM Editor、Component Registry、共享 Renderer、审批与不可变 Release | 无需编译保存即预览的 Jianye 页面与工作流 | `docs/done/P5_RUNTIME_DESIGN_PLAN.md`（已验收归档） |
| P6 | 集成、质量和交付 | Connector、Webhook/Sync、功能/视觉/无障碍/数据/安全/SEO QA、不可变 Release、Deploy、Rollback | 完整 QA 和 Release Candidate；未经授权不得公开发布 | `docs/done/P6_QUALITY_RELEASE_DESIGN_PLAN.md`（领域层已验收，接入待办） |
| P7 | Solution Pack 与通用性 | Pack Manifest、B2B 目录/询盘 Pack、第二种 Experience 验证及升级 | 提取可复用 B2B 纺织 Pack，并验证另一种 Experience Kind | `docs/done/P7_SOLUTION_PACKS_DESIGN_PLAN.md`（领域层已验收，接入待办） |

## Jianye 试点完成定义

1. 完整路由/来源/素材/分页扫描，并与带时间戳的证据核对。
2. 产品、内容、媒体、声明、权利及业务数据清单经过审查。
3. Blueprint、数据模型、Journey、Design System 和 Quality Profile 获得批准。
4. CMS/目录/询盘服务及编辑能力可用。
5. 免前端构建 Runtime 和 Visual Editor 保存后立即预览；正式环境使用同一 Renderer。
6. 功能、视觉、响应式、无障碍、数据完整性、安全、SEO 和性能验收通过。
7. 不可变 Release Candidate、审批记录和已验证回滚目标齐备。
8. 可复用 B2B Solution Pack 可安装到干净的 Project。
9. 第二种明显不同的 Experience Kind 成功使用共享平台核心。

Production Publish、Domain/DNS 变更及受保护素材的复用都需要明确授权/权利确认。
