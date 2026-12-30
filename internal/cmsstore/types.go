package cmsstore

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/rendering"
)

var (
	ErrNotFound = errors.New("cmsstore: record not found")
	ErrConflict = errors.New("cmsstore: version conflict")
)

// ConflictError 携带当前版本号，便于 API 返回可恢复的并发冲突信息。
type ConflictError struct {
	CurrentVersion int64
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("cmsstore: version conflict, current version is %d", e.CurrentVersion)
}

func (e *ConflictError) Unwrap() error { return ErrConflict }

// ValidationError 携带可直接映射到 API 字段错误的校验信息。
type ValidationError struct {
	Fields map[string][]string
}

func (e *ValidationError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("cmsstore: validation failed: %v", e.Fields)
}

type SiteRecord struct {
	ProjectKey string
	Name       string
	Version    int64
	Document   rendering.SiteContent
	UpdatedAt  time.Time
	UpdatedBy  string
	PageCount  int
}

type PageRecord struct {
	ProjectKey string
	Route      string
	Title      string
	Template   string
	Version    int64
	Document   rendering.PageContent
	UpdatedAt  time.Time
	UpdatedBy  string
}

type PageSummary struct {
	Route     string    `json:"route"`
	Title     string    `json:"title"`
	Template  string    `json:"template"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy string    `json:"updated_by,omitempty"`
}

type RevisionSummary struct {
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by,omitempty"`
}

type RevisionRecord struct {
	Version   int64
	Document  rendering.PageContent
	CreatedAt time.Time
	CreatedBy string
}

// AssetRecord 是上传到站点素材库的图片元数据；文件保存于 <siteDir>/static/uploads/<sha256>.<ext>。
type AssetRecord struct {
	ID         int64     `json:"id"`
	ProjectKey string    `json:"project_key,omitempty"`
	SHA256     string    `json:"sha256"`
	Filename   string    `json:"filename"`
	Mime       string    `json:"mime"`
	Size       int64     `json:"size"`
	Width      int       `json:"width"`
	Height     int       `json:"height"`
	URL        string    `json:"url"`
	CreatedAt  time.Time `json:"created_at"`
	CreatedBy  string    `json:"created_by,omitempty"`
}

type Store struct {
	db             *db.DB
	localePolicyFn func() []string
}

// SetLocalePolicy 注入允许启用的语言集合来源；nil 表示允许渲染层支持的全部语言。
func (s *Store) SetLocalePolicy(fn func() []string) {
	if s == nil {
		return
	}
	s.localePolicyFn = fn
}

func (s *Store) localePolicySet() LocalePolicy {
	if s == nil || s.localePolicyFn == nil {
		return nil
	}
	codes := s.localePolicyFn()
	set := make(LocalePolicy, len(codes))
	for _, code := range codes {
		normalized := rendering.NormalizeLocaleCode(code)
		if rendering.SupportedLocale(normalized) {
			set[normalized] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}

func validationError(fields map[string][]string) error {
	if len(fields) == 0 {
		return nil
	}
	return &ValidationError{Fields: fields}
}

func validateTextBlocks(prefix string, blocks []rendering.TextBlock, fields map[string][]string) {
	if len(blocks) > 5000 {
		fields[prefix] = []string{"镜像文本块数量不能超过 5000"}
	}
	seen := make(map[string]bool, len(blocks))
	for index := range blocks {
		block := &blocks[index]
		block.Key = strings.TrimSpace(block.Key)
		keyPrefix := fmt.Sprintf("%s[%d]", prefix, index)
		if block.Key == "" {
			fields[keyPrefix+".key"] = []string{"文本块 key 不能为空"}
		} else if seen[block.Key] {
			fields[keyPrefix+".key"] = []string{"文本块 key 不能重复"}
		}
		seen[block.Key] = true
		if len([]rune(block.Value)) > 20000 {
			fields[keyPrefix+".value"] = []string{"文本块内容不能超过 20000 个字符"}
		}
		for code, translated := range block.Translations {
			if !rendering.SupportedLocale(code) {
				fields[keyPrefix+".translations"] = []string{"翻译内容仅支持 en-US 与 zh-CN"}
				break
			}
			if len([]rune(translated)) > 20000 {
				fields[keyPrefix+".translations."+code] = []string{"翻译文本不能超过 20000 个字符"}
			}
		}
	}
}

var (
	templateAnchorPattern  = regexp.MustCompile(`^[0-9a-f]{6,16}$`)
	templateAnchorPattern2 = regexp.MustCompile(`^[0-9a-f]+(?:\+[0-9a-f]+)*$`)
)

func validateTemplateGroups(groups []rendering.TemplateGroup, fields map[string][]string) {
	if len(groups) > 8 {
		fields["template_groups"] = []string{"模板组数量不能超过 8"}
	}
	seenCollections := make(map[string]bool, len(groups))
	for index := range groups {
		group := &groups[index]
		group.Collection = strings.TrimSpace(group.Collection)
		prefix := fmt.Sprintf("template_groups[%d]", index)
		if group.Collection != "products" && group.Collection != "product-categories" && group.Collection != "articles" {
			fields[prefix+".collection"] = []string{"仅支持产品、产品分类或文章模板组"}
		} else if seenCollections[group.Collection] {
			fields[prefix+".collection"] = []string{"模板组集合不能重复"}
		}
		seenCollections[group.Collection] = true
		if len(group.Blocks) > 200 {
			fields[prefix+".blocks"] = []string{"停用区块数量不能超过 200"}
		}
		seenBlocks := make(map[string]bool, len(group.Blocks))
		for blockIndex := range group.Blocks {
			block := &group.Blocks[blockIndex]
			block.Key = strings.TrimSpace(block.Key)
			blockFields := fmt.Sprintf("%s.blocks[%d]", prefix, blockIndex)
			if block.Key == "" || !templateAnchorPattern2.MatchString(block.Key) {
				fields[blockFields+".key"] = []string{"区块 key 格式不合法"}
			} else if seenBlocks[block.Key] {
				fields[blockFields+".key"] = []string{"区块 key 不能重复"}
			}
			seenBlocks[block.Key] = true
			if len(block.Anchors) == 0 || len(block.Anchors) > 16 {
				fields[blockFields+".anchors"] = []string{"锚点数量必须为 1 到 16 个"}
			}
			for anchorIndex := range block.Anchors {
				anchor := strings.TrimSpace(block.Anchors[anchorIndex])
				block.Anchors[anchorIndex] = anchor
				if !templateAnchorPattern.MatchString(anchor) {
					fields[blockFields+".anchors"] = []string{"锚点必须为 6 到 16 位小写十六进制"}
					break
				}
			}
		}
		if len(group.TextBlocks) > 5000 {
			fields[prefix+".text_blocks"] = []string{"模板共享文案数量不能超过 5000"}
		}
		validateTextBlocks(prefix+".text_blocks", group.TextBlocks, fields)
		for textIndex := range group.TextBlocks {
			key := strings.TrimSpace(group.TextBlocks[textIndex].Key)
			group.TextBlocks[textIndex].Key = key
			if !templateAnchorPattern.MatchString(key) {
				fields[fmt.Sprintf("%s.text_blocks[%d].key", prefix, textIndex)] = []string{"共享文案 key 必须为 10 位摘要"}
			}
		}
	}
}

// LocalePolicy 描述允许启用的语言集合；nil 表示允许渲染层支持的全部语言。
type LocalePolicy map[string]bool

// Allows 判断语言代码是否属于当前允许启用的集合。
func (p LocalePolicy) Allows(code string) bool {
	code = rendering.NormalizeLocaleCode(code)
	if !rendering.SupportedLocale(code) {
		return false
	}
	if p == nil {
		return true
	}
	return p[code]
}

func (p LocalePolicy) describe() string {
	if len(p) == 0 {
		return "en-US / zh-CN"
	}
	ordered := make([]string, 0, len(p))
	for _, item := range rendering.DefaultLocaleConfigs() {
		if p[item.Code] {
			ordered = append(ordered, item.Code)
		}
	}
	if len(ordered) == 0 {
		for code := range p {
			ordered = append(ordered, code)
		}
	}
	return strings.Join(ordered, " / ")
}

func validateSite(site *rendering.SiteContent, policy LocalePolicy) error {
	fields := map[string][]string{}
	site.ProjectKey = strings.TrimSpace(site.ProjectKey)
	site.Name = strings.TrimSpace(site.Name)
	rawDefault := strings.TrimSpace(site.DefaultLocale)
	if rawDefault == "" {
		rawDefault = strings.TrimSpace(site.Language)
	}
	if rawDefault != "" && !rendering.SupportedLocale(rawDefault) {
		fields["default_locale"] = []string{"默认语言仅支持 en-US 或 zh-CN"}
	} else if rawDefault != "" && !policy.Allows(rawDefault) {
		fields["default_locale"] = []string{"默认语言不在当前允许启用的语言范围内（允许：" + policy.describe() + "）"}
	}
	for _, locale := range site.Locales {
		if !rendering.SupportedLocale(locale.Code) {
			fields["locales"] = []string{"启用的语言仅支持 en-US 与 zh-CN"}
			break
		}
		if locale.Enabled && !policy.Allows(locale.Code) {
			fields["locales"] = []string{"启用的语言超出当前允许范围（允许：" + policy.describe() + "）"}
			break
		}
	}
	for code := range site.Translations {
		if !rendering.SupportedLocale(code) {
			fields["translations"] = []string{"翻译内容仅支持 en-US 与 zh-CN"}
			break
		}
	}
	if site.Name == "" {
		fields["name"] = []string{"站点名称不能为空"}
	} else if len([]rune(site.Name)) > 200 {
		fields["name"] = []string{"站点名称不能超过 200 个字符"}
	}
	if len(site.MirrorBlocks) > 0 {
		validateTextBlocks("mirror_blocks", site.MirrorBlocks, fields)
	}
	if len(site.TemplateGroups) > 0 {
		validateTemplateGroups(site.TemplateGroups, fields)
	}
	if err := validateAssetSlots(site.AssetSlots); err != nil {
		fields["asset_slots"] = []string{err.Error()}
	}
	if site.SchemaVersion != "" && site.SchemaVersion != rendering.SchemaVersion {
		fields["schema_version"] = []string{"不支持的站点内容 Schema 版本"}
	}
	if len(fields) > 0 {
		return validationError(fields)
	}
	site.DefaultLocale = rendering.NormalizeLocaleCode(rawDefault)
	if site.DefaultLocale == "" {
		site.DefaultLocale = rendering.LocaleEnglish
	}
	for _, locale := range site.Locales {
		if rendering.NormalizeLocaleCode(locale.Code) == site.DefaultLocale && !locale.Enabled {
			fields["locales"] = []string{"默认语言必须保持启用"}
		}
	}
	if len(fields) > 0 {
		return validationError(fields)
	}
	normalized := rendering.NormalizeSiteContent(*site)
	*site = normalized
	site.SchemaVersion = rendering.SchemaVersion
	return validationError(fields)
}

func validatePage(route string, page *rendering.PageContent) error {
	fields := map[string][]string{}
	route = rendering.NormalizeRoute(route)
	if route == "" {
		fields["route"] = []string{"页面路由不能为空"}
	}
	if page.Route != "" && rendering.NormalizeRoute(page.Route) != route {
		fields["route"] = []string{"请求路由与页面内容路由不一致"}
	}
	page.Route = route
	page.Title = strings.TrimSpace(page.Title)
	page.Description = strings.TrimSpace(page.Description)
	page.Template = strings.TrimSpace(page.Template)
	if page.Title == "" {
		fields["title"] = []string{"页面标题不能为空"}
	} else if len([]rune(page.Title)) > 300 {
		fields["title"] = []string{"页面标题不能超过 300 个字符"}
	}
	if len([]rune(page.Description)) > 1000 {
		fields["description"] = []string{"页面摘要不能超过 1000 个字符"}
	}
	if page.Template == "" {
		fields["template"] = []string{"页面模板不能为空"}
	}
	if len(page.Sections) > 500 {
		fields["sections"] = []string{"页面区块数量不能超过 500"}
	}
	for code, translation := range page.Translations {
		if !rendering.SupportedLocale(code) {
			fields["translations"] = []string{"翻译内容仅支持 en-US 与 zh-CN"}
			break
		}
		if len([]rune(strings.TrimSpace(translation.Title))) > 300 {
			fields["translations."+code+".title"] = []string{"页面标题不能超过 300 个字符"}
		}
		if len([]rune(strings.TrimSpace(translation.Description))) > 1000 {
			fields["translations."+code+".description"] = []string{"页面摘要不能超过 1000 个字符"}
		}
		if len(translation.Sections) > 500 {
			fields["translations."+code+".sections"] = []string{"页面区块数量不能超过 500"}
		}
	}
	if page.Mirror != nil {
		if strings.TrimSpace(page.Mirror.Template) == "" {
			fields["mirror.template"] = []string{"镜像模板不能为空"}
		}
		validateTextBlocks("mirror.text_blocks", page.Mirror.TextBlocks, fields)
	}
	if page.Composition != nil {
		page.Composition.PageKey = strings.TrimSpace(page.Composition.PageKey)
		if len([]rune(page.Composition.PageKey)) > 300 {
			fields["composition.page_key"] = []string{"组合 PageKey 不能超过 300 个字符"}
		}
		if len(page.Composition.Sections) > 500 {
			fields["composition.sections"] = []string{"顶层 Section 数量不能超过 500"}
		}
		if countCompositionNodes(page.Composition.Sections) > 2000 {
			fields["composition.sections"] = []string{"组合节点总数不能超过 2000"}
		}
	}
	if page.SchemaVersion != "" && page.SchemaVersion != rendering.SchemaVersion {
		fields["schema_version"] = []string{"不支持的页面内容 Schema 版本"}
	}
	page.SchemaVersion = rendering.SchemaVersion
	return validationError(fields)
}

func countCompositionNodes(nodes []rendering.SectionNode) int {
	count := 0
	for _, node := range nodes {
		count++
		for _, children := range node.Slots {
			count += countCompositionNodes(children)
		}
	}
	return count
}

// AssetSlotKey 校验槽位 key：普通槽位为 /static/ 资源路径，品牌槽位仅允许 brand:logo 与 brand:favicon。
func validAssetSlotKey(key string) bool {
	if key == rendering.BrandSlotLogo || key == rendering.BrandSlotFavicon {
		return true
	}
	return strings.HasPrefix(key, "/static/") && !strings.ContainsAny(key, "\"'<> ")
}

func validAssetSlotValue(value string) bool {
	return strings.HasPrefix(value, "/static/") && !strings.ContainsAny(value, "\"'<> ")
}

func validateAssetSlots(slots map[string]string) error {
	if len(slots) > 2000 {
		return fmt.Errorf("图片槽位绑定不能超过 2000 项")
	}
	for key, value := range slots {
		if !validAssetSlotKey(key) {
			return fmt.Errorf("图片槽位 key 不合法：%s", key)
		}
		if !validAssetSlotValue(value) {
			return fmt.Errorf("图片槽位素材地址不合法：%s", value)
		}
	}
	return nil
}
