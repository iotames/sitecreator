# P5 — 动态 Runtime 与可视化编辑设计方案

状态：已验收归档（2026-12-30）。本文件是 P5 的设计依据与验收闭环；执行期 IMPL 与 STEP 文档已随验收删除。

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

落地实现：
- `sc_cms_release`（`internal/cmsstore` + `apps/cms`）：`id`、`project_key`、`digest`（SHA-256，唯一键 `(project_key, digest)`）、`status`（`pending` / `approved` / `rejected` / `published` / `archived`）、`site_version`、`page_count`、`created_by` / `created_at`、`decided_by` / `decided_at` / `decision_note`、`published_at`；索引 `(project_key, status, id DESC)`。同一快照被拒绝后可重新提交为 `pending`；发布时旧的 `published` 版本转 `archived`；回滚重新激活曾发布过的历史版本。
- 不可变快照目录 `<siteDir>/releases/<digest>/`：`runtime-manifest.json`、`content/site.json`、`content/pages.json`、`templates/**`、`static/**` 与 `release-manifest.json`（`schema_version`、`project_key`、`runtime_version`、`component_contracts`、`site_version`、`page_count`）。快照先写入临时目录、经 `rendering.LoadWithComponents` 编译校验并计算目录 SHA-256 后原子移动落盘。
- 页面结构 `PageContent.composition`、主题令牌 `SiteContent.design_tokens` 见 `docs/DATA_MODEL.md`。

## 五、验收标准

- 获准的模板/资源变更无需前端 Build 或正常 Go 重启即可反映到 Preview。
- Working Copy 变化不影响不可变 Production 输出。
- 未知 Component 或 Schema 版本必须可见、安全地失败。
- 对同一 Release Snapshot，Editor 和公开 Renderer 输出一致。
- 响应式和键盘交互可由浏览器自动化测试。

## 六、实施结果

- Runtime：`lib/rendering/runtime.go` 实现 RuntimeManifest / EnvironmentBinding / RouteResolver（Environment→Host→Channel→Locale→Route 确定性解析；生产绑定必须 `immutable_release` + `immutable` + `release_digest`；拒绝重复/歧义 Route）；`Hosts` 支持 `"*"` 通配绑定。`RuntimeVersion = "1.0.0"`。
- 资产与模板：`assetsource.go` 拒绝路径穿越与 Symlink 逃逸；`TemplateEngine` 按内容摘要缓存并热重载；`ReleaseAssetSource` 不可变并拒绝监听。
- 组件契约：`registry.go` + `components.go` 提供 8 个内置组件与 3 个 Section 契约（属性 JSON Schema、版本解析、Slot/MaxDepth 校验），由组合根显式注入 `apps/cms`。
- 结构化编辑：页面 `composition` 在保存时校验并持久化；WebUI 结构模式提供 Section/组件树、Slot、属性面板、素材/页面引用；主题令牌与修订对比可用。
- 审批与不可变 Release（2026-12-30 补齐）：`internal/cmsstore/release.go` 实现上述状态机；`apps/cms/release_service.go` 固化不可变快照；`apps/cms/runtime.go` 与 `site_server.go` 把 `RouteResolver` 接入公开站点——存在 active Release 时公开页面与 `/static/` 只读快照，无 Release 时直出工作区（开发直出模式）；保存只写工作区草稿，公开站点继续渲染最近发布快照，实现 Working Copy 与 Production 隔离。
- 发布 API 与权限：`GET /api/sitecreator/cms/releases`（`sitecreator.cms.read`）、`POST /api/sitecreator/cms/releases`（`sitecreator.cms.write`，提交候选）、`POST .../{id}/approve`、`.../reject`、`.../publish`、`.../rollback`（需 `sitecreator.cms.publish`）；写操作记录审计；`GET/PUT /api/sitecreator/cms/site` 响应附带 `active_release`。
- WebUI：新增“发布与审批”域（提交候选、批准/拒绝、发布上线、回滚、当前线上版本提示与状态摘要展示）；原“保存并发布”统一改为“保存草稿”，并明确保存只影响草稿。

## 七、验收结论与已知边界

- 结论：P5 的五条验收标准均有机器可判定的证据（单测 + 真实浏览器），已验收并归档；执行期 IMPL/STEP 已删除。
- 已验证（2026-12-30）：
  - `go test -count=1 ./...`（根模块全量）与全部嵌套模块、`go vet ./...`（根与全部嵌套模块）、`gofmt -l`、`go build ./...`、`git diff --check`、`node --check` 均通过；`lib/easyadmin` 测试通过；`CGO_ENABLED=1 go test -race -count=1 ./apps/cms -run TestCMSRelease` 通过。
  - `apps/cms` 新增 `TestCMSReleaseApprovalIsolationAndRollback`（提交、批准/拒绝、发布归档旧版本、回滚、公开站点与静态资源切换、工作区修改不影响已发布 Release、`GET /site` 暴露 active release）与 `TestCMSReleasePublishPermissionIsolation`（仅有 read/write 的用户可提交候选，但审批/发布/回滚返回 403；管理员可审批并发布）。
  - Edge + Playwright 隔离实例验收（非默认端口、临时数据库与临时站点目录，1440×900 视口）：提交发布候选 → 批准 → 发布上线 → 公开站点读取 Release 快照（静态资源 200）→ 修改工作区并保存草稿（预览显示草稿、公开站点仍为旧 Release）→ 再次提交/批准/发布（公开站点切换到新内容）→ 回滚恢复首个 Release；结构化编辑器：组件目录 8 个、创建结构化组合、添加 Section、保存草稿、结构预览渲染、公开站点不受工作区保存影响；预览视口 desktop/tablet/mobile（1440/768/390px）；三个父视口无横向溢出；键盘 Enter 激活模式按钮；可视化/表单/JSON/结构四模式可见交互控件均有可访问名称；console error 0、页面异常 0、失败请求 0。
- 已知边界（本期不做或无法自动化）：
  - 完整 WCAG 2.2 AA 人工审查（颜色对比度、屏幕阅读器朗读顺序等）尚未逐项执行；已覆盖可访问名称、键盘触发与响应式布局的自动化检查。
  - 结构编辑器以“上移/下移”按钮排序，不支持拖拽排序。
  - 非镜像页面不能在镜像可视化预览中直接点选；结构化组合使用独立 iframe 预览。
  - 尚未建立像素截图对比基线；真实 Jianye 站点尚未执行 Production 发布。
  - `lib/delivery` 是通用 Release/部署领域模型（质量门禁、Bundle、Deploy、Rollback 契约）；CMS 站点快照是本轮为内容+模板+静态资源固化的站点侧快照层，使用 `sc_cms_release` 与 `releases/<sha256>`，未强行复用 `lib/delivery` 的内存 Repository 与 zip Bundle 契约；后续接入真实部署时应在 `lib/delivery` 侧建立适配，避免 CMS 直接依赖部署实现。
