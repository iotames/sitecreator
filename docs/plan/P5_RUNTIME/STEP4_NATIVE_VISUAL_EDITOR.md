# STEP4 — 原生 ESM Visual Editor 与结构化页面编辑

状态：待实施

## 目标

提供免 Build 的可视化编辑能力，用于编辑结构化 Page/Section/Content/Theme 模型，并支持响应式预览和即时保存反馈。

## 变更范围

- apps/cms/webui/
- webui/pages.js
- lib/rendering/editor-contract/
- docs/API.md

## 实施步骤

1. 构建页面树、Section 列表、Component 选择器、属性面板和内容引用选择器。
2. 只使用 HTML/CSS/原生 ESM；不得依赖 npm、Node、Vite、Bundler 或 TypeScript 编译。
3. 从经过校验的 Manifest 加载 Component Editor Metadata。
4. 通过 CMS API 持久化结构化修改，并使用乐观版本检查。
5. 增加响应式 Viewport 预览和可访问的键盘交互。
6. 源码编辑作为独立特权工作流；Editor 的规范状态仍是结构化数据。
7. 支持保存、丢弃、Revision 比较和 Preview 缓存失效。

## 验证

- `go test ./...`
- 浏览器交互测试和模型 Round-trip 测试。
- 检查源码资源，确认没有 Package Manifest 或 Build 要求。

## 完成标准

用户可以创建/编辑结构化页面，并在不编译前端源码的情况下看到 Preview 更新。
