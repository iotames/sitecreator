package cms

import (
	"strings"

	"github.com/iotames/sitecreator/lib/rendering"
)

// releaseApprovalEnabled 返回是否启用「不可变 Release + 人工审批」发布流程。
// 默认关闭：关闭时保存草稿即驱动公开站点，Release 写接口返回冲突错误。
func (m *Module) releaseApprovalEnabled() bool {
	if m == nil || m.releaseApproval == nil {
		return false
	}
	return *m.releaseApproval
}

// allowedLocales 返回当前允许启用的站点语言集合；未配置或配置非法时回退为仅英文。
func (m *Module) allowedLocales() []string {
	raw := ""
	if m != nil && m.enabledLocales != nil {
		raw = *m.enabledLocales
	}
	return parseAllowedLocales(raw)
}

func parseAllowedLocales(raw string) []string {
	out := make([]string, 0, 2)
	seen := make(map[string]bool, 2)
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) {
		code := rendering.NormalizeLocaleCode(item)
		if !rendering.SupportedLocale(code) || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	if len(out) == 0 {
		return []string{rendering.LocaleEnglish}
	}
	return out
}

// applyLocalePolicy 按当前允许语言裁剪站点文档：非允许语言统一置为未启用，
// 默认语言不在允许范围时回退为允许集合中的第一个语言；翻译数据原样保留，便于后续开放多语言。
func (m *Module) applyLocalePolicy(site rendering.SiteContent) rendering.SiteContent {
	site = rendering.NormalizeSiteContent(site)
	locales := m.allowedLocales()
	allowed := make(map[string]bool, len(locales))
	for _, code := range locales {
		allowed[code] = true
	}
	for index := range site.Locales {
		site.Locales[index].Enabled = allowed[rendering.NormalizeLocaleCode(site.Locales[index].Code)]
	}
	defaultLocale := rendering.NormalizeLocaleCode(site.DefaultLocale)
	if !allowed[defaultLocale] {
		defaultLocale = locales[0]
	}
	site.DefaultLocale = defaultLocale
	site.Language = defaultLocale
	return site
}

// localePolicySignature 返回用于渲染缓存签名的语言策略文本，配置变更时使缓存失效。
func (m *Module) localePolicySignature() string {
	return strings.Join(m.allowedLocales(), ",")
}
