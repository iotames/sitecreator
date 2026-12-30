package contentstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/content"
)

var (
	entryKeyPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9_./-]*$`)
	contentKeyPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*$`)
	allowedRelations   = map[string]bool{"references": true, "variant_of": true, "belongs_to": true, "related": true, "replaces": true}
	contentTypeColumns = `content_type_key, version, pack, lifecycle, description, localized, schema_json`
	entryColumns       = `project_key, experience_key, entry_key, content_type_key, content_type_version, status, current_revision, published_revision, created_at, updated_at, created_by, updated_by`
	revisionColumns    = `revision, parent_revision, content_type_key, content_type_version, payload_json, provenance_json, created_at, created_by`
)

// Store 是 lib/content 的 SQLite 仓储实现：ContentType 登记与 Entry/Revision/关系/Taxonomy 持久化。
type Store struct {
	db       *db.DB
	registry *content.Registry
	now      func() time.Time
}

var _ content.Repository = (*Store)(nil)

type rowScanner interface {
	Scan(dest ...any) error
}

// RegisterContentType 把 ContentType 写入 sc_content_type 并登记到运行期注册表。
func (s *Store) RegisterContentType(ctx context.Context, contentType content.ContentType) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.registry.Register(contentType); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_content_type (`+contentTypeColumns+`, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		contentType.Key, contentType.Version, contentType.Pack, contentType.Lifecycle, contentType.Description,
		boolToInt(contentType.Localized), string(contentType.Schema), db.FormatTime(s.now().UTC()),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: content type %s@%s is already registered", content.ErrDuplicateKey, contentType.Key, contentType.Version)
		}
		return err
	}
	return nil
}

// ListContentTypes 返回已持久化的 Content Type 版本（按 key、version 排序）。
func (s *Store) ListContentTypes(ctx context.Context) ([]content.ContentType, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+contentTypeColumns+` FROM sc_content_type ORDER BY content_type_key, version`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]content.ContentType, 0)
	for rows.Next() {
		item, err := scanContentType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) loadContentTypes() error {
	rows, err := s.db.QueryContext(context.Background(),
		`SELECT `+contentTypeColumns+` FROM sc_content_type ORDER BY content_type_key, version`)
	if err != nil {
		return fmt.Errorf("contentstore: load content types: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		item, err := scanContentType(rows)
		if err != nil {
			return err
		}
		if err := s.registry.Register(item); err != nil {
			return fmt.Errorf("contentstore: restore content type %s@%s: %w", item.Key, item.Version, err)
		}
	}
	return rows.Err()
}

func scanContentType(row rowScanner) (content.ContentType, error) {
	var (
		item      content.ContentType
		localized int
		schema    string
	)
	if err := row.Scan(&item.Key, &item.Version, &item.Pack, &item.Lifecycle, &item.Description, &localized, &schema); err != nil {
		return content.ContentType{}, err
	}
	item.Localized = localized != 0
	item.Schema = json.RawMessage(schema)
	return item, nil
}

// CreateEntry 校验 Scope、ContentType 与 Payload，然后创建 Entry 与 Revision 1。
func (s *Store) CreateEntry(ctx context.Context, scope content.Scope, input content.CreateEntryInput) (content.Entry, error) {
	if err := ctx.Err(); err != nil {
		return content.Entry{}, err
	}
	if err := scope.Validate(); err != nil {
		return content.Entry{}, err
	}
	if !entryKeyPattern.MatchString(input.Key) {
		return content.Entry{}, fmt.Errorf("%w: invalid entry key %q", content.ErrInvalid, input.Key)
	}
	if strings.TrimSpace(input.Actor) == "" {
		return content.Entry{}, fmt.Errorf("%w: actor is required", content.ErrInvalid)
	}
	if _, err := s.registry.Resolve(input.ContentType, input.ContentTypeVersion); err != nil {
		return content.Entry{}, err
	}
	if err := s.registry.ValidatePayload(input.ContentType, input.ContentTypeVersion, input.Payload); err != nil {
		return content.Entry{}, err
	}
	now := s.now().UTC()
	entry := content.Entry{
		Scope: scope, Key: input.Key, ContentType: input.ContentType, ContentTypeVersion: input.ContentTypeVersion,
		Status: "draft", CurrentRevision: 1, CreatedAt: now, UpdatedAt: now, CreatedBy: input.Actor, UpdatedBy: input.Actor,
	}
	source := input.Source
	if source == "" {
		source = "editorial"
	}
	revision := content.Revision{
		Number: 1, ContentType: input.ContentType, ContentTypeVersion: input.ContentTypeVersion,
		Payload:    append(json.RawMessage(nil), input.Payload...),
		Provenance: content.Provenance{Source: source, Actor: input.Actor},
		CreatedAt:  now, CreatedBy: input.Actor,
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var exists int
		row := tx.QueryRowContext(ctx,
			`SELECT 1 FROM sc_content_entry WHERE project_key = ? AND experience_key = ? AND entry_key = ?`,
			scope.ProjectKey, scope.ExperienceKey, input.Key)
		switch scanErr := row.Scan(&exists); {
		case scanErr == nil:
			return fmt.Errorf("%w: entry %q", content.ErrDuplicateKey, input.Key)
		case errors.Is(scanErr, sql.ErrNoRows):
		default:
			return scanErr
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO sc_content_entry (`+entryColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			scope.ProjectKey, scope.ExperienceKey, input.Key, input.ContentType, input.ContentTypeVersion,
			entry.Status, entry.CurrentRevision, 0, db.FormatTime(now), db.FormatTime(now), input.Actor, input.Actor,
		); err != nil {
			return err
		}
		return insertRevision(ctx, tx, scope, input.Key, revision)
	})
	if err != nil {
		return content.Entry{}, err
	}
	return entry, nil
}

// GetEntry 返回 Scope 内的 Entry。
func (s *Store) GetEntry(ctx context.Context, scope content.Scope, key string) (content.Entry, error) {
	if err := ctx.Err(); err != nil {
		return content.Entry{}, err
	}
	if err := scope.Validate(); err != nil {
		return content.Entry{}, err
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT `+entryColumns+` FROM sc_content_entry WHERE project_key = ? AND experience_key = ? AND entry_key = ?`,
		scope.ProjectKey, scope.ExperienceKey, key)
	if err != nil {
		return content.Entry{}, err
	}
	entry, err := scanEntry(row)
	if err != nil {
		return content.Entry{}, fmt.Errorf("%w: entry %s/%s", err, scope.ProjectKey, key)
	}
	return entry, nil
}

// UpdateDraft 在乐观并发保护下追加新 Revision（保留历史）。
func (s *Store) UpdateDraft(ctx context.Context, scope content.Scope, key string, expectedRevision int, payload json.RawMessage, input content.RevisionInput) (content.Entry, content.Revision, error) {
	return s.appendRevision(ctx, scope, key, expectedRevision, "", payload, input, false)
}

// UpdateDraftVersion 以新的 ContentType 版本写入新 Revision（Schema 升级只影响新 Revision）。
func (s *Store) UpdateDraftVersion(ctx context.Context, scope content.Scope, key string, expectedRevision int, contentTypeVersion string, payload json.RawMessage, input content.RevisionInput) (content.Entry, content.Revision, error) {
	return s.appendRevision(ctx, scope, key, expectedRevision, contentTypeVersion, payload, input, true)
}

func (s *Store) appendRevision(ctx context.Context, scope content.Scope, key string, expectedRevision int, contentTypeVersion string, payload json.RawMessage, input content.RevisionInput, changeVersion bool) (content.Entry, content.Revision, error) {
	if err := ctx.Err(); err != nil {
		return content.Entry{}, content.Revision{}, err
	}
	if err := scope.Validate(); err != nil {
		return content.Entry{}, content.Revision{}, err
	}
	if strings.TrimSpace(input.Actor) == "" {
		return content.Entry{}, content.Revision{}, fmt.Errorf("%w: actor is required", content.ErrInvalid)
	}
	var (
		entry    content.Entry
		revision content.Revision
	)
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx,
			`SELECT `+entryColumns+` FROM sc_content_entry WHERE project_key = ? AND experience_key = ? AND entry_key = ?`,
			scope.ProjectKey, scope.ExperienceKey, key)
		found, err := scanEntry(row)
		if err != nil {
			return err
		}
		if expectedRevision != found.CurrentRevision {
			return fmt.Errorf("%w: expected revision %d, current %d", content.ErrRevisionConflict, expectedRevision, found.CurrentRevision)
		}
		version := found.ContentTypeVersion
		if changeVersion {
			if _, err := s.registry.Resolve(found.ContentType, contentTypeVersion); err != nil {
				return err
			}
			version = contentTypeVersion
		}
		if err := s.registry.ValidatePayload(found.ContentType, version, payload); err != nil {
			return err
		}
		now := s.now().UTC()
		source := input.Source
		if source == "" {
			if changeVersion {
				source = "migration"
			} else {
				source = "editorial"
			}
		}
		revision = content.Revision{
			Number: found.CurrentRevision + 1, ParentNumber: found.CurrentRevision,
			ContentType: found.ContentType, ContentTypeVersion: version,
			Payload:    append(json.RawMessage(nil), payload...),
			Provenance: content.Provenance{Source: source, Actor: input.Actor, Note: input.Note},
			CreatedAt:  now, CreatedBy: input.Actor,
		}
		if err := insertRevision(ctx, tx, scope, key, revision); err != nil {
			return err
		}
		found.ContentTypeVersion = version
		found.CurrentRevision = revision.Number
		found.UpdatedAt = now
		found.UpdatedBy = input.Actor
		if _, err := tx.ExecContext(ctx,
			`UPDATE sc_content_entry SET content_type_version = ?, current_revision = ?, updated_at = ?, updated_by = ? WHERE project_key = ? AND experience_key = ? AND entry_key = ?`,
			found.ContentTypeVersion, found.CurrentRevision, db.FormatTime(now), input.Actor, scope.ProjectKey, scope.ExperienceKey, key,
		); err != nil {
			return err
		}
		entry = found
		return nil
	})
	if err != nil {
		return content.Entry{}, content.Revision{}, err
	}
	return entry, revision, nil
}

// SetStatus 更新 Entry 状态（工作流服务调用）。
func (s *Store) SetStatus(ctx context.Context, scope content.Scope, key string, expectedRevision int, status string, actor string) (content.Entry, error) {
	if err := ctx.Err(); err != nil {
		return content.Entry{}, err
	}
	if err := scope.Validate(); err != nil {
		return content.Entry{}, err
	}
	var entry content.Entry
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx,
			`SELECT `+entryColumns+` FROM sc_content_entry WHERE project_key = ? AND experience_key = ? AND entry_key = ?`,
			scope.ProjectKey, scope.ExperienceKey, key)
		found, err := scanEntry(row)
		if err != nil {
			return err
		}
		if expectedRevision != 0 && expectedRevision != found.CurrentRevision {
			return fmt.Errorf("%w: expected revision %d, current %d", content.ErrRevisionConflict, expectedRevision, found.CurrentRevision)
		}
		found.Status = status
		if status == "published" {
			found.PublishedRevision = found.CurrentRevision
		}
		found.UpdatedAt = s.now().UTC()
		found.UpdatedBy = actor
		if _, err := tx.ExecContext(ctx,
			`UPDATE sc_content_entry SET status = ?, published_revision = ?, updated_at = ?, updated_by = ? WHERE project_key = ? AND experience_key = ? AND entry_key = ?`,
			found.Status, found.PublishedRevision, db.FormatTime(found.UpdatedAt), actor, scope.ProjectKey, scope.ExperienceKey, key,
		); err != nil {
			return err
		}
		entry = found
		return nil
	})
	if err != nil {
		return content.Entry{}, err
	}
	return entry, nil
}

// ListEntries 返回 Scope 内的 Entry（按 Key 排序）。
func (s *Store) ListEntries(ctx context.Context, scope content.Scope, filter content.ListFilter) ([]content.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	query := `SELECT ` + entryColumns + ` FROM sc_content_entry WHERE project_key = ? AND experience_key = ?`
	args := []any{scope.ProjectKey, scope.ExperienceKey}
	if filter.ContentType != "" {
		query += ` AND content_type_key = ?`
		args = append(args, filter.ContentType)
	}
	if filter.Status != "" {
		query += ` AND status = ?`
		args = append(args, filter.Status)
	}
	query += ` ORDER BY entry_key`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]content.Entry, 0)
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// ListRevisions 返回某 Entry 的全部 Revision（升序）。
func (s *Store) ListRevisions(ctx context.Context, scope content.Scope, key string) ([]content.Revision, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if _, err := s.GetEntry(ctx, scope, key); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+revisionColumns+` FROM sc_content_revision WHERE project_key = ? AND experience_key = ? AND entry_key = ? ORDER BY revision`,
		scope.ProjectKey, scope.ExperienceKey, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]content.Revision, 0)
	for rows.Next() {
		revision, err := scanRevision(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, revision)
	}
	return out, rows.Err()
}

// GetRevision 返回指定 Revision。
func (s *Store) GetRevision(ctx context.Context, scope content.Scope, key string, number int) (content.Revision, error) {
	if err := ctx.Err(); err != nil {
		return content.Revision{}, err
	}
	if err := scope.Validate(); err != nil {
		return content.Revision{}, err
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT `+revisionColumns+` FROM sc_content_revision WHERE project_key = ? AND experience_key = ? AND entry_key = ? AND revision = ?`,
		scope.ProjectKey, scope.ExperienceKey, key, number)
	if err != nil {
		return content.Revision{}, err
	}
	revision, err := scanRevision(row)
	if err != nil {
		return content.Revision{}, fmt.Errorf("%w: revision %d of %s", err, number, key)
	}
	return revision, nil
}

// RestoreRevision 把旧 Revision 内容恢复为新 Revision（不重写历史）。
func (s *Store) RestoreRevision(ctx context.Context, scope content.Scope, key string, number int, actor string) (content.Entry, content.Revision, error) {
	if strings.TrimSpace(actor) == "" {
		return content.Entry{}, content.Revision{}, fmt.Errorf("%w: actor is required", content.ErrInvalid)
	}
	source, err := s.GetRevision(ctx, scope, key, number)
	if err != nil {
		return content.Entry{}, content.Revision{}, err
	}
	entry, err := s.GetEntry(ctx, scope, key)
	if err != nil {
		return content.Entry{}, content.Revision{}, err
	}
	return s.UpdateDraft(ctx, scope, key, entry.CurrentRevision, source.Payload, content.RevisionInput{
		Actor: actor, Source: "restore", Note: fmt.Sprintf("restore of revision %d", number),
	})
}

// DiffRevisions 返回两个 Revision 的字段级差异。
func (s *Store) DiffRevisions(ctx context.Context, scope content.Scope, key string, from, to int) (content.RevisionDiff, error) {
	first, err := s.GetRevision(ctx, scope, key, from)
	if err != nil {
		return content.RevisionDiff{}, err
	}
	second, err := s.GetRevision(ctx, scope, key, to)
	if err != nil {
		return content.RevisionDiff{}, err
	}
	changes, err := content.DiffPayloads(first.Payload, second.Payload)
	if err != nil {
		return content.RevisionDiff{}, err
	}
	return content.RevisionDiff{EntryKey: key, FromRevision: from, ToRevision: to, Changes: changes, Equal: len(changes) == 0}, nil
}

// AddRelation 校验两端 Entry 同属 Scope 且关系类型合法。
func (s *Store) AddRelation(ctx context.Context, scope content.Scope, relation content.Relation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	if !allowedRelations[relation.Type] {
		return fmt.Errorf("%w: unsupported relation type %q", content.ErrInvalid, relation.Type)
	}
	if relation.FromKey == relation.ToKey {
		return fmt.Errorf("%w: self relation is not allowed", content.ErrInvalid)
	}
	if _, err := s.GetEntry(ctx, scope, relation.FromKey); err != nil {
		return err
	}
	if _, err := s.GetEntry(ctx, scope, relation.ToKey); err != nil {
		return err
	}
	var field string
	row, err := s.db.QueryRowContext(ctx,
		`SELECT field FROM sc_content_relation WHERE project_key = ? AND experience_key = ? AND from_entry_key = ? AND to_entry_key = ? AND relation_type = ?`,
		scope.ProjectKey, scope.ExperienceKey, relation.FromKey, relation.ToKey, relation.Type)
	if err != nil {
		return err
	}
	err = row.Scan(&field)
	switch {
	case err == nil:
		return fmt.Errorf("%w: relation already exists", content.ErrDuplicateKey)
	case errors.Is(err, sql.ErrNoRows):
	default:
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sc_content_relation (project_key, experience_key, from_entry_key, to_entry_key, relation_type, field) VALUES (?, ?, ?, ?, ?, ?)`,
		scope.ProjectKey, scope.ExperienceKey, relation.FromKey, relation.ToKey, relation.Type, relation.Field)
	return err
}

// RemoveRelation 删除一条关系。
func (s *Store) RemoveRelation(ctx context.Context, scope content.Scope, fromKey, toKey, relationType string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM sc_content_relation WHERE project_key = ? AND experience_key = ? AND from_entry_key = ? AND to_entry_key = ? AND relation_type = ?`,
		scope.ProjectKey, scope.ExperienceKey, fromKey, toKey, relationType)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: relation %s -> %s (%s)", content.ErrNotFound, fromKey, toKey, relationType)
	}
	return nil
}

// ListRelations 返回与 entryKey 相关的全部关系（按 From/Type/To 排序）。
func (s *Store) ListRelations(ctx context.Context, scope content.Scope, entryKey string) ([]content.Relation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT from_entry_key, to_entry_key, relation_type, field FROM sc_content_relation
		 WHERE project_key = ? AND experience_key = ? AND (from_entry_key = ? OR to_entry_key = ?)
		 ORDER BY from_entry_key, relation_type, to_entry_key`,
		scope.ProjectKey, scope.ExperienceKey, entryKey, entryKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]content.Relation, 0)
	for rows.Next() {
		var relation content.Relation
		if err := rows.Scan(&relation.FromKey, &relation.ToKey, &relation.Type, &relation.Field); err != nil {
			return nil, err
		}
		out = append(out, relation)
	}
	return out, rows.Err()
}

// CreateTerm 登记分类词并校验父级归属和循环。
func (s *Store) CreateTerm(ctx context.Context, scope content.Scope, term content.TaxonomyTerm) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	if !contentKeyPattern.MatchString(term.Key) || strings.TrimSpace(term.Label) == "" {
		return fmt.Errorf("%w: taxonomy term requires a key and label", content.ErrInvalid)
	}
	if term.ParentKey == term.Key {
		return fmt.Errorf("%w: taxonomy term %q cannot be its own parent", content.ErrInvalid, term.Key)
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var exists int
		row := tx.QueryRowContext(ctx,
			`SELECT 1 FROM sc_taxonomy_term WHERE project_key = ? AND experience_key = ? AND term_key = ?`,
			scope.ProjectKey, scope.ExperienceKey, term.Key)
		switch scanErr := row.Scan(&exists); {
		case scanErr == nil:
			return fmt.Errorf("%w: taxonomy term %q", content.ErrDuplicateKey, term.Key)
		case errors.Is(scanErr, sql.ErrNoRows):
		default:
			return scanErr
		}
		seen := map[string]bool{term.Key: true}
		parent := term.ParentKey
		for parent != "" {
			if seen[parent] {
				return fmt.Errorf("%w: taxonomy cycle at %q", content.ErrInvalid, term.Key)
			}
			seen[parent] = true
			var next string
			err := tx.QueryRowContext(ctx,
				`SELECT parent_key FROM sc_taxonomy_term WHERE project_key = ? AND experience_key = ? AND term_key = ?`,
				scope.ProjectKey, scope.ExperienceKey, parent).Scan(&next)
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: parent term %q", content.ErrNotFound, parent)
			}
			if err != nil {
				return err
			}
			parent = next
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO sc_taxonomy_term (project_key, experience_key, term_key, label, parent_key) VALUES (?, ?, ?, ?, ?)`,
			scope.ProjectKey, scope.ExperienceKey, term.Key, term.Label, term.ParentKey)
		return err
	})
}

// ListTerms 返回 Scope 内全部分类词（按 Key 排序）。
func (s *Store) ListTerms(ctx context.Context, scope content.Scope) ([]content.TaxonomyTerm, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT term_key, label, parent_key FROM sc_taxonomy_term WHERE project_key = ? AND experience_key = ? ORDER BY term_key`,
		scope.ProjectKey, scope.ExperienceKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]content.TaxonomyTerm, 0)
	for rows.Next() {
		var term content.TaxonomyTerm
		if err := rows.Scan(&term.Key, &term.Label, &term.ParentKey); err != nil {
			return nil, err
		}
		out = append(out, term)
	}
	return out, rows.Err()
}

// BindTerm 把 Entry 绑定到同 Scope 的分类词。
func (s *Store) BindTerm(ctx context.Context, scope content.Scope, entryKey, termKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	if _, err := s.GetEntry(ctx, scope, entryKey); err != nil {
		return err
	}
	var exists int
	row, err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM sc_taxonomy_term WHERE project_key = ? AND experience_key = ? AND term_key = ?`,
		scope.ProjectKey, scope.ExperienceKey, termKey)
	if err != nil {
		return err
	}
	err = row.Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: term %s/%s", content.ErrNotFound, scope.ProjectKey, termKey)
	}
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sc_taxonomy_binding (project_key, experience_key, entry_key, term_key) VALUES (?, ?, ?, ?)`,
		scope.ProjectKey, scope.ExperienceKey, entryKey, termKey)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: taxonomy binding already exists", content.ErrDuplicateKey)
		}
		return err
	}
	return nil
}

// EntryTerms 返回 Entry 绑定的分类词（按 Key 排序）。
func (s *Store) EntryTerms(ctx context.Context, scope content.Scope, entryKey string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT term_key FROM sc_taxonomy_binding WHERE project_key = ? AND experience_key = ? AND entry_key = ? ORDER BY term_key`,
		scope.ProjectKey, scope.ExperienceKey, entryKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]string, 0)
	for rows.Next() {
		var termKey string
		if err := rows.Scan(&termKey); err != nil {
			return nil, err
		}
		out = append(out, termKey)
	}
	return out, rows.Err()
}

func scanEntry(row rowScanner) (content.Entry, error) {
	var (
		entry                  content.Entry
		createdAt, updatedAt   string
		projectKey, experience string
	)
	if err := row.Scan(
		&projectKey, &experience, &entry.Key, &entry.ContentType, &entry.ContentTypeVersion, &entry.Status,
		&entry.CurrentRevision, &entry.PublishedRevision, &createdAt, &updatedAt, &entry.CreatedBy, &entry.UpdatedBy,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return content.Entry{}, fmt.Errorf("%w: entry", content.ErrNotFound)
		}
		return content.Entry{}, err
	}
	entry.Scope = content.Scope{ProjectKey: projectKey, ExperienceKey: experience}
	entry.CreatedAt, _ = db.ParseTime(createdAt)
	entry.UpdatedAt, _ = db.ParseTime(updatedAt)
	return entry, nil
}

func scanRevision(row rowScanner) (content.Revision, error) {
	var (
		revision                content.Revision
		payloadJSON, provenJSON string
		createdAt               string
	)
	if err := row.Scan(
		&revision.Number, &revision.ParentNumber, &revision.ContentType, &revision.ContentTypeVersion,
		&payloadJSON, &provenJSON, &createdAt, &revision.CreatedBy,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return content.Revision{}, fmt.Errorf("%w: revision", content.ErrNotFound)
		}
		return content.Revision{}, err
	}
	revision.Payload = json.RawMessage(payloadJSON)
	if err := json.Unmarshal([]byte(provenJSON), &revision.Provenance); err != nil {
		return content.Revision{}, fmt.Errorf("contentstore: decode revision provenance: %w", err)
	}
	revision.CreatedAt, _ = db.ParseTime(createdAt)
	return revision, nil
}

func insertRevision(ctx context.Context, tx *sql.Tx, scope content.Scope, entryKey string, revision content.Revision) error {
	provenance, err := json.Marshal(revision.Provenance)
	if err != nil {
		return fmt.Errorf("contentstore: encode revision provenance: %w", err)
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO sc_content_revision (project_key, experience_key, entry_key, `+revisionColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		scope.ProjectKey, scope.ExperienceKey, entryKey, revision.Number, revision.ParentNumber, revision.ContentType,
		revision.ContentTypeVersion, string(revision.Payload), string(provenance), db.FormatTime(revision.CreatedAt), revision.CreatedBy,
	)
	return err
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique constraint")
}
