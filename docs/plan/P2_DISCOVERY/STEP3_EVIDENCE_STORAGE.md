# STEP3 — 不可变采集件与证据存储

状态：待实施

## 目标

保存被检查来源的精确内容及元数据，使发现结果可重建、可独立审查。

## 变更范围

- lib/discovery/evidence.go
- apps/factory/discovery/store/
- db/migrations/
- docs/DATA_MODEL.md

## 实施步骤

1. 定义 SourceCapture、SourceAsset、CrawlEdge 和 EvidenceFinding Repository Port。
2. 通过 EasyAdmin Storage 保存 HTML、文本、DOM、截图、文档和 API 响应。
3. 持久化 SHA-256、采集时间、定位符、MIME、大小、提取器版本和权利状态。
4. 按校验和对二进制对象去重，同时保留每个来源关系。
5. Capture 创建后不可修改；修正必须创建新 Capture。
6. 增加保留/删除策略，并尊重审计留存和法律保全。
7. 为页面、DOM Selector、行、区域或文档页定义稳定证据锚点。

## 验证

- `go test ./...`
- 校验和、大小、去重、权限、保留和恢复测试。

## 完成标准

系统重启后，Finding 仍可关联不可变 Capture 和精确证据锚点。
