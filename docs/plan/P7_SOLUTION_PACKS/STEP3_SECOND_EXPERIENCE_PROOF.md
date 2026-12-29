# STEP3 — 第二个明显不同的 Experience 验证

状态：延期（2026-12-29 评估：当前无第二个真实 Experience 需求；通用性已由 Pack 装载/依赖/升级测试覆盖，出现真实第二站点需求后再实施）

## 目标

通过实现第二种 Experience Pattern，验证平台并非意外地专门服务 B2B 产品目录/官网。

## 变更范围

- examples/second-experience/
- docs/case-studies/second-experience/
- tests/solutionpacks/second-experience/

## 实施步骤

1. 选择不同的 Experience Kind，优先考虑知识/文档中心或客户门户。
2. 定义其 Audience、Journey、IA、Domain Model、Quality Profile 和 Blueprint。
3. 复用 Project、Discovery、Blueprint、Content、Asset、Runtime、Agent、Quality 和 Release 基础能力。
4. 只使用通用/共享 Pack 及其自身 Solution Pack；不得导入或依赖 Jianye。
5. 验证 Jianye 试点未覆盖的独立交互和数据模型。
6. 记录平台缺口，只将真正通用的改动回馈到 Platform Core。

## 验证

- `go test ./...`
- 依赖扫描证明不存在 Jianye 专属包导入。
- 第二个 Experience 端到端验收套件。

## 完成标准

第二个 Experience 能复用 Platform Core，而不是复制 Catalog Workflow 或 Jianye 数据。
