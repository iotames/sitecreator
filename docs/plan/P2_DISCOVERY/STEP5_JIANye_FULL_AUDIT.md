# STEP5 — Jianye 仿站采集与重建基线

状态：第一轮采集完成；结构分析、Blueprint 与站点实例待实施。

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

## 后续步骤

1. 基于 `manifest.json` 与 raw 文件分析页面模板、公共头尾、区块与可复用组件。
2. 提取设计令牌（颜色、字体、间距、断点）与内容字段/关系。
3. 产出 Blueprint：前端模块契约、CMS 数据模型、路由与内容映射。
4. 生成独立免编译前端模板与 EasyAdmin CMS 内容实例。
5. 使用同一 Runtime 验证预览与发布一致性，并补齐结构与重建回归测试。

## 完成标准

结构分析结果可重复生成，Blueprint 与 CMS 模型可审查；站点实例可从采集资产出发完成模板化重建，且不执行参考站点的不可信脚本作为控制面逻辑。
