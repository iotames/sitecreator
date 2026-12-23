# STEP5 — Jianye 仿站采集与重建基线

状态：采集、结构分析、Blueprint 初版、站点实例和本地 EasyAdmin CMS 闭环已完成；视觉/无障碍验收、素材授权和不可变 Release 待补齐。

## 目标

以 `https://jianyetextiles.com/` 为实战案例，跑通“采集 → 结构分析 → Blueprint → 独立前端模板 + EasyAdmin CMS”的模板化重建链路。

## 第一轮采集结果（2026-12-23）

命令（本机代理）：

```bash
go run ./cmd/sitecreator capture https://jianyetextiles.com/ \
  --render --proxy http://127.0.0.1:7897 \
  --out data/captures/jianyetextiles \
  --max-pages 20 --max-depth 2 --max-assets 600 --timeout 40s
```

结果：

- 页面 20、资源 600：成功 598、失败 2（源站 WooCommerce `star.eot?`、`WooCommerce.eot?` 返回 HTTP 错误）；
- 分类：CSS 84、JS 77、图片 393、字体 39、其他 7，约 120MB；
- 落盘：`data/captures/jianyetextiles/raw/` 与 `manifest.json`（含 SHA-256、引用关系、跳过原因）；
- 覆盖范围：首页、Production Center 等站内导航页，受页面上限 20 约束，非全站穷举。

## 当前实现结果

- `lib/analysis` 与 `sitecreator analyze` 生成 `analysis.json` 和 `blueprint.json`：20 页、72 个区块、7 类内容类型。
- `lib/rendering` 与 `sitecreator generate` 生成独立站点实例、Go 模板、结构化内容与 `dist/` 静态预览；当前 Jianye 运行实例为 60 条路由（33 个产品、13 个分类、6 篇文章、6 个指南/内容页、首页、博客索引、联系页），由全量采集结果构建。
- `apps/cms`、`internal/cmsstore` 和 `apps/webui` 接入 EasyAdmin：SQLite 内容与版本、页面/站点管理、历史恢复、公开仿站 `127.0.0.1:19528` 和保存后 `dist/` 同步已打通。

## 后续步骤

1. 补齐固定样本与重建链路回归测试，明确结构分析推断与事实边界。
2. 基于当前 CMS 页面/区块模型补齐产品目录、素材权利与业务字段。
3. 在已完成的全站资源/关键页桌面与移动端验收基础上，补齐自动化视觉回归与 WCAG 无障碍验收。
4. 引入不可变 Release、发布/回滚和独立 Component Registry，验证 Preview 与 Production 一致。

## 完成标准

结构分析结果可重复生成，Blueprint 与 CMS 模型可审查；站点实例可从采集资产出发完成模板化重建，且不执行参考站点的不可信脚本作为控制面逻辑。
