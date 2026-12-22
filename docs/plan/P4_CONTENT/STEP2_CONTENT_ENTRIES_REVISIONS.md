# STEP2 — Content Entry、Revision 和关系

状态：待实施

## 目标

实现可复用内容实体及不可变 Revision 历史，并支持类型化关系。

## 变更范围

- lib/content/entries/
- lib/content/relations/
- apps/cms/api/
- db/migrations/
- docs/DATA_MODEL.md

## 实施步骤

1. 使用稳定公开 Key 实现 Entry 的创建、读取、更新和查询。
2. 保存不可变 Revision，并记录 Schema Version、Actor 和 Provenance。
3. 草稿更新使用乐观并发控制。
4. 实现类型化关系和 Taxonomy 绑定，并校验数据归属。
5. PageComposition 与 Content Entity 保持独立。
6. 提供列表、详情、Revision Diff 和恢复为新 Revision 的 API。
7. 在 Service 和 Repository 层校验 Project/Experience Scope。

## 验证

- `go test ./...`
- 事务、乐观并发、跨项目访问和关系完整性测试。

## 完成标准

同一产品/文章/实体可被多个页面引用，不会复制多个事实源字段。
