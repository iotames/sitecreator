package cmsstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/db"
)

// Release 是内容快照的审批与发布状态机。
const (
	ReleaseStatusPending   = "pending"
	ReleaseStatusApproved  = "approved"
	ReleaseStatusRejected  = "rejected"
	ReleaseStatusPublished = "published"
	ReleaseStatusArchived  = "archived"
)

// ErrReleaseState 表示当前 Release 状态不允许执行该操作。
var ErrReleaseState = errors.New("cmsstore: release state does not allow this operation")

// ReleaseRecord 记录一次不可变内容快照及其人工审批、发布与回滚状态。
type ReleaseRecord struct {
	ID           int64
	ProjectKey   string
	Digest       string
	Status       string
	SiteVersion  int64
	PageCount    int
	CreatedBy    string
	CreatedAt    time.Time
	DecidedBy    string
	DecidedAt    time.Time
	DecisionNote string
	PublishedAt  time.Time
}

const releaseColumns = `id, project_key, digest, status, site_version, page_count, created_by, created_at,
	decided_by, decided_at, decision_note, published_at`

func scanRelease(row rowScanner) (ReleaseRecord, error) {
	var record ReleaseRecord
	var createdAt, decidedAt, publishedAt string
	if err := row.Scan(&record.ID, &record.ProjectKey, &record.Digest, &record.Status, &record.SiteVersion, &record.PageCount,
		&record.CreatedBy, &createdAt, &record.DecidedBy, &decidedAt, &record.DecisionNote, &publishedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ReleaseRecord{}, ErrNotFound
		}
		return ReleaseRecord{}, err
	}
	record.CreatedAt = parseStoredTime(createdAt)
	record.DecidedAt = parseStoredTime(decidedAt)
	record.PublishedAt = parseStoredTime(publishedAt)
	return record, nil
}

// CreateRelease 幂等登记不可变快照；被拒绝的同一快照可重新提交待审批。
func (s *Store) CreateRelease(ctx context.Context, record ReleaseRecord) (ReleaseRecord, error) {
	record.ProjectKey = strings.TrimSpace(record.ProjectKey)
	record.Digest = strings.TrimSpace(record.Digest)
	record.CreatedBy = strings.TrimSpace(record.CreatedBy)
	fields := map[string][]string{}
	if record.ProjectKey == "" {
		fields["project"] = []string{"项目标识不能为空"}
	}
	if record.Digest == "" {
		fields["digest"] = []string{"快照摘要不能为空"}
	}
	if record.SiteVersion < 1 {
		fields["site_version"] = []string{"site_version 必须大于 0"}
	}
	if record.PageCount < 0 {
		fields["page_count"] = []string{"page_count 不能为负数"}
	}
	if len(fields) > 0 {
		return ReleaseRecord{}, validationError(fields)
	}
	if record.CreatedBy == "" {
		record.CreatedBy = "system"
	}
	now := db.NowText()
	var out ReleaseRecord
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		existing, err := scanRelease(tx.QueryRowContext(ctx, `SELECT `+releaseColumns+`
			FROM sc_cms_release WHERE project_key = ? AND digest = ?`, record.ProjectKey, record.Digest))
		if err == nil {
			if existing.Status == ReleaseStatusRejected {
				if _, err := tx.ExecContext(ctx, `UPDATE sc_cms_release
					SET status = ?, created_by = ?, created_at = ?, decided_by = '', decided_at = '', decision_note = '', published_at = ''
					WHERE id = ?`, ReleaseStatusPending, record.CreatedBy, now, existing.ID); err != nil {
					return err
				}
				existing.Status = ReleaseStatusPending
				existing.CreatedBy = record.CreatedBy
				existing.CreatedAt = parseStoredTime(now)
				existing.DecidedBy = ""
				existing.DecidedAt = time.Time{}
				existing.DecisionNote = ""
				existing.PublishedAt = time.Time{}
				existing.SiteVersion = record.SiteVersion
				existing.PageCount = record.PageCount
				if _, err := tx.ExecContext(ctx, `UPDATE sc_cms_release SET site_version = ?, page_count = ? WHERE id = ?`,
					record.SiteVersion, record.PageCount, existing.ID); err != nil {
					return err
				}
			}
			out = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_release
			(project_key, digest, status, site_version, page_count, created_by, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, record.ProjectKey, record.Digest, ReleaseStatusPending,
			record.SiteVersion, record.PageCount, record.CreatedBy, now)
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		out = ReleaseRecord{
			ID: id, ProjectKey: record.ProjectKey, Digest: record.Digest, Status: ReleaseStatusPending,
			SiteVersion: record.SiteVersion, PageCount: record.PageCount, CreatedBy: record.CreatedBy,
			CreatedAt: parseStoredTime(now),
		}
		return nil
	})
	if err != nil {
		return ReleaseRecord{}, err
	}
	return out, nil
}

// GetRelease 读取指定项目的一条 Release。
func (s *Store) GetRelease(ctx context.Context, projectKey string, id int64) (ReleaseRecord, error) {
	if id < 1 {
		return ReleaseRecord{}, validationError(map[string][]string{"id": {"发布版本 id 必须为正整数"}})
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT `+releaseColumns+`
		FROM sc_cms_release WHERE project_key = ? AND id = ?`, strings.TrimSpace(projectKey), id)
	if err != nil {
		return ReleaseRecord{}, err
	}
	return scanRelease(row)
}

// ListReleases 返回项目最近提交的 Release，最新在前。
func (s *Store) ListReleases(ctx context.Context, projectKey string, limit int) ([]ReleaseRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+releaseColumns+`
		FROM sc_cms_release WHERE project_key = ? ORDER BY id DESC LIMIT ?`, strings.TrimSpace(projectKey), limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]ReleaseRecord, 0)
	for rows.Next() {
		record, err := scanRelease(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

// ActiveRelease 返回当前正在对外提供渲染的 Release；尚无发布版本时返回 ErrNotFound。
func (s *Store) ActiveRelease(ctx context.Context, projectKey string) (ReleaseRecord, error) {
	row, err := s.db.QueryRowContext(ctx, `SELECT `+releaseColumns+`
		FROM sc_cms_release WHERE project_key = ? AND status = ? ORDER BY id DESC LIMIT 1`,
		strings.TrimSpace(projectKey), ReleaseStatusPublished)
	if err != nil {
		return ReleaseRecord{}, err
	}
	return scanRelease(row)
}

// ApproveRelease 由人工批准待审批 Release。
func (s *Store) ApproveRelease(ctx context.Context, projectKey string, id int64, actor, note string) (ReleaseRecord, error) {
	return s.decideRelease(ctx, projectKey, id, ReleaseStatusApproved, actor, note)
}

// RejectRelease 由人工拒绝待审批 Release。
func (s *Store) RejectRelease(ctx context.Context, projectKey string, id int64, actor, note string) (ReleaseRecord, error) {
	return s.decideRelease(ctx, projectKey, id, ReleaseStatusRejected, actor, note)
}

func (s *Store) decideRelease(ctx context.Context, projectKey string, id int64, nextStatus, actor, note string) (ReleaseRecord, error) {
	projectKey = strings.TrimSpace(projectKey)
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return ReleaseRecord{}, validationError(map[string][]string{"actor": {"审批人不能为空"}})
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 1000 {
		return ReleaseRecord{}, validationError(map[string][]string{"note": {"审批备注不能超过 1000 个字符"}})
	}
	now := db.NowText()
	var out ReleaseRecord
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		record, err := scanRelease(tx.QueryRowContext(ctx, `SELECT `+releaseColumns+`
			FROM sc_cms_release WHERE project_key = ? AND id = ?`, projectKey, id))
		if err != nil {
			return err
		}
		if record.Status != ReleaseStatusPending {
			return fmt.Errorf("%w: %s", ErrReleaseState, record.Status)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE sc_cms_release
			SET status = ?, decided_by = ?, decided_at = ?, decision_note = ? WHERE id = ?`,
			nextStatus, actor, now, note, id); err != nil {
			return err
		}
		record.Status = nextStatus
		record.DecidedBy = actor
		record.DecidedAt = parseStoredTime(now)
		record.DecisionNote = note
		out = record
		return nil
	})
	if err != nil {
		return ReleaseRecord{}, err
	}
	return out, nil
}

func activateRelease(ctx context.Context, tx *sql.Tx, projectKey string, record ReleaseRecord, now string) (ReleaseRecord, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE sc_cms_release SET status = ?
		WHERE project_key = ? AND status = ?`, ReleaseStatusArchived, projectKey, ReleaseStatusPublished); err != nil {
		return ReleaseRecord{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sc_cms_release SET status = ?, published_at = ? WHERE id = ?`,
		ReleaseStatusPublished, now, record.ID); err != nil {
		return ReleaseRecord{}, err
	}
	record.Status = ReleaseStatusPublished
	record.PublishedAt = parseStoredTime(now)
	return record, nil
}

// PublishRelease 将已批准 Release 激活为公开运行版本；此前生效版本自动归档。
func (s *Store) PublishRelease(ctx context.Context, projectKey string, id int64) (ReleaseRecord, error) {
	projectKey = strings.TrimSpace(projectKey)
	now := db.NowText()
	var out ReleaseRecord
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		record, err := scanRelease(tx.QueryRowContext(ctx, `SELECT `+releaseColumns+`
			FROM sc_cms_release WHERE project_key = ? AND id = ?`, projectKey, id))
		if err != nil {
			return err
		}
		switch record.Status {
		case ReleaseStatusApproved:
		case ReleaseStatusPublished:
			out = record
			return nil
		default:
			return fmt.Errorf("%w: %s", ErrReleaseState, record.Status)
		}
		out, err = activateRelease(ctx, tx, projectKey, record, now)
		return err
	})
	if err != nil {
		return ReleaseRecord{}, err
	}
	return out, nil
}

// RollbackRelease 将历史上曾发布过的 Release 重新激活为公开运行版本。
func (s *Store) RollbackRelease(ctx context.Context, projectKey string, id int64) (ReleaseRecord, error) {
	projectKey = strings.TrimSpace(projectKey)
	now := db.NowText()
	var out ReleaseRecord
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		record, err := scanRelease(tx.QueryRowContext(ctx, `SELECT `+releaseColumns+`
			FROM sc_cms_release WHERE project_key = ? AND id = ?`, projectKey, id))
		if err != nil {
			return err
		}
		if record.Status == ReleaseStatusPublished {
			out = record
			return nil
		}
		if record.PublishedAt.IsZero() {
			return fmt.Errorf("%w: release has never been published", ErrReleaseState)
		}
		out, err = activateRelease(ctx, tx, projectKey, record, now)
		return err
	})
	if err != nil {
		return ReleaseRecord{}, err
	}
	return out, nil
}
