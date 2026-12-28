package cmsstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/rendering"
)

// CreatePage 新建页面并写入初始修订；路由已存在时返回带当前版本的冲突错误。
func (s *Store) CreatePage(ctx context.Context, projectKey string, page rendering.PageContent, actor string) (PageRecord, error) {
	projectKey = strings.TrimSpace(projectKey)
	route := rendering.NormalizeRoute(page.Route)
	if projectKey == "" {
		return PageRecord{}, validationError(map[string][]string{"project": {"项目标识不能为空"}})
	}
	if err := validatePage(route, &page); err != nil {
		return PageRecord{}, err
	}
	page.Route = route
	actor = strings.TrimSpace(actor)
	documentJSON, err := marshalDocument(page)
	if err != nil {
		return PageRecord{}, err
	}
	now := db.NowText()
	record := PageRecord{ProjectKey: projectKey, Route: route, Title: page.Title, Template: page.Template, Version: 1, Document: page, UpdatedAt: parseStoredTime(now), UpdatedBy: actor}
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var current int64
		findErr := tx.QueryRowContext(ctx, `SELECT version FROM sc_cms_page WHERE project_key = ? AND route = ?`, projectKey, route).Scan(&current)
		if findErr == nil {
			return &ConflictError{CurrentVersion: current}
		}
		if !errors.Is(findErr, sql.ErrNoRows) {
			return findErr
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_page
			(project_key, route, title, template, version, document_json, updated_at, updated_by)
			VALUES (?, ?, ?, ?, 1, ?, ?, ?)`, projectKey, route, page.Title, page.Template, documentJSON, now, actor); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_page_revision
			(project_key, route, version, document_json, created_at, created_by)
			VALUES (?, ?, 1, ?, ?, ?)`, projectKey, route, documentJSON, now, actor)
		return err
	})
	if err != nil {
		return PageRecord{}, err
	}
	return record, nil
}

// DeletePage 删除页面及其全部修订记录。
func (s *Store) DeletePage(ctx context.Context, projectKey, route string) error {
	projectKey = strings.TrimSpace(projectKey)
	route = rendering.NormalizeRoute(route)
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sc_cms_page_revision WHERE project_key = ? AND route = ?`, projectKey, route); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM sc_cms_page WHERE project_key = ? AND route = ?`, projectKey, route)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// RecordCreatedPage 标记页面由内容管理创建，用于区分站点原始页面与可删除条目。
func (s *Store) RecordCreatedPage(ctx context.Context, projectKey, route, actor string) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO sc_cms_created_page (project_key, route, created_at, created_by)
		VALUES (?, ?, ?, ?)`, strings.TrimSpace(projectKey), rendering.NormalizeRoute(route), db.NowText(), strings.TrimSpace(actor))
	return err
}

// ListCreatedPages 返回项目内由内容管理创建的页面集合。
func (s *Store) ListCreatedPages(ctx context.Context, projectKey string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT route FROM sc_cms_created_page WHERE project_key = ?`, strings.TrimSpace(projectKey))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var route string
		if err := rows.Scan(&route); err != nil {
			return nil, err
		}
		out[route] = true
	}
	return out, rows.Err()
}

// ForgetCreatedPage 清除页面的创建来源标记。
func (s *Store) ForgetCreatedPage(ctx context.Context, projectKey, route string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sc_cms_created_page WHERE project_key = ? AND route = ?`,
		strings.TrimSpace(projectKey), rendering.NormalizeRoute(route))
	return err
}
