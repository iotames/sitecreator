# STEP2 — Runtime Template 加载与开发热重载

状态：实施中

当前进展：`lib/rendering` 已实现受控目录 Go `html/template` 加载、静态 CSS/原生 ESM 与 `RenderStatic`；热重载与资源版本缓存失效待实施。

## 目标

运行时加载受控 Go Template 和静态 HTML/CSS/ESM 资源，使获准修改无需前端 Build 或通常意义上的 Go 进程重启即可显示在 Preview。

## 变更范围

- lib/rendering/templates/
- lib/rendering/assets/
- apps/delivery/preview/
- tests/runtime/

## 实施步骤

1. 定义 Asset Source Interface，支持 Workspace 和不可变 Release 两种实现。
2. 文件解析限定在规范化后的批准根目录；拒绝路径穿越和 Symlink 逃逸。
3. 使用白名单 Function Map 和上下文转义解析 Go html/template。
4. 跟踪内容与文件版本，仅失效受影响的 Template/Component Cache。
5. 为开发工作区提供显式失效接口和文件系统事件监听。
6. 按正确 Content Type 和 Cache Policy 服务当前批准版本的原生 ESM/CSS。
7. Production 读取不可变 Snapshot，不监听工作区。

## 验证

- `go test ./...`
- 临时工作区修改/重载测试。
- 验收：保存资源后再次请求 Preview，无需前端 Build 或进程重启即可观察新输出。

## 完成标准

开发修改安全生效；Production 输出保持不可变并以 Release Snapshot 为根。
