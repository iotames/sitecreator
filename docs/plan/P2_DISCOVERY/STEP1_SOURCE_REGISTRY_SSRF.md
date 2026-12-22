# STEP1 — 来源登记与安全定位符策略

状态：待实施

## 目标

定义来源类型及安全登记机制。Web 来源必须防范 SSRF、DNS rebinding 和不安全重定向。

## 变更范围

- lib/discovery/source.go
- lib/discovery/policy.go
- apps/factory/discovery/
- lib/discovery/*_test.go

## 实施步骤

1. 建模 source key、来源类型、原始/规范化定位符、项目范围、权利/授权状态和检查策略。
2. 只允许明确列出的协议和受限内容类型。
3. 解析并校验每一个 A/AAAA 结果；拒绝 loopback、private、link-local、multicast、保留地址和元数据地址段。
4. 对重定向目标和实际连接目的地址重新校验。
5. 限制重定向次数、响应字节、执行时间、页面数、深度、并发数和每主机速率。
6. 持久化记录被拒绝、已访问和跳过的定位符及原因。
7. 凭证只保存引用，不得嵌入 URL。

## 验证

- `go test ./...`
- SSRF、DNS rebinding、替代 IP 表示、重定向到私网、超大响应和超时测试矩阵。

## 完成标准

不安全目的地址必须 Fail-closed；扫描预算和跳过原因可持久化；不存在无约束的任意 URL Fetch Tool。
