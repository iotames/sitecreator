package cmsstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/rendering"
)

const assetColumns = `id, project_key, sha256, filename, mime, size, width, height, url, created_at, created_by`

var allowedAssetMimes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/webp": true,
	"image/gif":  true,
}

func scanAsset(row rowScanner) (AssetRecord, error) {
	var record AssetRecord
	var createdAt string
	if err := row.Scan(&record.ID, &record.ProjectKey, &record.SHA256, &record.Filename, &record.Mime,
		&record.Size, &record.Width, &record.Height, &record.URL, &createdAt, &record.CreatedBy); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AssetRecord{}, ErrNotFound
		}
		return AssetRecord{}, err
	}
	record.CreatedAt = parseStoredTime(createdAt)
	return record, nil
}

func validateAsset(asset *AssetRecord) error {
	fields := map[string][]string{}
	asset.ProjectKey = strings.TrimSpace(asset.ProjectKey)
	asset.SHA256 = strings.ToLower(strings.TrimSpace(asset.SHA256))
	asset.Filename = strings.TrimSpace(asset.Filename)
	asset.Mime = strings.ToLower(strings.TrimSpace(asset.Mime))
	asset.URL = strings.TrimSpace(asset.URL)
	if asset.ProjectKey == "" {
		fields["project"] = []string{"项目标识不能为空"}
	}
	if len(asset.SHA256) != 64 || strings.Trim(asset.SHA256, "0123456789abcdef") != "" {
		fields["sha256"] = []string{"素材校验和必须为 64 位十六进制"}
	}
	if asset.Filename == "" {
		fields["filename"] = []string{"文件名不能为空"}
	} else if len([]rune(asset.Filename)) > 200 {
		fields["filename"] = []string{"文件名不能超过 200 个字符"}
	}
	if !allowedAssetMimes[asset.Mime] {
		fields["mime"] = []string{"素材类型仅支持 PNG、JPEG、WebP 与 GIF"}
	}
	if asset.Size <= 0 {
		fields["size"] = []string{"素材大小必须大于 0"}
	}
	if !validAssetSlotValue(asset.URL) || !strings.HasPrefix(asset.URL, "/static/uploads/") {
		fields["url"] = []string{"素材地址必须位于 /static/uploads/ 下"}
	}
	if len(fields) > 0 {
		return validationError(fields)
	}
	return nil
}

// CreateAsset 写入素材元数据；同一项目下相同内容（SHA-256）复用已有记录。
func (s *Store) CreateAsset(ctx context.Context, asset AssetRecord) (AssetRecord, bool, error) {
	if err := validateAsset(&asset); err != nil {
		return AssetRecord{}, false, err
	}
	now := db.NowText()
	result, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO sc_cms_asset
		(project_key, sha256, filename, mime, size, width, height, url, created_at, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		asset.ProjectKey, asset.SHA256, asset.Filename, asset.Mime, asset.Size, asset.Width, asset.Height, asset.URL, now, asset.CreatedBy)
	if err != nil {
		return AssetRecord{}, false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return AssetRecord{}, false, err
	}
	if affected == 0 {
		existing, err := s.findAssetBySHA(ctx, asset.ProjectKey, asset.SHA256)
		if err != nil {
			return AssetRecord{}, false, err
		}
		return existing, false, nil
	}
	id, err := result.LastInsertId()
	if err != nil {
		return AssetRecord{}, false, err
	}
	created, err := s.GetAsset(ctx, asset.ProjectKey, id)
	if err != nil {
		return AssetRecord{}, false, err
	}
	return created, true, nil
}

func (s *Store) findAssetBySHA(ctx context.Context, projectKey, sha string) (AssetRecord, error) {
	row, err := s.db.QueryRowContext(ctx, `SELECT `+assetColumns+` FROM sc_cms_asset WHERE project_key = ? AND sha256 = ?`, projectKey, sha)
	if err != nil {
		return AssetRecord{}, err
	}
	return scanAsset(row)
}

// GetAsset 读取项目内指定素材。
func (s *Store) GetAsset(ctx context.Context, projectKey string, id int64) (AssetRecord, error) {
	row, err := s.db.QueryRowContext(ctx, `SELECT `+assetColumns+` FROM sc_cms_asset WHERE project_key = ? AND id = ?`, strings.TrimSpace(projectKey), id)
	if err != nil {
		return AssetRecord{}, err
	}
	return scanAsset(row)
}

// ListAssets 返回项目素材，最新上传在前。
func (s *Store) ListAssets(ctx context.Context, projectKey string) ([]AssetRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+assetColumns+` FROM sc_cms_asset
		WHERE project_key = ? ORDER BY created_at DESC, id DESC`, strings.TrimSpace(projectKey))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]AssetRecord, 0)
	for rows.Next() {
		record, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

// DeleteAsset 删除素材记录并返回被删除的记录，供调用方在确认无引用后清理文件。
func (s *Store) DeleteAsset(ctx context.Context, projectKey string, id int64) (AssetRecord, error) {
	record, err := s.GetAsset(ctx, projectKey, id)
	if err != nil {
		return AssetRecord{}, err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM sc_cms_asset WHERE project_key = ? AND id = ?`, strings.TrimSpace(projectKey), id)
	if err != nil {
		return AssetRecord{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return AssetRecord{}, err
	}
	if affected != 1 {
		return AssetRecord{}, ErrNotFound
	}
	return record, nil
}

// SetAssetSlot 在当前站点文档上写入或清除一个图片槽位绑定，并像站点更新一样递增版本、追加修订。
func (s *Store) SetAssetSlot(ctx context.Context, projectKey, slotKey, assetURL, actor string) (SiteRecord, error) {
	projectKey = strings.TrimSpace(projectKey)
	slotKey = strings.TrimSpace(slotKey)
	assetURL = strings.TrimSpace(assetURL)
	fields := map[string][]string{}
	if !validAssetSlotKey(slotKey) {
		fields["slot_key"] = []string{"槽位 key 不合法"}
	}
	if assetURL != "" && !validAssetSlotValue(assetURL) {
		fields["asset_url"] = []string{"素材地址不合法"}
	}
	if len(fields) > 0 {
		return SiteRecord{}, validationError(fields)
	}
	actor = strings.TrimSpace(actor)
	now := db.NowText()
	var updated SiteRecord
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var name, documentJSON string
		var current int64
		if err := tx.QueryRowContext(ctx, `SELECT name, version, document_json FROM sc_cms_site WHERE project_key = ?`, projectKey).
			Scan(&name, &current, &documentJSON); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		var site rendering.SiteContent
		if err := json.Unmarshal([]byte(documentJSON), &site); err != nil {
			return fmt.Errorf("cmsstore: decode site %s: %w", projectKey, err)
		}
		if assetURL == "" {
			delete(site.AssetSlots, slotKey)
		} else {
			if site.AssetSlots == nil {
				site.AssetSlots = map[string]string{}
			}
			site.AssetSlots[slotKey] = assetURL
		}
		site.ProjectKey = projectKey
		if err := validateSite(&site, nil); err != nil {
			return err
		}
		siteJSON, err := marshalDocument(site)
		if err != nil {
			return err
		}
		next := current + 1
		result, err := tx.ExecContext(ctx, `UPDATE sc_cms_site
			SET name = ?, version = ?, document_json = ?, updated_at = ?, updated_by = ?
			WHERE project_key = ? AND version = ?`, site.Name, next, siteJSON, now, actor, projectKey, current)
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
