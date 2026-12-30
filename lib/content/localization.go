package content

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"sync"
	"time"
)

var localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$`)

// ValidateLocale 校验 BCP 47 子集（language[-script][-region]）。
func ValidateLocale(tag string) error {
	if !localePattern.MatchString(tag) {
		return fmt.Errorf("%w: %q", ErrLocaleInvalid, tag)
	}
	return nil
}

// TranslationStatus 是显式 Locale Variant 的翻译状态。
type TranslationStatus string

const (
	TranslationMissing  TranslationStatus = "missing"
	TranslationDraft    TranslationStatus = "translated"
	TranslationReviewed TranslationStatus = "reviewed"
	TranslationApproved TranslationStatus = "approved"
	TranslationFallback TranslationStatus = "fallback"
)

// LocaleVariant 是 Entry 在某个 Locale 下的显式翻译 Revision。
type LocaleVariant struct {
	Scope
	EntryKey       string            `json:"entry_key"`
	Locale         string            `json:"locale"`
	SourceLocale   string            `json:"source_locale"`
	Revision       int               `json:"revision"`
	Status         TranslationStatus `json:"status"`
	Translated     bool              `json:"translated"`
	Reviewer       string            `json:"reviewer,omitempty"`
	ReviewedAt     *time.Time        `json:"reviewed_at,omitempty"`
	FallbackLocale string            `json:"fallback_locale,omitempty"`
	Payload        json.RawMessage   `json:"payload"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// ResolvedLocale 是解析结果；回退时绝不报告为已翻译或已批准。
type ResolvedLocale struct {
	Locale          string            `json:"locale"`
	EffectiveStatus TranslationStatus `json:"effective_status"`
	FallbackUsed    bool              `json:"fallback_used"`
	FallbackLocale  string            `json:"fallback_locale,omitempty"`
	Variant         *LocaleVariant    `json:"variant,omitempty"`
}

// VariantStore 是 Locale Variant 的持久化端口。
type VariantStore interface {
	GetVariant(ctx context.Context, scope Scope, entryKey, locale string) (LocaleVariant, error)
	SaveVariant(ctx context.Context, scope Scope, variant LocaleVariant) error
	ListVariants(ctx context.Context, scope Scope, entryKey string) ([]LocaleVariant, error)
}

// LocalizationService 管理 Locale Variant、翻译状态与显式回退。
type LocalizationService struct {
	mu       sync.Mutex
	repo     ContentStore
	registry *Registry
	variants map[string]map[string]LocaleVariant
	store    VariantStore
	now      func() time.Time
}

// NewLocalizationService 创建本地化服务（进程内变体表）。
func NewLocalizationService(repo ContentStore, registry *Registry) *LocalizationService {
	return &LocalizationService{repo: repo, registry: registry, variants: make(map[string]map[string]LocaleVariant), now: time.Now}
}

// NewLocalizationServiceWithStore 使用持久化变体表。
func NewLocalizationServiceWithStore(repo ContentStore, registry *Registry, store VariantStore) *LocalizationService {
	service := NewLocalizationService(repo, registry)
	service.store = store
	return service
}

func variantKey(scope Scope, entryKey string) string { return scope.key() + "|" + entryKey }

// SetVariant 记录某 Locale 的翻译 Revision（绑定精确源 Revision）。
func (s *LocalizationService) SetVariant(ctx context.Context, scope Scope, entryKey, locale, sourceLocale string, revision int, payload json.RawMessage, fallbackLocale string) (LocaleVariant, error) {
	if err := ctx.Err(); err != nil {
		return LocaleVariant{}, err
	}
	if err := ValidateLocale(locale); err != nil {
		return LocaleVariant{}, err
	}
	if err := ValidateLocale(sourceLocale); err != nil {
		return LocaleVariant{}, err
	}
	if locale == sourceLocale {
		return LocaleVariant{}, fmt.Errorf("%w: variant locale must differ from source locale", ErrInvalid)
	}
	if fallbackLocale != "" {
		if err := ValidateLocale(fallbackLocale); err != nil {
			return LocaleVariant{}, err
		}
	}
	entry, err := s.repo.GetEntry(ctx, scope, entryKey)
	if err != nil {
		return LocaleVariant{}, err
	}
	if _, err := s.repo.GetRevision(ctx, scope, entryKey, revision); err != nil {
		return LocaleVariant{}, err
	}
	if len(payload) == 0 {
		return LocaleVariant{}, fmt.Errorf("%w: variant payload is required", ErrInvalid)
	}
	if err := s.registry.ValidatePayload(entry.ContentType, entry.ContentTypeVersion, payload); err != nil {
		return LocaleVariant{}, err
	}
	variant := LocaleVariant{
		Scope: scope, EntryKey: entryKey, Locale: locale, SourceLocale: sourceLocale, Revision: revision,
		Status: TranslationDraft, Translated: true, FallbackLocale: fallbackLocale,
		Payload: append(json.RawMessage(nil), payload...), UpdatedAt: s.now().UTC(),
	}
	if s.store != nil {
		if err := s.store.SaveVariant(ctx, scope, variant); err != nil {
			return LocaleVariant{}, err
		}
		return variant, nil
	}
	s.mu.Lock()
	key := variantKey(scope, entryKey)
	if s.variants[key] == nil {
		s.variants[key] = make(map[string]LocaleVariant)
	}
	s.variants[key][locale] = variant
	s.mu.Unlock()
	return variant, nil
}

// MarkReviewed 记录独立 Reviewer 的审查。
func (s *LocalizationService) MarkReviewed(ctx context.Context, scope Scope, entryKey, locale, reviewer string) (LocaleVariant, error) {
	if err := ctx.Err(); err != nil {
		return LocaleVariant{}, err
	}
	if reviewer == "" {
		return LocaleVariant{}, fmt.Errorf("%w: reviewer is required", ErrInvalid)
	}
	return s.mutate(ctx, scope, entryKey, locale, func(variant *LocaleVariant) error {
		if !variant.Translated || variant.Status == TranslationMissing {
			return fmt.Errorf("%w: variant is not translated", ErrInvalid)
		}
		now := s.now().UTC()
		variant.Status = TranslationReviewed
		variant.Reviewer = reviewer
		variant.ReviewedAt = &now
		variant.UpdatedAt = now
		return nil
	})
}

// ApproveLocale 仅在已审查后批准该 Locale 变体。
func (s *LocalizationService) ApproveLocale(ctx context.Context, scope Scope, entryKey, locale, approver string) (LocaleVariant, error) {
	if err := ctx.Err(); err != nil {
		return LocaleVariant{}, err
	}
	if approver == "" {
		return LocaleVariant{}, fmt.Errorf("%w: approver is required", ErrInvalid)
	}
	return s.mutate(ctx, scope, entryKey, locale, func(variant *LocaleVariant) error {
		if variant.Status != TranslationReviewed || variant.Reviewer == "" {
			return fmt.Errorf("%w: locale %q must be reviewed before approval", ErrInvalid, locale)
		}
		variant.Status = TranslationApproved
		variant.UpdatedAt = s.now().UTC()
		return nil
	})
}

func (s *LocalizationService) mutate(ctx context.Context, scope Scope, entryKey, locale string, apply func(*LocaleVariant) error) (LocaleVariant, error) {
	if err := ValidateLocale(locale); err != nil {
		return LocaleVariant{}, err
	}
	if s.store != nil {
		variant, err := s.store.GetVariant(ctx, scope, entryKey, locale)
		if err != nil {
			return LocaleVariant{}, err
		}
		if err := apply(&variant); err != nil {
			return LocaleVariant{}, err
		}
		if err := s.store.SaveVariant(ctx, scope, variant); err != nil {
			return LocaleVariant{}, err
		}
		return variant, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := variantKey(scope, entryKey)
	variant, ok := s.variants[key][locale]
	if !ok {
		return LocaleVariant{}, fmt.Errorf("%w: locale variant %s/%s", ErrNotFound, entryKey, locale)
	}
	if err := apply(&variant); err != nil {
		return LocaleVariant{}, err
	}
	s.variants[key][locale] = variant
	return variant, nil
}

// ListVariants 返回 Entry 的全部 Locale Variant（按 Locale 排序）。
func (s *LocalizationService) ListVariants(scope Scope, entryKey string) []LocaleVariant {
	if s.store != nil {
		items, err := s.store.ListVariants(context.Background(), scope, entryKey)
		if err != nil {
			return nil
		}
		return items
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := variantKey(scope, entryKey)
	out := make([]LocaleVariant, 0, len(s.variants[key]))
	for _, variant := range s.variants[key] {
		out = append(out, variant)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Locale < out[j].Locale })
	return out
}

// Resolve 解析某 Locale 的有效内容；缺失时显式回退并标记 fallback，绝不冒充已翻译/已批准。
func (s *LocalizationService) Resolve(ctx context.Context, scope Scope, entryKey, locale string) (ResolvedLocale, error) {
	if err := ctx.Err(); err != nil {
		return ResolvedLocale{}, err
	}
	if err := ValidateLocale(locale); err != nil {
		return ResolvedLocale{}, err
	}
	if _, err := s.repo.GetEntry(ctx, scope, entryKey); err != nil {
		return ResolvedLocale{}, err
	}
	byLocale, err := s.variantMap(ctx, scope, entryKey)
	if err != nil {
		return ResolvedLocale{}, err
	}
	if variant, ok := byLocale[locale]; ok && variant.Translated {
		copyVariant := variant
		return ResolvedLocale{Locale: locale, EffectiveStatus: variant.Status, Variant: &copyVariant}, nil
	}
	fallback := ""
	if variant, ok := byLocale[locale]; ok {
		fallback = variant.FallbackLocale
	}
	if fallback == "" {
		// 默认回退到任一已登记变体的源语言（通常是内容源语言）。
		locales := make([]string, 0, len(byLocale))
		for registered := range byLocale {
			locales = append(locales, registered)
		}
		sort.Strings(locales)
		if len(locales) > 0 {
			fallback = byLocale[locales[0]].SourceLocale
		}
	}
	resolved := ResolvedLocale{Locale: locale, EffectiveStatus: TranslationFallback, FallbackUsed: true, FallbackLocale: fallback}
	if fallback != "" && fallback != locale {
		if sourceVariant, ok := byLocale[fallback]; ok && sourceVariant.Translated {
			copyVariant := sourceVariant
			// 回退结果强制标记 fallback，不继承被回退变体的 translated/approved 状态。
			copyVariant.Status = TranslationFallback
			resolved.Variant = &copyVariant
		}
	}
	return resolved, nil
}

func (s *LocalizationService) variantMap(ctx context.Context, scope Scope, entryKey string) (map[string]LocaleVariant, error) {
	if s.store != nil {
		items, err := s.store.ListVariants(ctx, scope, entryKey)
		if err != nil {
			return nil, err
		}
		out := make(map[string]LocaleVariant, len(items))
		for _, item := range items {
			out[item.Locale] = item
		}
		return out, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	source := s.variants[variantKey(scope, entryKey)]
	out := make(map[string]LocaleVariant, len(source))
	for locale, variant := range source {
		out[locale] = variant
	}
	return out, nil
}
