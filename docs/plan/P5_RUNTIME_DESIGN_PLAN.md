# P5 — 动态 Runtime 与可视化编辑设计方案

状态：部分实施（`lib/rendering` 已实现 Runtime Manifest/Route、Go Template 与镜像模板渲染、静态预览；镜像页面的所见即所得可视化装修（真实 Renderer 预览 + 文本块定位注释 + 点击编辑）已交付；Component Registry、结构化 Component/Section 编辑器与 Release Snapshot 待实施）；本文件是 P5 的设计依据。

## 一、目标

构建动态、免前端编译的体验 Runtime 和可视化编辑环境。保存内容、主题或获准的模板修改后，预览必须更新，不依赖 npm、Node.js、Bundler、Transpiler、Go 重编译或通常意义上的进程重启。

## 二、范围

- Runtime Manifest 和兼容性契约。
- 按 Experience、Environment、Channel 和 Locale 解析 Route/Resource。
- 运行时加载 Go html/template 及静态 HTML/CSS/原生 ESM 资源。
- 开发环境资源版本和缓存失效/重载。
- 不可变 Production Runtime Snapshot。
- 带版本的 Component/Section Manifest 和属性 Schema。
- 结构化 Visual Editor、Theme Token 和响应式预览（镜像文本块的点击式可视化装修已落地，共用公开 Renderer 与预览注入边界）。
- Editor、QA、Staging 和公开交付共用渲染路径。

## 三、设计决策

1. 浏览器展示使用 HTML/CSS/原生 JavaScript ES Modules；前端编译不是前置条件。
2. Go html/template 是 SEO 关键内容和安全数据绑定的服务端渲染基线。
3. 模板函数受限，资源路径必须限定在批准的 Project/Pack 目录。
4. 开发模式监测文件/内容版本变化，只失效受影响的缓存；保存不能重启 Go 进程。
5. Production 使用不可变的版本化资源快照，不能读取可变开发工作区。
6. 页面组合是有序、结构化且带版本的 Component/Section 列表，属性必须通过 JSON Schema 校验。
7. Editor Preview、浏览器 QA 和公开 Runtime 使用同一 Renderer 与 Component 实现。
8. 原始可信源码编辑是高级能力，需要审查、权限、测试和回滚；从参考网站提取的源码永不执行。
9. 原生 ESM 以 Module 形式服务；Asset 使用显式路径和 CSP。不得暗中引入 Runtime Bundling。

## 四、数据模型

RuntimeManifest、ComponentManifest、RouteDefinition、PageComposition、PreviewSession、RuntimeAssetRevision 和 ReleaseSnapshot。Release 必须绑定精确 Runtime/Component/Template/Content 版本及 Asset 校验和。

## 五、验收标准

- 获准的模板/资源变更无需前端 Build 或正常 Go 重启即可反映到 Preview。
- Working Copy 变化不影响不可变 Production 输出。
- 未知 Component 或 Schema 版本必须可见、安全地失败。
- 对同一 Release Snapshot，Editor 和公开 Renderer 输出一致。
- 响应式和键盘交互可由浏览器自动化测试。
