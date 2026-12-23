# STEP2 — 参考站点采集器（HTTP 与浏览器渲染）

状态：已实现。HTTP 与浏览器两种后端均可采集页面和静态资源并生成 manifest。

## 目标

给定参考网站，采集其前端页面与资源（HTML、CSS、JS、图片、字体、图标等），落盘为可交给智能体分析和重建的资产集合。

## 变更范围

- `lib/capture/`
- `cmd/sitecreator/main.go` 的 `capture` 子命令

## 实施步骤

1. **HTTP 采集**：页面队列、允许域名、深度与页数上限；解析 HTML 与 CSS 引用；递归处理 `@import`；按类别落盘并计算 SHA-256。
2. **浏览器渲染采集**：探测本机 Edge/Chrome，启动无头实例，通过自实现的最小 WebSocket + CDP 客户端驱动；采集渲染后的 DOM、网络响应体及页面引用。
3. **懒加载与补充资源**：页面加载后滚动触发懒加载；对浏览器未自动加载的 DOM/CSS 引用，使用 `Network.loadNetworkResource` 在页面上下文中读取资源流，避免字体等被当作下载而中止。
4. **清单与统计**：输出 `manifest.json`，记录模式、限额、页面、资源、跳过原因、失败项和总字节数。
5. **CLI**：`sitecreator capture <url> [--render] [--proxy url] [--browser path] [--out dir] [--max-pages N] [--max-depth N] [--max-assets N] [--allowed-hosts a,b] [--timeout 20s]`。

## 验证

- `cd lib/capture && go test -count=1 ./...`
- `cd lib/capture && go vet ./... && go test -race -count=1 ./...`
- `go test -count=1 ./cmd/sitecreator`
- Jianye 实采对照见 `STEP5_JIANye_FULL_AUDIT.md`。

## 完成标准

Fixture 站点与真实站点均能生成可核对的 manifest 与 raw 文件；失败和跳过项可解释；下游结构分析无需再次联网即可读取采集结果。
