# SiteCreator 阶段计划索引

本文件是 SiteCreator 阶段索引。计划目录通用工作流程和生命周期规则，以同目录的 `README.md`（计划目录工作宪法）为准。

## 一、总体计划文档

- `SITECREATOR_DESIGN_PLAN.md`：平台产品与架构总体设计依据。
- `SITECREATOR_IMPL_PLAN.md`：全局阶段顺序和实施红线。
- `TODO.md`：当前执行状态、依赖、阻塞和下一步。
- `Pn_*_DESIGN_PLAN.md`：各阶段设计依据。
- `Pn_*_IMPL_PLAN.md`：受该阶段设计约束的实施切片。
- `STEPn_*.md`：位于 `docs/plan/<PHASE>/` 的可独立验收工作单元。

DESIGN_PLAN 定义目标、边界、数据/接口契约、决策和验收；IMPL_PLAN 定义范围、顺序、风险和验证；STEP 定义具体动作、文件锚点、命令和完成标准。

## 二、阶段索引

| 阶段 | 设计方案 | 实施计划 |
|---|---|---|
| P1 Agent Runtime | P1_AGENT_RUNTIME_DESIGN_PLAN.md | P1_AGENT_RUNTIME_IMPL_PLAN.md |
| P2 Discovery 与证据 | P2_DISCOVERY_DESIGN_PLAN.md | P2_DISCOVERY_IMPL_PLAN.md |
| P3 Blueprint 与 Design System | P3_BLUEPRINT_DESIGN_PLAN.md | P3_BLUEPRINT_IMPL_PLAN.md |
| P4 Content、Asset 与 Workflow | P4_CONTENT_DESIGN_PLAN.md | P4_CONTENT_IMPL_PLAN.md |
| P5 Dynamic Runtime 与 Authoring | P5_RUNTIME_DESIGN_PLAN.md | P5_RUNTIME_IMPL_PLAN.md |
| P6 Quality、Release 与 Operations | P6_QUALITY_RELEASE_DESIGN_PLAN.md | P6_QUALITY_RELEASE_IMPL_PLAN.md |
| P7 Solution Pack 与平台通用性 | P7_SOLUTION_PACKS_DESIGN_PLAN.md | P7_SOLUTION_PACKS_IMPL_PLAN.md |

## 三、SiteCreator 执行规则

1. 恢复工作前检查 Branch、Worktree、EasyAdmin 版本（`lib.lock`）、代码、测试和计划文件。
2. 新工作从 main 开始；可直接在 main 上验证后推送，也可按需保留一个活动实现分支，不得遗留未合并分支。
3. 每个仍存在的功能分支必须包含 `docs/plan/README.md`。
4. 使用 PR 时，合并提交在目标分支验证后立即删除源功能分支；直接推送 main 不产生源分支。不得删除 main 或未合并的活动分支。
5. 没有源码锚点和通过的验证命令，不得标记为已实现。
6. 长任务复用 EasyAdmin Durable Task Center，不另建通用 Scheduler。
7. 参考数据、推断、已验证事实、素材权利和人工审批必须分开记录。
8. Production Publish、DNS/域名变更、凭证披露和破坏性操作必须明确授权。

P0 平台基础、P1 Agent Runtime 初版和 P2 采集/分析/站点实例初版已进入 main；当前 `main` 已打通 Jianye 本地 CMS、版本恢复和公开仿站同步。P1 生产治理与 P4–P7 仍按依赖顺序推进。
