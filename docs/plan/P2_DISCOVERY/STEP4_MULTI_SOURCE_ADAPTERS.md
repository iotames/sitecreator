# STEP4 — 文档、仓库、数据集与 API 适配器

状态：待实施

## 目标

在保留适配器特有来源信息的前提下，将公共证据采集扩展到公开网站以外的来源。

## 变更范围

- lib/discovery/adapters/
- docs/STANDARDS.md
- testdata/sources/

## 实施步骤

1. 定义 SourceAdapter 和 EvidenceSink 契约。
2. 增加 PDF/Office/文本文档适配器，保留页码/段落锚点。
3. 增加代码仓库适配器，保留 Commit/Tree/File/Line 来源。
4. 增加 OpenAPI/JSON Schema 适配器，生成 Operation 和 Schema 清单。
5. 增加 CSV/JSON/JSONL 数据集适配器，识别编码、表头、类型和异常。
6. 所有来源数据均视为不可信输入，并受资源限额约束。
7. 为每个来源保留版本、Commit、ETag、时间和校验和。

## 验证

- `go test ./...`
- 使用固定文档、代码仓库、API 和数据集 Fixture 执行适配器契约测试。

## 完成标准

所有适配器都产出统一 Capture/Finding 记录，并保留来源特有的证据锚点。
