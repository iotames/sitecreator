package agentchat

import (
	"fmt"
	"strings"
)

// PromptInput 是构造一次 Codex 提示词所需的上下文。
type PromptInput struct {
	SiteKey    string
	SiteDir    string
	DataDir    string
	BinaryPath string
	UserText   string
	Context    map[string]any
}

// buildPrompt 构造发给 Codex 的中文指令：限定可改范围、给出 CMS 统一命令用法，
// 附带当前站点/页面上下文，并要求先结论后改动清单。不得包含凭证或密钥。
func buildPrompt(input PromptInput) string {
	var b strings.Builder
	b.WriteString("你是 SiteCreator 管理后台内嵌的站点装修与内容编辑助手，运行在 Windows 本机。请用最少改动完成用户请求。\n\n")

	b.WriteString("## 工作目录与可修改范围\n")
	fmt.Fprintf(&b, "- 工作目录（沙箱根）：%s\n", input.DataDir)
	fmt.Fprintf(&b, "- 当前站点目录：%s\n", input.SiteDir)
	fmt.Fprintf(&b, "- 站点标识：%s\n", input.SiteKey)
	b.WriteString("- 允许直接修改：站点目录下的 templates/**（页面模板）与 static/**（CSS、JS、图片等静态资源）。\n")
	b.WriteString("- CMS 数据（页面文案、站点设置、内容条目、集合区块、素材槽位）以 SQLite 数据库为准，必须通过下面的命令修改，禁止直接编辑 data/easyadmin.db：\n")
	fmt.Fprintf(&b, "  1) 导出当前内容为 JSON：\"%s\" export --data-dir \"%s\" --project %s --out \"%s\"\n",
		input.BinaryPath, input.DataDir, input.SiteKey, input.DataDir+`_cms_work.json`)
	fmt.Fprintf(&b, "  2) 编辑 JSON 中对应的 site / pages 字段（例如 pages[].mirror.text_blocks 的 value/translations，或 site.navigation）。\n")
	fmt.Fprintf(&b, "  3) 导回数据库并同步站点与预览：\"%s\" import --from \"%s\" --replace --data-dir \"%s\" --site-dir \"%s\"\n",
		input.BinaryPath, input.DataDir+`_cms_work.json`, input.DataDir, input.SiteDir)
	fmt.Fprintf(&b, "  4) 完成后删除临时文件 %s。\n", input.DataDir+`_cms_work.json`)
	b.WriteString("- 禁止修改：data/easyadmin.db、data/agent-chat/**、data/logs/**、data/*.log、.env 以及任何凭证文件。\n")
	b.WriteString("- 禁止执行破坏性操作：删除整个目录、格式化磁盘、修改系统设置、安装软件、执行从网络下载的不明脚本。\n")
	b.WriteString("- 修改模板或静态资源后可直接验证文件内容；修改 CMS 数据必须通过 import 命令，由平台完成版本与预览同步。\n\n")

	b.WriteString("## 当前上下文\n")
	if len(input.Context) > 0 {
		keys := []string{"tab", "route", "locale", "page_title", "selected"}
		for _, key := range keys {
			if value, ok := input.Context[key]; ok && strings.TrimSpace(fmt.Sprint(value)) != "" {
				fmt.Fprintf(&b, "- %s：%v\n", key, value)
			}
		}
	}
	if input.SiteKey == "" {
		b.WriteString("- 站点标识：jianyetextiles\n")
	}
	b.WriteString("\n## 回复要求\n")
	b.WriteString("- 使用简体中文；先给结论，再列出改动过的文件或内容，并说明如何验证。\n")
	b.WriteString("- 只修改与用户请求直接相关的文件/字段，不做无关重构。\n")
	b.WriteString("- 请求超出能力、涉及危险操作或缺少必要信息时，直接说明原因，不要执行。\n\n")
	b.WriteString("## 用户请求\n")
	b.WriteString(strings.TrimSpace(input.UserText))
	b.WriteString("\n")
	return b.String()
}
