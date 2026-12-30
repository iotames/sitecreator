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

const assetColumns = `asset_id, project_key, experience_key, file_name, media_type, size_bytes, sha256, storage_key, source, source_url, rights_json, status, created_at, updated_at, created_by`

// NextAssetSequence 返回下一个素材序号（已有素材行数 + 1），保证重启后 ID 不冲突。
func (s *Store) NextAssetSequence(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sc_asset`)
	if err != nil {
		return 0, err
	}
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count + 1, nil
}

// SaveAsset 插入或更新素材元数据。
func (s *Store) SaveAsset(ctx context.Context, asset content.Asset) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rightsJSON, err := json.Marshal(asset.Rights)
	if err != nil {
		return fmt.Errorf("contentstore: marshal asset rights: %w", err)
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sc_asset (`+assetColumns+`)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(asset_id) DO UPDATE SET
		   project_key = excluded.project_key, experience_key = excluded.experience_key,
		   file_name = excluded.file_name, media_type = excluded.media_type, size_bytes = excluded.size_bytes,
		   sha256 = excluded.sha256, storage_key = excluded.storage_key, source = excluded.source,
		   source_url = excluded.source_url, rights_json = excluded.rights_json, status = excluded.status,
		   created_at = excluded.created_at, updated_at = excluded.updated_at, created_by = excluded.created_by`,
		asset.ID, asset.ProjectKey, asset.ExperienceKey, asset.FileName, asset.MediaType, asset.Size,
		asset.SHA256, asset.StorageKey, asset.Source, asset.SourceURL, string(rightsJSON), asset.Status,
		db.FormatTime(asset.CreatedAt), db.FormatTime(asset.UpdatedAt), asset.CreatedBy,
	)
	return err
}

// GetAsset 返回项目内素材元数据；跨项目或不存在时返回内容未找到错误。
func (s *Store) GetAsset(ctx context.Context, projectKey, assetID string) (content.Asset, error) {
	if err := ctx.Err(); err != nil {
		return content.Asset{}, err
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT `+assetColumns+` FROM sc_asset WHERE project_key = ? AND asset_id = ?`, projectKey, assetID)
	if err != nil {
		return content.Asset{}, err
	}
	asset, err := scanAsset(row)
	if err != nil {
		return content.Asset{}, fmt.Errorf("%w: asset %s/%s", err, projectKey, assetID)
	}
	return asset, nil
}

func scanAsset(row rowScanner) (content.Asset, error) {
	var (
		asset                            content.Asset
		rightsJSON, createdAt, updatedAt string
	)
	if err := row.Scan(
		&asset.ID, &asset.ProjectKey, &asset.ExperienceKey, &asset.FileName, &asset.MediaType, &asset.Size,
		&asset.SHA256, &asset.StorageKey, &asset.Source, &asset.SourceURL, &rightsJSON, &asset.Status,
		&createdAt, &updatedAt, &asset.CreatedBy,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return content.Asset{}, fmt.Errorf("%w: asset", content.ErrNotFound)
		}
		return content.Asset{}, err
	}
	if rightsJSON != "" {
		if err := json.Unmarshal([]byte(rightsJSON), &asset.Rights); err != nil {
			return content.Asset{}, fmt.Errorf("contentstore: decode asset rights: %w", err)
		}
	}
	if parsed, err := db.ParseTime(createdAt); err == nil {
		asset.CreatedAt = parsed
	}
	if parsed, err := db.ParseTime(updatedAt); err == nil {
		asset.UpdatedAt = parsed
	}
	return asset, nil
}

// SaveRendition 写入素材派生记录。
func (s *Store) SaveRendition(ctx context.Context, rendition content.Rendition) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_asset_rendition (rendition_id, asset_id, kind, media_type, width, height, size_bytes, sha256, transform, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(rendition_id) DO UPDATE SET
		   asset_id = excluded.asset_id, kind = excluded.kind, media_type = excluded.media_type,
		   width = excluded.width, height = excluded.height, size_bytes = excluded.size_bytes,
		   sha256 = excluded.sha256, transform = excluded.transform, created_at = excluded.created_at`,
		rendition.ID, rendition.AssetID, rendition.Kind, rendition.MediaType, rendition.Width, rendition.Height,
		rendition.Size, rendition.SHA256, rendition.Transform, db.FormatTime(rendition.CreatedAt),
	)
	return err
}

// ListRenditions 按生成时间返回素材的全部派生。
func (s *Store) ListRenditions(ctx context.Context, assetID string) ([]content.Rendition, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT rendition_id, asset_id, kind, media_type, width, height, size_bytes, sha256, transform, created_at
		 FROM sc_asset_rendition WHERE asset_id = ? ORDER BY created_at, rendition_id`, assetID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]content.Rendition, 0)
	for rows.Next() {
		var (
			rendition content.Rendition
			createdAt string
		)
		if err := rows.Scan(
			&rendition.ID, &rendition.AssetID, &rendition.Kind, &rendition.MediaType, &rendition.Width,
			&rendition.Height, &rendition.Size, &rendition.SHA256, &rendition.Transform, &createdAt,
		); err != nil {
			return nil, err
		}
		if parsed, err := db.ParseTime(createdAt); err == nil {
			rendition.CreatedAt = parsed
		}
		out = append(out, rendition)
	}
	return out, rows.Err()
}

// AddAssetReference 登记素材引用（幂等）。
func (s *Store) AddAssetReference(ctx context.Context, assetID, reference string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO sc_asset_reference (asset_id, reference) VALUES (?, ?)`, assetID, reference)
	return err
}

// RemoveAssetReference 移除素材引用。
func (s *Store) RemoveAssetReference(ctx context.Context, assetID, reference string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM sc_asset_reference WHERE asset_id = ? AND reference = ?`, assetID, reference)
	return err
}

// ListAssetReferences 返回素材的全部引用（排序）。
func (s *Store) ListAssetReferences(ctx context.Context, assetID string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT reference FROM sc_asset_reference WHERE asset_id = ? ORDER BY reference`, assetID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]string, 0)
	for rows.Next() {
		var reference string
		if err := rows.Scan(&reference); err != nil {
			return nil, err
		}
		out = append(out, reference)
	}
	return out, rows.Err()
}

// AppendAssetAudit 追加素材审计事件（只追加）。
func (s *Store) AppendAssetAudit(ctx context.Context, event content.AssetAuditEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_asset_audit (asset_id, actor, action, detail, at) VALUES (?, ?, ?, ?, ?)`,
		event.AssetID, event.Actor, event.Action, event.Detail, db.FormatTime(event.At))
	return err
}

// ListAssetAudit 按发生顺序返回素材审计事件。
func (s *Store) ListAssetAudit(ctx context.Context, assetID string) ([]content.AssetAuditEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT asset_id, actor, action, detail, at FROM sc_asset_audit WHERE asset_id = ? ORDER BY id`, assetID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]content.AssetAuditEvent, 0)
	for rows.Next() {
		var (
			event content.AssetAuditEvent
			at    string
		)
		if err := rows.Scan(&event.AssetID, &event.Actor, &event.Action, &event.Detail, &at); err != nil {
			return nil, err
		}
		if parsed, err := db.ParseTime(at); err == nil {
			event.At = parsed
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

var _ content.AssetStore = (*Store)(nil)
