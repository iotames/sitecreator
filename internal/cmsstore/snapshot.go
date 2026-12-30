package cmsstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/rendering"
)

const (
	SnapshotFormat        = "sitecreator.cms.snapshot"
	SnapshotFormatVersion = 1
)

// ErrSnapshotConflict 表示目标项目已有内容，而调用方没有显式允许覆盖。
var ErrSnapshotConflict = errors.New("cmsstore: content snapshot target already exists")

// ContentSnapshot 是 CMS 当前站点与页面文档的可迁移快照。
// 快照不包含账号、审计、修订历史和媒体文件；完整灾难恢复仍需备份 data 目录。
type ContentSnapshot struct {
	Format        string                  `json:"format"`
	FormatVersion int                     `json:"format_version"`
	ExportedAt    time.Time               `json:"exported_at"`
	ProjectKey    string                  `json:"project_key"`
	SiteVersion   int64                   `json:"site_version"`
	Site          rendering.SiteContent   `json:"site"`
	Pages         []rendering.PageContent `json:"pages"`
}

// ImportResult 汇总一次快照导入的结果。
type ImportResult struct {
	ProjectKey   string
	SiteVersion  int64
	PageCount    int
	RemovedPages int
	Replaced     bool
}

// ExportSnapshot 读取指定项目的当前站点与全部页面文档，生成带版本信息的快照。
func (s *Store) ExportSnapshot(ctx context.Context, projectKey string) (ContentSnapshot, error) {
	projectKey = strings.TrimSpace(projectKey)
	if projectKey == "" {
		return ContentSnapshot{}, validationError(map[string][]string{"project": {"项目标识不能为空"}})
	}
	snapshot := ContentSnapshot{
		Format:        SnapshotFormat,
		FormatVersion: SnapshotFormatVersion,
		ExportedAt:    time.Now().UTC(),
		ProjectKey:    projectKey,
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, `SELECT s.project_key, s.name, s.version, s.document_json, s.updated_at, s.updated_by,
			(SELECT COUNT(*) FROM sc_cms_page p WHERE p.project_key = s.project_key)
			FROM sc_cms_site s WHERE s.project_key = ?`, projectKey)
		site, err := scanSiteWithCount(row)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT `+pageColumns+`
			FROM sc_cms_page WHERE project_key = ?
			ORDER BY CASE WHEN route = '/' THEN 0 ELSE 1 END, route`, projectKey)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		pages := make([]rendering.PageContent, 0)
		for rows.Next() {
			record, err := scanPage(rows)
			if err != nil {
				return err
			}
			pages = append(pages, record.Document)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		snapshot.SiteVersion = site.Version
		snapshot.Site = site.Document
		snapshot.Pages = pages
		return nil
	})
	if err != nil {
		return ContentSnapshot{}, err
	}
	return snapshot, nil
}

// ValidateSnapshot 校验快照格式、项目标识、站点文档与页面文档；不会修改传入值。
func ValidateSnapshot(snapshot ContentSnapshot) error {
	_, _, _, err := prepareSnapshot(snapshot)
	return err
}

func prepareSnapshot(snapshot ContentSnapshot) (string, rendering.SiteContent, []rendering.PageContent, error) {
	fields := map[string][]string{}
	if snapshot.Format != SnapshotFormat {
		fields["format"] = []string{"快照格式标识不受支持"}
	}
	if snapshot.FormatVersion != SnapshotFormatVersion {
		fields["format_version"] = []string{fmt.Sprintf("仅支持格式版本 %d", SnapshotFormatVersion)}
	}
	projectKey := strings.TrimSpace(snapshot.ProjectKey)
	if projectKey == "" {
		fields["project_key"] = []string{"项目标识不能为空"}
	}
	site := snapshot.Site
	if value := strings.TrimSpace(site.ProjectKey); value != "" && value != projectKey {
		fields["site.project_key"] = []string{"站点文档的项目标识与快照不一致"}
	}
	if len(fields) > 0 {
		return "", rendering.SiteContent{}, nil, validationError(fields)
	}
	site.ProjectKey = projectKey
	if err := validateSite(&site, nil); err != nil {
		return "", rendering.SiteContent{}, nil, err
	}
	pages := make([]rendering.PageContent, len(snapshot.Pages))
	seenRoutes := make(map[string]struct{}, len(snapshot.Pages))
	for index := range snapshot.Pages {
		page := snapshot.Pages[index]
		route := rendering.NormalizeRoute(page.Route)
		if err := validatePage(route, &page); err != nil {
			return "", rendering.SiteContent{}, nil, err
		}
		if _, exists := seenRoutes[page.Route]; exists {
			return "", rendering.SiteContent{}, nil, validationError(map[string][]string{
				fmt.Sprintf("pages[%d].route", index): {"页面路由在快照中重复"},
			})
		}
		seenRoutes[page.Route] = struct{}{}
		pages[index] = page
	}
	return projectKey, site, pages, nil
}

// EncodeSnapshot 以带缩进的 JSON 写出快照，保留中文原文便于纳入版本管理。
func EncodeSnapshot(writer io.Writer, snapshot ContentSnapshot) error {
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(snapshot); err != nil {
		return fmt.Errorf("cmsstore: encode snapshot: %w", err)
	}
	return nil
}

// DecodeSnapshot 严格解析单个快照 JSON 对象，拒绝未知字段与尾随内容。
func DecodeSnapshot(reader io.Reader) (ContentSnapshot, error) {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	var snapshot ContentSnapshot
	if err := decoder.Decode(&snapshot); err != nil {
		return ContentSnapshot{}, fmt.Errorf("cmsstore: decode snapshot: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return ContentSnapshot{}, errors.New("cmsstore: decode snapshot: 快照文件只能包含一个 JSON 对象")
		}
		return ContentSnapshot{}, fmt.Errorf("cmsstore: decode snapshot: %w", err)
	}
	return snapshot, nil
}

// ImportSnapshot 将快照写入数据库。
// 目标项目不存在时直接导入为 v1；存在时必须显式 replace，此时站点与页面追加新版本，
// 快照中不存在的当前页面会被删除，但历史版本保留。
func (s *Store) ImportSnapshot(ctx context.Context, snapshot ContentSnapshot, replace bool, actor string) (ImportResult, error) {
	projectKey, site, pages, err := prepareSnapshot(snapshot)
	if err != nil {
		return ImportResult{}, err
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "snapshot-import"
	}
	siteJSON, err := marshalDocument(site)
	if err != nil {
		return ImportResult{}, err
	}
	now := db.NowText()
	result := ImportResult{ProjectKey: projectKey, PageCount: len(pages)}
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var currentSiteVersion int64
		findSiteErr := tx.QueryRowContext(ctx, `SELECT version FROM sc_cms_site WHERE project_key = ?`, projectKey).Scan(&currentSiteVersion)
		hasSite := findSiteErr == nil
		if findSiteErr != nil && !errors.Is(findSiteErr, sql.ErrNoRows) {
			return findSiteErr
		}
		if hasSite && !replace {
			return fmt.Errorf("%w: %s", ErrSnapshotConflict, projectKey)
		}
		nextSiteVersion := int64(1)
		if hasSite {
			nextSiteVersion = currentSiteVersion + 1
			if _, err := tx.ExecContext(ctx, `UPDATE sc_cms_site
				SET name = ?, version = ?, document_json = ?, updated_at = ?, updated_by = ?
				WHERE project_key = ?`, site.Name, nextSiteVersion, siteJSON, now, actor, projectKey); err != nil {
				return err
			}
		} else {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM sc_cms_site_revision WHERE project_key = ?`, projectKey).Scan(&nextSiteVersion); err != nil {
				return err
			}
			nextSiteVersion++
			if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_site
				(project_key, name, version, document_json, updated_at, updated_by)
				VALUES (?, ?, ?, ?, ?, ?)`, projectKey, site.Name, nextSiteVersion, siteJSON, now, actor); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_site_revision
			(project_key, version, document_json, created_at, created_by)
			VALUES (?, ?, ?, ?, ?)`, projectKey, nextSiteVersion, siteJSON, now, actor); err != nil {
			return err
		}
		result.SiteVersion = nextSiteVersion
		result.Replaced = hasSite

		keptRoutes := make(map[string]struct{}, len(pages))
		for _, page := range pages {
			keptRoutes[page.Route] = struct{}{}
			pageJSON, err := marshalDocument(page)
			if err != nil {
				return err
			}
			var currentPageVersion int64
			findPageErr := tx.QueryRowContext(ctx, `SELECT version FROM sc_cms_page WHERE project_key = ? AND route = ?`, projectKey, page.Route).Scan(&currentPageVersion)
			switch {
			case errors.Is(findPageErr, sql.ErrNoRows):
				nextPageVersion := int64(1)
				var maxRevisionVersion int64
				if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM sc_cms_page_revision WHERE project_key = ? AND route = ?`, projectKey, page.Route).Scan(&maxRevisionVersion); err != nil {
					return err
				}
				if maxRevisionVersion >= nextPageVersion {
					nextPageVersion = maxRevisionVersion + 1
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_page
					(project_key, route, title, template, version, document_json, updated_at, updated_by)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, projectKey, page.Route, page.Title, page.Template, nextPageVersion, pageJSON, now, actor); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_page_revision
					(project_key, route, version, document_json, created_at, created_by)
					VALUES (?, ?, ?, ?, ?, ?)`, projectKey, page.Route, nextPageVersion, pageJSON, now, actor); err != nil {
					return err
				}
			case findPageErr != nil:
				return findPageErr
			case !replace:
				return fmt.Errorf("%w: %s", ErrSnapshotConflict, projectKey)
			default:
				nextPageVersion := currentPageVersion + 1
				if _, err := tx.ExecContext(ctx, `UPDATE sc_cms_page
					SET title = ?, template = ?, version = ?, document_json = ?, updated_at = ?, updated_by = ?
					WHERE project_key = ? AND route = ?`, page.Title, page.Template, nextPageVersion, pageJSON, now, actor, projectKey, page.Route); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO sc_cms_page_revision
					(project_key, route, version, document_json, created_at, created_by)
					VALUES (?, ?, ?, ?, ?, ?)`, projectKey, page.Route, nextPageVersion, pageJSON, now, actor); err != nil {
					return err
				}
			}
		}
		if !replace {
			return nil
		}
		rows, err := tx.QueryContext(ctx, `SELECT route FROM sc_cms_page WHERE project_key = ?`, projectKey)
		if err != nil {
			return err
		}
		var obsoleteRoutes []string
		for rows.Next() {
			var route string
			if err := rows.Scan(&route); err != nil {
				_ = rows.Close()
				return err
			}
			if _, kept := keptRoutes[route]; !kept {
				obsoleteRoutes = append(obsoleteRoutes, route)
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, route := range obsoleteRoutes {
			if _, err := tx.ExecContext(ctx, `DELETE FROM sc_cms_page WHERE project_key = ? AND route = ?`, projectKey, route); err != nil {
				return err
			}
		}
		result.RemovedPages = len(obsoleteRoutes)
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}
