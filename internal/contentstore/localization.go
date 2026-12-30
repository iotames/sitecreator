package contentstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/content"
)

const variantColumns = `project_key, experience_key, entry_key, locale, source_locale, revision, status, translated, reviewer, reviewed_at, fallback_locale, payload_json, updated_at`

// GetVariant 返回指定 Entry + Locale 的翻译变体。
func (s *Store) GetVariant(ctx context.Context, scope content.Scope, entryKey, locale string) (content.LocaleVariant, error) {
	if err := ctx.Err(); err != nil {
		return content.LocaleVariant{}, err
	}
	if err := scope.Validate(); err != nil {
		return content.LocaleVariant{}, err
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT `+variantColumns+` FROM sc_content_locale_variant WHERE project_key = ? AND experience_key = ? AND entry_key = ? AND locale = ?`,
		scope.ProjectKey, scope.ExperienceKey, entryKey, locale)
	if err != nil {
		return content.LocaleVariant{}, err
	}
	variant, err := scanVariant(row)
	if err != nil {
		return content.LocaleVariant{}, fmt.Errorf("%w: locale variant %s/%s", err, entryKey, locale)
	}
	return variant, nil
}

// SaveVariant 插入或更新翻译变体。
func (s *Store) SaveVariant(ctx context.Context, scope content.Scope, variant content.LocaleVariant) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	reviewedAt := ""
	if variant.ReviewedAt != nil {
		reviewedAt = db.FormatTime(*variant.ReviewedAt)
	}
	translated := 0
	if variant.Translated {
		translated = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_content_locale_variant (`+variantColumns+`)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(project_key, experience_key, entry_key, locale) DO UPDATE SET
		   source_locale = excluded.source_locale, revision = excluded.revision, status = excluded.status,
		   translated = excluded.translated, reviewer = excluded.reviewer, reviewed_at = excluded.reviewed_at,
		   fallback_locale = excluded.fallback_locale, payload_json = excluded.payload_json, updated_at = excluded.updated_at`,
		scope.ProjectKey, scope.ExperienceKey, variant.EntryKey, variant.Locale, variant.SourceLocale, variant.Revision,
		string(variant.Status), translated, variant.Reviewer, reviewedAt, variant.FallbackLocale,
		string(variant.Payload), db.FormatTime(variant.UpdatedAt),
	)
	return err
}

// ListVariants 返回 Entry 的全部翻译变体（按 Locale 排序）。
func (s *Store) ListVariants(ctx context.Context, scope content.Scope, entryKey string) ([]content.LocaleVariant, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+variantColumns+` FROM sc_content_locale_variant WHERE project_key = ? AND experience_key = ? AND entry_key = ? ORDER BY locale`,
		scope.ProjectKey, scope.ExperienceKey, entryKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]content.LocaleVariant, 0)
	for rows.Next() {
		variant, err := scanVariant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, variant)
	}
	return out, rows.Err()
}

func scanVariant(row rowScanner) (content.LocaleVariant, error) {
	var (
		variant                     content.LocaleVariant
		projectKey, experienceKey   string
		status, reviewedAt, payload string
		updatedAt                   string
		translated                  int
	)
	if err := row.Scan(
		&projectKey, &experienceKey, &variant.EntryKey, &variant.Locale, &variant.SourceLocale, &variant.Revision,
		&status, &translated, &variant.Reviewer, &reviewedAt, &variant.FallbackLocale, &payload, &updatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return content.LocaleVariant{}, fmt.Errorf("%w: locale variant", content.ErrNotFound)
		}
		return content.LocaleVariant{}, err
	}
	variant.Scope = content.Scope{ProjectKey: projectKey, ExperienceKey: experienceKey}
	variant.Status = content.TranslationStatus(status)
	variant.Translated = translated != 0
	variant.Payload = json.RawMessage(payload)
	if reviewedAt != "" {
		if parsed, err := db.ParseTime(reviewedAt); err == nil {
			variant.ReviewedAt = &parsed
		}
	}
	if parsed, err := db.ParseTime(updatedAt); err == nil {
		variant.UpdatedAt = parsed
	}
	return variant, nil
}

var _ content.VariantStore = (*Store)(nil)
