# P5 — 动态 Runtime 与可视化编辑实施计划

状态：部分实施。Runtime Manifest/Route、Go Template 渲染、按模板签名重载、SQLite 内容持久化、原生 ESM 结构化编辑、公开预览，以及镜像页面的所见即所得可视化装修（单一工作台 `/sitecreator/cms` 的页面装修域，旧 `/sitecreator/cms/visual` 302 跳转；共用公开 Renderer 的预览接口 + 文本块定位注释 + 图片槽位/品牌套装 + 乐观锁保存）已实现；独立 Component Registry、结构化 Component/Section 编辑、完整主题令牌编辑、Production Release Snapshot 与质量门禁尚未实现。

| STEP | 交付物 | 依赖 | 验证 |
|---|---|---|---|
| 1 | Runtime Manifest、Instance 绑定和 Route Resolver | P3 | Route、Locale、兼容性和访问测试 |
| 2 | Runtime Template/静态资源加载器及开发热重载 | P3、P4 | 无重启/Build 的编辑与重载验收 |
| 3 | 带版本的 Component/Section Registry 和 Schema 校验 | STEP1–2 | 兼容性、组件缺失和无效属性测试 |
| 4 | 原生 ESM Visual Editor 和结构化页面组合（镜像文本块可视化装修已交付；结构化组合待实施） | P4 | 浏览器交互及 Editor Round-trip 测试 |
| 5 | 共享 Renderer、SEO/无障碍和公开预览一致性 | STEP1–4 | 截图一致性、WCAG 检查和 Route 测试 |

不得引入 package.json、Lockfile 或生成式前端 Bundle。Production Release 将源码资源复制到不可变 Snapshot，并记录校验和。

> 2026-12-29：STEP1、STEP2、STEP3、STEP5 已落地于 lib/rendering 并通过单测；STEP4 结构化编辑器 UI 待实施。
