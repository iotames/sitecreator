package discoverystore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/discovery"
)

type Store struct {
	db *db.DB
}

type rowScanner interface {
	Scan(...any) error
}

const sourceColumns = `id, project_id, source_key, source_type, uri, authorization_state,
	capture_mode, allowed_hosts_json, limits_json, notes, created_at, updated_at`

func storedTime(value string) (time.Time, error) {
	parsed, err := db.ParseTime(value)
	if err != nil {
		return time.Time{}, fmt.Errorf("discoverystore: invalid timestamp %q: %w", value, err)
	}
	return parsed, nil
}

func scanSource(row rowScanner) (discovery.ReferenceSource, error) {
	var source discovery.ReferenceSource
	var sourceType, authorizationState, captureMode, allowedHostsJSON, limitsJSON, createdAt, updatedAt string
	if err := row.Scan(
		&source.ID, &source.ProjectID, &source.SourceKey, &sourceType, &source.URI,
		&authorizationState, &captureMode, &allowedHostsJSON, &limitsJSON, &source.Notes,
		&createdAt, &updatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return discovery.ReferenceSource{}, discovery.ErrNotFound
		}
		return discovery.ReferenceSource{}, err
	}
	source.SourceType = discovery.SourceType(sourceType)
	source.AuthorizationState = discovery.AuthorizationState(authorizationState)
	source.CaptureMode = discovery.CaptureMode(captureMode)
	if err := json.Unmarshal([]byte(allowedHostsJSON), &source.AllowedHosts); err != nil {
		return discovery.ReferenceSource{}, fmt.Errorf("discoverystore: decode allowed hosts: %w", err)
	}
	if err := json.Unmarshal([]byte(limitsJSON), &source.Limits); err != nil {
		return discovery.ReferenceSource{}, fmt.Errorf("discoverystore: decode limits: %w", err)
	}
	var err error
	if source.CreatedAt, err = storedTime(createdAt); err != nil {
		return discovery.ReferenceSource{}, err
	}
	if source.UpdatedAt, err = storedTime(updatedAt); err != nil {
		return discovery.ReferenceSource{}, err
	}
	if _, err := discovery.NormalizeSource(source); err != nil {
		return discovery.ReferenceSource{}, fmt.Errorf("discoverystore: stored source %q is invalid: %w", source.SourceKey, err)
	}
	return source, nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint")
}

// CreateSource 写入一条不可变的来源登记；重复的 project/source_key 返回 ErrConflict。
func (s *Store) CreateSource(ctx context.Context, source discovery.ReferenceSource) error {
	if ctx == nil {
		return fmt.Errorf("discoverystore: CreateSource requires context")
	}
	normalized, err := discovery.NormalizeSource(source)
	if err != nil {
		return err
	}
	source = normalized
	if strings.TrimSpace(source.ID) == "" {
		return fmt.Errorf("discoverystore: source id is required")
	}
	now := time.Now().UTC()
	if source.CreatedAt.IsZero() {
		source.CreatedAt = now
	}
	if source.UpdatedAt.IsZero() {
		source.UpdatedAt = source.CreatedAt
	}
	allowedHostsJSON, err := json.Marshal(source.AllowedHosts)
	if err != nil {
		return fmt.Errorf("discoverystore: encode allowed hosts: %w", err)
	}
	limitsJSON, err := json.Marshal(source.Limits)
	if err != nil {
		return fmt.Errorf("discoverystore: encode limits: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO sc_reference_source
		(id, project_id, source_key, source_type, uri, authorization_state, capture_mode,
		 allowed_hosts_json, limits_json, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		source.ID, source.ProjectID, source.SourceKey, string(source.SourceType), source.URI,
		string(source.AuthorizationState), string(source.CaptureMode), string(allowedHostsJSON),
		string(limitsJSON), source.Notes, db.FormatTime(source.CreatedAt), db.FormatTime(source.UpdatedAt))
	if err != nil {
		if isUniqueViolation(err) {
			return discovery.ErrConflict
		}
		return fmt.Errorf("discoverystore: create source: %w", err)
	}
	return nil
}

// GetSource 返回项目内的来源登记。
func (s *Store) GetSource(ctx context.Context, projectID, sourceKey string) (discovery.ReferenceSource, error) {
	if ctx == nil {
		return discovery.ReferenceSource{}, fmt.Errorf("discoverystore: GetSource requires context")
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT `+sourceColumns+`
		FROM sc_reference_source WHERE project_id = ? AND source_key = ?`,
		strings.TrimSpace(projectID), strings.TrimSpace(sourceKey))
	if err != nil {
		return discovery.ReferenceSource{}, err
	}
	source, err := scanSource(row)
	if err != nil {
		return discovery.ReferenceSource{}, fmt.Errorf("discoverystore: get source: %w", err)
	}
	return source, nil
}

// ListSources 返回项目内全部来源登记，按 source_key 排序。
func (s *Store) ListSources(ctx context.Context, projectID string) ([]discovery.ReferenceSource, error) {
	if ctx == nil {
		return nil, fmt.Errorf("discoverystore: ListSources requires context")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+sourceColumns+`
		FROM sc_reference_source WHERE project_id = ? ORDER BY source_key ASC`, strings.TrimSpace(projectID))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]discovery.ReferenceSource, 0)
	for rows.Next() {
		source, err := scanSource(rows)
		if err != nil {
			return nil, fmt.Errorf("discoverystore: list sources: %w", err)
		}
		out = append(out, source)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("discoverystore: list sources: %w", err)
	}
	return out, nil
}
