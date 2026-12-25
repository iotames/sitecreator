# SiteCreator 执行 TODO

**状态日期**：2026-12-25
**当前状态**：Jianye 本地仿站（64 路由、镜像模板 + 文本块编辑、中英双语）、EasyAdmin CMS、版本历史/恢复、内容快照导出/导入、公开运行时与 `dist/` 同步已可用并完成本地验收，部署文件清单与备份恢复流程见 `docs/DEPLOY.md`；下一步继续平台生产能力，不重复建设已完成的本地 CMS 闭环。

## 一、已完成并保留的基线

- P0 平台基础、唯一组合根、领域契约、EasyAdmin 集成与基础工程门禁。
- P1 Agent Runtime 初始实现：Executor/Registry/Supervisor、Session/Event/Checkpoint/Handoff、Tool Dispatcher、Policy Port、Task Center 适配和 SQLite 集成测试。
- P2 采集、分析、Blueprint 初版与独立免编译站点实例：`lib/capture`、`lib/analysis`、`lib/rendering` 及 CLI。
- Jianye 本地 CMS 闭环：镜像采集脚本 `tools/mirror/build.py`、镜像模板渲染与文本块、SQLite 持久化、页面/站点版本与恢复、乐观并发、权限/同源保护、EasyAdmin 管理页面、公开仿站运行时与静态预览同步。
- CMS 内容运维：`sitecreator export` / `sitecreator import` 内容快照往返（覆盖保护、版本衔接、站点文件同步与 `dist/` 重建）、`docs/DEPLOY.md` 部署与备份说明，以及 `tools/mirror` 的 Jianye 试点专用边界说明。

## 二、下一实施顺序

### P1：生产治理（优先）

1. 实现真实 Project/Resource Permission Policy Adapter 与一次性 Approval Verifier，覆盖 Allow/Deny、过期、重放、并发和审计，保持 Fail-closed。
2. 接入至少一个真实 Provider/Executor Adapter，覆盖凭证引用、健康检查、超时/取消、断连、输出上限和脱敏。
3. 提供认证后的项目级 Run Submit/Application Service，确保身份只来自认证上下文。
4. 补齐 Task Center 的 Timeout、队列饱和、Worker 启停、故障窗口和重启对账；实现 MCP Adapter 与 HTTP Parity。

### P4–P7：在 P1 边界稳定后推进

| 阶段 | 下一工作项 | 完成标准 |
|---|---|---|
| P4 | 通用内容类型/条目/关系、Asset 权利与来源、本地化、Editorial、Jianye Catalog/Inquiry | Schema、SQL、API、权限、迁移与端到端测试齐备 |
| P5 | Component Registry、主题令牌与完整可视化编辑、Preview/QA/Production 共享 Renderer | 结构化编辑 Round-trip、模板/资源热更新与浏览器验收通过 |
| P6 | 质量门禁、不可变 Release、Deploy 与 Rollback | 可复现构建、审批、发布、回滚和审计闭环 |
| P7 | Pack Registry、Jianye B2B Pack、第二种 Experience 与 Pack Upgrade | Pack 版本、兼容性和升级路径可验收 |

## 三、Jianye 试点边界

当前可管理 64 条路由（34 个产品、13 个分类、2 个博客索引、5 篇文章、8 个指南/内容页、1 个作者页和首页）、站点设置、镜像文案文本块（页面 3439 条 + 页头/页脚全局 45 条，含中文翻译）、完整 JSON；非镜像页面仍保留区块/卡片/按钮编辑；页面历史支持恢复为新版本。当前未实现完整产品目录/询盘领域模型、素材授权流转、自动化无障碍/视觉回归、不可变 Release 和生产发布。

不得虚构产品单位、证书有效性、测试结果、商业承诺、性能指标或素材使用权。

## 四、执行规则

- 以仓库源码、测试和文档为事实源；未验证的能力不得标记为通过。
- 修改代码后同步更新相关文档，不保留已失效的交接记录或流水账。
- 提交前按 `docs/plan/REVIEW.md` 审查，并运行根模块、受影响嵌套模块和前端语法检查。
- `main` 允许直接推送，也可按需使用聚焦分支；提交或推送仅在用户明确要求时执行。
- Production 发布、DNS/域名变更、凭证披露和破坏性操作必须明确授权。
