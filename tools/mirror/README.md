# Jianye 官网镜像采集工具

`build.py` 通过本机代理（默认 `http://127.0.0.1:7897`）使用 Edge/Playwright 渲染 `https://jianyetextiles.com/`，把源站页面 DOM、CSS、图片、字体、图标复制到本地站点实例，并将可见文本替换为 CMS 可编辑占位标记。

## 依赖

- Python 3.11+
- `playwright`、`lxml`、`requests`
- 本机 Microsoft Edge

## 用法

```powershell
$env:PYTHONIOENCODING = "utf-8"
python tools/mirror/build.py
# 仅调试某些路由
python tools/mirror/build.py --only /,/about-us-3
```

## 产出（运行数据，已被 .gitignore 忽略）

- `data/sites/jianyetextiles/templates/mirror/*.html`：带 `@@CMS:*@@` 文本标记的镜像模板
- `data/sites/jianyetextiles/static/source/**`：按源 URL 摘要命名的本地 CSS、图片、字体、图标
- `data/sites/jianyetextiles/content/pages.json`：镜像页面文档与文本块（英文 + 预填中文）
- `data/sites/jianyetextiles/content/site.json`：`mirror_blocks` 全局页头/页脚文案
- `data/sites/jianyetextiles/runtime-manifest.json`：`mirror_templates` 与路由表

## 处理规则

- 只保留真实官网内容页：排除 WooCommerce 系统页、portfolio 占位页、portfolio 分类法页。
- 不复制源站 JavaScript；第三方分析、翻译、聊天、表单脚本全部移除，交互由 `static/js/mirror.js` 提供。
- 源站 CSS 中的 `url()`、`@import` 全部改写为本地哈希资源；资源抓取失败时写入空 data URI，避免运行时回源。
- 页头/页脚文本使用 `g:` 全局 key，修改一次全站生效；正文使用 `p:<slug>:<hash>` key。
- 所有文本块中文默认值先填充英文，留空时渲染层自动回退英文。
- 重复执行会保留已有页面与全局文本块的编辑值；如需彻底重建，先删除 `data/easyadmin.db` 让 CMS 重新灌入种子。
- 源站未声明 favicon 时模板会写入 `<link rel="icon" href="data:,">`，避免浏览器自动请求 `/favicon.ico` 得到 404。

## 源站 JS 移除后的受控交互

`static/js/mirror.js` 负责：轮播布局与前后切换、FAQ 手风琴、图片灯箱、移动端抽屉菜单、悬浮 WhatsApp/Email、回到顶部、表单禁提交、`#` 链接保护。
