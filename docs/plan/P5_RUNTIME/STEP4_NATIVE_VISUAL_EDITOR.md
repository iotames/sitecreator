# STEP4 — 原生 ESM Visual Editor 与结构化页面编辑

状态：部分实施（2026-12-28 更新）。已交付镜像（仿站）页面的所见即所得可视化装修，并收敛到单一工作台 `/sitecreator/cms`（旧 `/sitecreator/cms/visual` 302 跳转）；结构化 Page/Section/Component 编辑与主题令牌编辑仍待实施。

## 目标

提供免 Build 的可视化编辑能力：在真实渲染预览中直接点选内容并即时看到修改效果，保存后公开站点同步生效；后续覆盖结构化 Page/Section/Content/Theme 模型。

## 已实现（2026-12-26，2026-12-28 收敛为单一工作台）

- 入口：EasyAdmin 唯一菜单“SiteCreator / 站点装修” → `/sitecreator/cms`，顶部五域标签（页面装修 / 内容管理 / 品牌与全局 / 素材库 / 站点设置）；页面装修内“可视化 / 表单 / JSON”三模式共用同一份草稿与保存编排；旧 `/sitecreator/cms/visual` 由 HTTP 302 跳转到 `/sitecreator/cms?tab=pages&view=visual`。
- 预览：`GET /api/sitecreator/cms/preview` 复用公开站点同一 Renderer，在文本块前插入 `<!--cms:<hex(key)>-->` 定位注释（属性值内不插）；预览响应剥离 `<script>` 并带 CSP，`/static/` 引用经 `/api/sitecreator/cms/preview/static/{path}` 只读同源代理。
- 交互：三栏布局（页面列表 / 实时预览 / 内容属性）。预览 iframe 上覆盖父页面透明交互层，鼠标坐标按舞台缩放换算为 iframe 逻辑坐标；悬停与选中以父页面高亮框显示，滚轮与键盘（PageUp/PageDown/方向键/Home/End）滚动预览。
- 编辑范围：镜像页面文本块（默认语言 + `zh-CN` 翻译，翻译留空回退默认语言）、全站页头/页脚文本块、页面 SEO 标题与摘要、图片槽位替换/恢复（`data-cms-slot` 标注，支持 `brand:logo` / `brand:favicon` 全站品牌套装与素材库上传/去重/引用保护）；支持恢复原文、清空翻译、放弃修改、未保存离开提醒与 409 冲突提示。
- 保存：有全局文案改动时先 `PUT /api/sitecreator/cms/site` 再 `PUT /api/sitecreator/cms/page`，沿用乐观锁；保存后公开站点与 `dist/` 静态预览同步，无需重启进程。
- 响应式：桌面 1440 / 平板 768 / 手机 390 逻辑宽度，按可用宽度等比缩放并保持高亮框跟随；点击预览内链可切换到对应可编辑页面。
- WebUI 全部使用 HTML/CSS/原生 ESM，无 npm、Node、Vite、Bundler 或 TypeScript 编译。

## 实施步骤（剩余）

1. 结构化 Page/Section/Component 的页面树、组件选择器、属性面板与内容引用选择器（非镜像页面的现有表单编辑器之外）。
2. 从经过校验的 Manifest 加载 Component Editor Metadata，并把可视化编辑扩展到结构化页面。
3. 主题令牌编辑、Revision 对比、媒体/素材替换与审批工作流。
4. 无障碍（键盘可完成全部操作）与响应式全矩阵自动/人工验收。

## 验证

- `go test -count=1 ./apps/cms`、`lib/rendering` 单测与 `CGO_ENABLED=1 make ci`。
- Edge + Playwright 真实浏览器验收（1680×1000、1280×800 各一轮）：悬停/点击高亮、实时回显、放弃修改、滚轮与键盘滚动、三种视口、内链切页、页面 + SEO + 全局文案一次保存、中文翻译保存、409 冲突、返回表单入口；除冲突测试的 409 日志外 console error 0、页面异常 0、失败请求 0、破图 0。
- 源码资源检查：无 package.json / Lockfile，`node --check` 通过。

## 完成标准（整体）

用户可以创建/编辑结构化页面，并在不编译前端源码的情况下看到 Preview 更新。

## 未覆盖边界

- 非镜像（结构化）页面仍使用表单编辑器，不能在预览中直接点选。
- 不支持拖拽增删区块、图片/素材替换、Revision 对比与审批。
