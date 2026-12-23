package cmsstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/rendering"
)

const siteColumns = `project_key, name, version, document_json, updated_at, updated_by`
const pageColumns = `project_key, route, title, template, version, document_json, updated_at, updated_by`

type rowScanner interface {
	Scan(dest ...any) error
}

func parseStoredTime(value string) time.Time {
	if parsed, err := db.ParseTime(value); err == nil {
		return parsed
	}
	return time.Time{}
}

func scanSite(row rowScanner) (SiteRecord, error) {
	var record SiteRecord
	var documentJSON, updatedAt string
	if err := row.Scan(&record.ProjectKey, &record.Name, &record.Version, &documentJSON, &updatedAt, &record.UpdatedBy); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SiteRecord{}, ErrNotFound
		}
		return SiteRecord{}, err
	}
	if err := json.Unmarshal([]byte(documentJSON), &record.Document); err != nil {
		return SiteRecord{}, fmt.Errorf("cmsstore: decode site %s: %w", record.ProjectKey, err)
	}
	record.UpdatedAt = parseStoredTime(updatedAt)
	return record, nil
}

func scanSiteWithCount(row rowScanner) (SiteRecord, error) {
	var record SiteRecord
	var documentJSON, updatedAt string
	if err := row.Scan(&record.ProjectKey, &record.Name, &record.Version, &documentJSON, &updatedAt, &record.UpdatedBy, &record.PageCount); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SiteRecord{}, ErrNotFound
		}
		return SiteRecord{}, err
	}
	if err := json.Unmarshal([]byte(documentJSON), &record.Document); err != nil {
		return SiteRecord{}, fmt.Errorf("cmsstore: decode site %s: %w", record.ProjectKey, err)
	}
	record.UpdatedAt = parseStoredTime(updatedAt)
	return record, nil
}

func scanPage(row rowScanner) (PageRecord, error) {
	var record PageRecord
	var documentJSON, updatedAt string
	if err := row.Scan(&record.ProjectKey, &record.Route, &record.Title, &record.Template, &record.Version, &documentJSON, &updatedAt, &record.UpdatedBy); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return PageRecord{}, ErrNotFound
		}
		return PageRecord{}, err
	}
	if err := json.Unmarshal([]byte(documentJSON), &record.Document); err != nil {
		return PageRecord{}, fmt.Errorf("cmsstore: decode page %s: %w", record.Route, err)
	}
	record.UpdatedAt = parseStoredTime(updatedAt)
	return record, nil
}

func marshalDocument(value any) (string, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// ListSites 返回全部由 CMS 管理的站点摘要。
func (s *Store) ListSites(ctx context.Context) ([]SiteRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.project_key, s.name, s.version, s.document_json, s.updated_at, s.updated_by,
		(SELECT COUNT(*) FROM sc_cms_page p WHERE p.project_key = s.project_key)
		FROM sc_cms_site s ORDER BY s.project_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SiteRecord, 0)
	for rows.Next() {
		record, err := scanSiteWithCount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

// GetSite 返回站点内容、当前版本和页面数量。
func (s *Store) GetSite(ctx context.Context, projectKey string) (SiteRecord, error) {
	row, err := s.db.QueryRowContext(ctx, `SELECT s.project_key, s.name, s.version, s.document_json, s.updated_at, s.updated_by,
		(SELECT COUNT(*) FROM sc_cms_page p WHERE p.project_key = s.project_key)
		FROM sc_cms_site s WHERE s.project_key = ?`, strings.TrimSpace(projectKey))
	if err != nil {
		return SiteRecord{}, err
	}
	return scanSiteWithCount(row)
}

// ListPages 返回站点全部页面摘要，首页优先，其余按路由排序。
func (s *Store) ListPages(ctx context.Context, projectKey string) ([]PageSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT route, title, template, version, updated_at, updated_by
		FROM sc_cms_page WHERE project_key = ?
		ORDER BY CASE WHEN route = '/' THEN 0 ELSE 1 END, route`, strings.TrimSpace(projectKey))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PageSummary, 0)
	for rows.Next() {
		var item PageSummary
		var updatedAt string
		if err := rows.Scan(&item.Route, &item.Title, &item.Template, &item.Version, &updatedAt, &item.UpdatedBy); err != nil {
			return nil, err
		}
		item.UpdatedAt = parseStoredTime(updatedAt)
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetPage 返回指定路由的当前页面内容。
func (s *Store) GetPage(ctx context.Context, projectKey, route string) (PageRecord, error) {
	route = rendering.NormalizeRoute(route)
	row, err := s.db.QueryRowContext(ctx, `SELECT `+pageColumns+`
		FROM sc_cms_page WHERE project_key = ? AND route = ?`, strings.TrimSpace(projectKey), route)
	if err != nil {
		return PageRecord{}, err
	}
	return scanPage(row)
}

// AllPages 返回站点全部页面的完整文档，供渲染器使用。
func (s *Store) AllPages(ctx context.Context, projectKey string) ([]rendering.PageContent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+pageColumns+`
		FROM sc_cms_page WHERE project_key = ?
		ORDER BY CASE WHEN route = '/' THEN 0 ELSE 1 END, route`, strings.TrimSpace(projectKey))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]rendering.PageContent, 0)
	for rows.Next() {
		record, err := scanPage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, record.Document)
	}
	return out, rows.Err()
}

// Seed 从生成产物首次灌入站点与页面；已有页面不会被覆盖，缺失页面会补齐。
func (s *Store) Seed(ctx context.Context, projectKey string, site rendering.SiteContent, pages []rendering.PageContent, actor string) (bool, error) {
	projectKey = strings.TrimSpace(projectKey)
	if projectKey == "" {
		return false, validationError(map[string][]string{"project": {"项目标识不能为空"}})
	}
	site.ProjectKey = projectKey
	if err := validateSite(&site); err != nil {
		return false, err
	}
	normalized := make([]rendering.PageContent, len(pages))
	for index := range pages {
		normalized[index] = pages[index]
		if err := validatePage(normalized[index].Route, &normalized[index]); err != nil {
			return false, err
		}
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "seed"
	}
	siteJSON, err := marshalDocument(site)
	if err != nil {
		return false, err
	}
	created := false
	now := db.NowText()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var existingVersion int64
		findErr := tx.QueryRowContext(ctx, `SELECT version FROM sc_cms_site WHERE project_key = ?`, projectKey).Scan(&existingVersion)
		switch {
		case errors.Is(findErr, sql.ErrNoRows):
			if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_site (project_key, name, version, document_json, updated_at, updated_by)
				VALUES (?, ?, 1, ?, ?, ?)`, projectKey, site.Name, siteJSON, now, actor); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_site_revision (project_key, version, document_json, created_at, created_by)
				VALUES (?, 1, ?, ?, ?)`, projectKey, siteJSON, now, actor); err != nil {
				return err
			}
			created = true
		case findErr != nil:
			return findErr
		}
		for _, page := range normalized {
			pageJSON, err := marshalDocument(page)
			if err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO sc_cms_page
				(project_key, route, title, template, version, document_json, updated_at, updated_by)
				VALUES (?, ?, ?, ?, 1, ?, ?, ?)`, projectKey, page.Route, page.Title, page.Template, pageJSON, now, actor)
			if err != nil {
				return err
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if affected == 0 {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_page_revision
				(project_key, route, version, document_json, created_at, created_by)
				VALUES (?, ?, 1, ?, ?, ?)`, projectKey, page.Route, pageJSON, now, actor); err != nil {
				return err
			}
		}
		return nil
	})
	return created, err
}

// UpdateSite 在乐观并发校验通过后保存站点内容并追加修订记录。
func (s *Store) UpdateSite(ctx context.Context, projectKey string, baseVersion int64, site rendering.SiteContent, actor string) (SiteRecord, error) {
	projectKey = strings.TrimSpace(projectKey)
	site.ProjectKey = projectKey
	if baseVersion < 1 {
		return SiteRecord{}, validationError(map[string][]string{"base_version": {"base_version 必须大于 0"}})
	}
	if err := validateSite(&site); err != nil {
		return SiteRecord{}, err
	}
	actor = strings.TrimSpace(actor)
	siteJSON, err := marshalDocument(site)
	if err != nil {
		return SiteRecord{}, err
	}
	now := db.NowText()
	var updated SiteRecord
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var current int64
		if err := tx.QueryRowContext(ctx, `SELECT version FROM sc_cms_site WHERE project_key = ?`, projectKey).Scan(&current); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if current != baseVersion {
			return &ConflictError{CurrentVersion: current}
		}
		next := current + 1
		result, err := tx.ExecContext(ctx, `UPDATE sc_cms_site
			SET name = ?, version = ?, document_json = ?, updated_at = ?, updated_by = ?
			WHERE project_key = ? AND version = ?`, site.Name, next, siteJSON, now, actor, projectKey, baseVersion)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return &ConflictError{CurrentVersion: current}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_site_revision
			(project_key, version, document_json, created_at, created_by)
			VALUES (?, ?, ?, ?, ?)`, projectKey, next, siteJSON, now, actor); err != nil {
			return err
		}
		updated = SiteRecord{ProjectKey: projectKey, Name: site.Name, Version: next, Document: site, UpdatedAt: parseStoredTime(now), UpdatedBy: actor}
		return nil
	})
	if err != nil {
		return SiteRecord{}, err
	}
	count, err := s.countPages(ctx, projectKey)
	if err != nil {
		return SiteRecord{}, err
	}
	updated.PageCount = count
	return updated, nil
}

// UpdatePage 在乐观并发校验通过后保存页面内容并追加修订记录。
func (s *Store) UpdatePage(ctx context.Context, projectKey, route string, baseVersion int64, page rendering.PageContent, actor string) (PageRecord, error) {
	projectKey = strings.TrimSpace(projectKey)
	route = rendering.NormalizeRoute(route)
	if baseVersion < 1 {
		return PageRecord{}, validationError(map[string][]string{"base_version": {"base_version 必须大于 0"}})
	}
	if err := validatePage(route, &page); err != nil {
		return PageRecord{}, err
	}
	actor = strings.TrimSpace(actor)
	pageJSON, err := marshalDocument(page)
	if err != nil {
		return PageRecord{}, err
	}
	now := db.NowText()
	updated := PageRecord{ProjectKey: projectKey, Route: route, Title: page.Title, Template: page.Template, Document: page, UpdatedAt: parseStoredTime(now), UpdatedBy: actor}
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var current int64
		if err := tx.QueryRowContext(ctx, `SELECT version FROM sc_cms_page WHERE project_key = ? AND route = ?`, projectKey, route).Scan(&current); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if current != baseVersion {
			return &ConflictError{CurrentVersion: current}
		}
		next := current + 1
		updated.Version = next
		result, err := tx.ExecContext(ctx, `UPDATE sc_cms_page
			SET title = ?, template = ?, version = ?, document_json = ?, updated_at = ?, updated_by = ?
			WHERE project_key = ? AND route = ? AND version = ?`,
			page.Title, page.Template, next, pageJSON, now, actor, projectKey, route, baseVersion)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return &ConflictError{CurrentVersion: current}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO sc_cms_page_revision
			(project_key, route, version, document_json, created_at, created_by)
			VALUES (?, ?, ?, ?, ?, ?)`, projectKey, route, next, pageJSON, now, actor)
		return err
	})
	if err != nil {
		return PageRecord{}, err
	}
	return updated, nil
}

func (s *Store) countPages(ctx context.Context, projectKey string) (int, error) {
	var count int
	row, err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sc_cms_page WHERE project_key = ?`, projectKey)
	if err != nil {
		return 0, err
	}
	err = row.Scan(&count)
	return count, err
}

// ListPageRevisions 返回页面历史版本摘要，最新版本在前。
func (s *Store) ListPageRevisions(ctx context.Context, projectKey, route string, limit int) ([]RevisionSummary, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT version, created_at, created_by
		FROM sc_cms_page_revision WHERE project_key = ? AND route = ?
		ORDER BY version DESC LIMIT ?`, strings.TrimSpace(projectKey), rendering.NormalizeRoute(route), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RevisionSummary, 0)
	for rows.Next() {
		var item RevisionSummary
		var createdAt string
		if err := rows.Scan(&item.Version, &createdAt, &item.CreatedBy); err != nil {
			return nil, err
		}
		item.CreatedAt = parseStoredTime(createdAt)
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetPageRevision 读取指定页面历史版本。
func (s *Store) GetPageRevision(ctx context.Context, projectKey, route string, revisionVersion int64) (RevisionRecord, error) {
	var documentJSON, createdAt, createdBy string
	row, err := s.db.QueryRowContext(ctx, `SELECT document_json, created_at, created_by
		FROM sc_cms_page_revision WHERE project_key = ? AND route = ? AND version = ?`,
		strings.TrimSpace(projectKey), rendering.NormalizeRoute(route), revisionVersion)
	if err != nil {
		return RevisionRecord{}, err
	}
	err = row.Scan(&documentJSON, &createdAt, &createdBy)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return RevisionRecord{}, ErrNotFound
		}
		return RevisionRecord{}, err
	}
	record := RevisionRecord{Version: revisionVersion, CreatedAt: parseStoredTime(createdAt), CreatedBy: createdBy}
	if err := json.Unmarshal([]byte(documentJSON), &record.Document); err != nil {
		return RevisionRecord{}, fmt.Errorf("cmsstore: decode revision %d: %w", revisionVersion, err)
	}
	return record, nil
}

// RestorePageRevision 将指定历史版本复制为新的当前版本；原历史记录保持不变。
func (s *Store) RestorePageRevision(ctx context.Context, projectKey, route string, baseVersion, revisionVersion int64, actor string) (PageRecord, error) {
	if revisionVersion < 1 {
		return PageRecord{}, validationError(map[string][]string{"revision_version": {"revision_version 必须大于 0"}})
	}
	revision, err := s.GetPageRevision(ctx, projectKey, route, revisionVersion)
	if err != nil {
		return PageRecord{}, err
	}
	return s.UpdatePage(ctx, projectKey, route, baseVersion, revision.Document, actor)
}
