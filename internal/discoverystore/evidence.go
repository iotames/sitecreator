package discoverystore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/discovery"
)

const captureColumns = `id, project_id, source_key, source_type, location, final_location,
	capture_mode, mime, object_key, sha256, size, http_status, extractor_version, rights_state,
	legal_hold, retain_until, metadata_json, captured_at, created_at`

const assetColumns = `id, project_id, source_key, capture_id, location, asset_kind, mime,
	object_key, sha256, size, extractor_version, rights_state, captured_at, created_at`

const edgeColumns = `id, project_id, source_key, from_location, to_location, relation, status,
	skip_reason, depth, created_at`

const findingColumns = `id, project_id, source_key, capture_id, kind, statement, anchor_json,
	details_json, extractor_version, rights_state, created_at`

func scanCapture(row rowScanner) (discovery.SourceCapture, error) {
	var capture discovery.SourceCapture
	var sourceType, captureMode, rightsState, metadataJSON, capturedAt, createdAt string
	var retainUntil sql.NullString
	var legalHold int
	if err := row.Scan(
		&capture.ID, &capture.ProjectID, &capture.SourceKey, &sourceType, &capture.Location,
		&capture.FinalLocation, &captureMode, &capture.MIME, &capture.ObjectKey, &capture.SHA256,
		&capture.Size, &capture.HTTPStatus, &capture.ExtractorVersion, &rightsState,
		&legalHold, &retainUntil, &metadataJSON, &capturedAt, &createdAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return discovery.SourceCapture{}, discovery.ErrNotFound
		}
		return discovery.SourceCapture{}, err
	}
	capture.SourceType = discovery.SourceType(sourceType)
	capture.CaptureMode = discovery.CaptureMode(captureMode)
	capture.RightsState = discovery.RightsState(rightsState)
	capture.LegalHold = legalHold != 0
	if retainUntil.Valid {
		parsed, err := storedTime(retainUntil.String)
		if err != nil {
			return discovery.SourceCapture{}, err
		}
		capture.RetainUntil = &parsed
	}
	if err := json.Unmarshal([]byte(metadataJSON), &capture.Metadata); err != nil {
		return discovery.SourceCapture{}, fmt.Errorf("discoverystore: decode capture metadata: %w", err)
	}
	var err error
	if capture.CapturedAt, err = storedTime(capturedAt); err != nil {
		return discovery.SourceCapture{}, err
	}
	if capture.CreatedAt, err = storedTime(createdAt); err != nil {
		return discovery.SourceCapture{}, err
	}
	normalized, err := discovery.NormalizeSourceCapture(capture)
	if err != nil {
		return discovery.SourceCapture{}, fmt.Errorf("discoverystore: stored capture %q is invalid: %w", capture.ID, err)
	}
	return normalized, nil
}

func scanAsset(row rowScanner) (discovery.SourceAsset, error) {
	var asset discovery.SourceAsset
	var rightsState, capturedAt, createdAt string
	if err := row.Scan(
		&asset.ID, &asset.ProjectID, &asset.SourceKey, &asset.CaptureID, &asset.Location,
		&asset.AssetKind, &asset.MIME, &asset.ObjectKey, &asset.SHA256, &asset.Size,
		&asset.ExtractorVersion, &rightsState, &capturedAt, &createdAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return discovery.SourceAsset{}, discovery.ErrNotFound
		}
		return discovery.SourceAsset{}, err
	}
	asset.RightsState = discovery.RightsState(rightsState)
	var err error
	if asset.CapturedAt, err = storedTime(capturedAt); err != nil {
		return discovery.SourceAsset{}, err
	}
	if asset.CreatedAt, err = storedTime(createdAt); err != nil {
		return discovery.SourceAsset{}, err
	}
	normalized, err := discovery.NormalizeSourceAsset(asset)
	if err != nil {
		return discovery.SourceAsset{}, fmt.Errorf("discoverystore: stored asset %q is invalid: %w", asset.ID, err)
	}
	return normalized, nil
}

func scanEdge(row rowScanner) (discovery.CrawlEdge, error) {
	var edge discovery.CrawlEdge
	var createdAt string
	if err := row.Scan(
		&edge.ID, &edge.ProjectID, &edge.SourceKey, &edge.FromLocation, &edge.ToLocation,
		&edge.Relation, &edge.Status, &edge.SkipReason, &edge.Depth, &createdAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return discovery.CrawlEdge{}, discovery.ErrNotFound
		}
		return discovery.CrawlEdge{}, err
	}
	var err error
	if edge.CreatedAt, err = storedTime(createdAt); err != nil {
		return discovery.CrawlEdge{}, err
	}
	normalized, err := discovery.NormalizeCrawlEdge(edge)
	if err != nil {
		return discovery.CrawlEdge{}, fmt.Errorf("discoverystore: stored crawl edge %q is invalid: %w", edge.ID, err)
	}
	return normalized, nil
}

func scanFinding(row rowScanner) (discovery.EvidenceFinding, error) {
	var finding discovery.EvidenceFinding
	var anchorJSON, detailsJSON, rightsState, createdAt string
	if err := row.Scan(
		&finding.ID, &finding.ProjectID, &finding.SourceKey, &finding.CaptureID, &finding.Kind,
		&finding.Statement, &anchorJSON, &detailsJSON, &finding.ExtractorVersion, &rightsState,
		&createdAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return discovery.EvidenceFinding{}, discovery.ErrNotFound
		}
		return discovery.EvidenceFinding{}, err
	}
	if err := json.Unmarshal([]byte(anchorJSON), &finding.Anchor); err != nil {
		return discovery.EvidenceFinding{}, fmt.Errorf("discoverystore: decode finding anchor: %w", err)
	}
	if strings.TrimSpace(detailsJSON) != "" {
		finding.Details = json.RawMessage(detailsJSON)
	}
	finding.RightsState = discovery.RightsState(rightsState)
	var err error
	if finding.CreatedAt, err = storedTime(createdAt); err != nil {
		return discovery.EvidenceFinding{}, err
	}
	normalized, err := discovery.NormalizeFinding(finding)
	if err != nil {
		return discovery.EvidenceFinding{}, fmt.Errorf("discoverystore: stored finding %q is invalid: %w", finding.ID, err)
	}
	return normalized, nil
}

func (s *Store) CreateCapture(ctx context.Context, capture discovery.SourceCapture) error {
	if ctx == nil {
		return fmt.Errorf("discoverystore: CreateCapture requires context")
	}
	normalized, err := discovery.NormalizeSourceCapture(capture)
	if err != nil {
		return err
	}
	capture = normalized
	var retainUntil any
	if capture.RetainUntil != nil {
		retainUntil = db.FormatTime(*capture.RetainUntil)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO sc_source_capture
		(id, project_id, source_key, source_type, location, final_location, capture_mode, mime,
		 object_key, sha256, size, http_status, extractor_version, rights_state, legal_hold,
		 retain_until, metadata_json, captured_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		capture.ID, capture.ProjectID, capture.SourceKey, string(capture.SourceType), capture.Location,
		capture.FinalLocation, string(capture.CaptureMode), capture.MIME, capture.ObjectKey,
		capture.SHA256, capture.Size, capture.HTTPStatus, capture.ExtractorVersion,
		string(capture.RightsState), boolToInt(capture.LegalHold), retainUntil,
		string(capture.Metadata), db.FormatTime(capture.CapturedAt), db.FormatTime(capture.CreatedAt))
	if err != nil {
		if isUniqueViolation(err) {
			return discovery.ErrConflict
		}
		return fmt.Errorf("discoverystore: create capture: %w", err)
	}
	return nil
}

func (s *Store) GetCapture(ctx context.Context, projectID, captureID string) (discovery.SourceCapture, error) {
	if ctx == nil {
		return discovery.SourceCapture{}, fmt.Errorf("discoverystore: GetCapture requires context")
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT `+captureColumns+`
		FROM sc_source_capture WHERE project_id = ? AND id = ?`,
		strings.TrimSpace(projectID), strings.TrimSpace(captureID))
	if err != nil {
		return discovery.SourceCapture{}, err
	}
	capture, err := scanCapture(row)
	if err != nil {
		return discovery.SourceCapture{}, fmt.Errorf("discoverystore: get capture: %w", err)
	}
	return capture, nil
}

func (s *Store) ListCaptures(ctx context.Context, projectID, sourceKey string) ([]discovery.SourceCapture, error) {
	if ctx == nil {
		return nil, fmt.Errorf("discoverystore: ListCaptures requires context")
	}
	query := `SELECT ` + captureColumns + ` FROM sc_source_capture WHERE project_id = ?`
	args := []any{strings.TrimSpace(projectID)}
	if strings.TrimSpace(sourceKey) != "" {
		query += ` AND source_key = ?`
		args = append(args, strings.TrimSpace(sourceKey))
	}
	query += ` ORDER BY captured_at DESC, id DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]discovery.SourceCapture, 0)
	for rows.Next() {
		capture, err := scanCapture(rows)
		if err != nil {
			return nil, fmt.Errorf("discoverystore: list captures: %w", err)
		}
		out = append(out, capture)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("discoverystore: list captures: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteCapture(ctx context.Context, projectID, captureID string) (discovery.SourceCapture, error) {
	if ctx == nil {
		return discovery.SourceCapture{}, fmt.Errorf("discoverystore: DeleteCapture requires context")
	}
	projectID = strings.TrimSpace(projectID)
	captureID = strings.TrimSpace(captureID)
	var deleted discovery.SourceCapture
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, `SELECT `+captureColumns+`
			FROM sc_source_capture WHERE project_id = ? AND id = ?`, projectID, captureID)
		capture, err := scanCapture(row)
		if err != nil {
			return err
		}
		var references int
		if err := tx.QueryRowContext(ctx, `SELECT
			(SELECT COUNT(*) FROM sc_source_asset WHERE project_id = ? AND capture_id = ?) +
			(SELECT COUNT(*) FROM sc_evidence_finding WHERE project_id = ? AND capture_id = ?)`,
			projectID, captureID, projectID, captureID).Scan(&references); err != nil {
			return err
		}
		if references > 0 {
			return discovery.ErrEvidenceReferenced
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM sc_source_capture WHERE project_id = ? AND id = ?`, projectID, captureID)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return discovery.ErrNotFound
		}
		deleted = capture
		return nil
	})
	if err != nil {
		return discovery.SourceCapture{}, err
	}
	return deleted, nil
}

func (s *Store) CountObjectReferences(ctx context.Context, projectID, objectKey string) (int, error) {
	if ctx == nil {
		return 0, fmt.Errorf("discoverystore: CountObjectReferences requires context")
	}
	var references int
	row, err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM sc_source_capture WHERE project_id = ? AND object_key = ?) +
		(SELECT COUNT(*) FROM sc_source_asset WHERE project_id = ? AND object_key = ?)`,
		strings.TrimSpace(projectID), strings.TrimSpace(objectKey),
		strings.TrimSpace(projectID), strings.TrimSpace(objectKey))
	if err != nil {
		return 0, fmt.Errorf("discoverystore: count object references: %w", err)
	}
	if err := row.Scan(&references); err != nil {
		return 0, fmt.Errorf("discoverystore: count object references: %w", err)
	}
	return references, nil
}

func (s *Store) CreateAsset(ctx context.Context, asset discovery.SourceAsset) error {
	if ctx == nil {
		return fmt.Errorf("discoverystore: CreateAsset requires context")
	}
	normalized, err := discovery.NormalizeSourceAsset(asset)
	if err != nil {
		return err
	}
	asset = normalized
	if err := s.requireCapture(ctx, asset.ProjectID, asset.CaptureID, asset.SourceKey); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO sc_source_asset
		(id, project_id, source_key, capture_id, location, asset_kind, mime, object_key, sha256,
		 size, extractor_version, rights_state, captured_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		asset.ID, asset.ProjectID, asset.SourceKey, asset.CaptureID, asset.Location, asset.AssetKind,
		asset.MIME, asset.ObjectKey, asset.SHA256, asset.Size, asset.ExtractorVersion,
		string(asset.RightsState), db.FormatTime(asset.CapturedAt), db.FormatTime(asset.CreatedAt))
	if err != nil {
		if isUniqueViolation(err) {
			return discovery.ErrConflict
		}
		return fmt.Errorf("discoverystore: create asset: %w", err)
	}
	return nil
}

func (s *Store) GetAsset(ctx context.Context, projectID, assetID string) (discovery.SourceAsset, error) {
	if ctx == nil {
		return discovery.SourceAsset{}, fmt.Errorf("discoverystore: GetAsset requires context")
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT `+assetColumns+`
		FROM sc_source_asset WHERE project_id = ? AND id = ?`,
		strings.TrimSpace(projectID), strings.TrimSpace(assetID))
	if err != nil {
		return discovery.SourceAsset{}, err
	}
	asset, err := scanAsset(row)
	if err != nil {
		return discovery.SourceAsset{}, fmt.Errorf("discoverystore: get asset: %w", err)
	}
	return asset, nil
}

func (s *Store) ListAssets(ctx context.Context, projectID, captureID string) ([]discovery.SourceAsset, error) {
	if ctx == nil {
		return nil, fmt.Errorf("discoverystore: ListAssets requires context")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+assetColumns+`
		FROM sc_source_asset WHERE project_id = ? AND capture_id = ? ORDER BY id ASC`,
		strings.TrimSpace(projectID), strings.TrimSpace(captureID))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]discovery.SourceAsset, 0)
	for rows.Next() {
		asset, err := scanAsset(rows)
		if err != nil {
			return nil, fmt.Errorf("discoverystore: list assets: %w", err)
		}
		out = append(out, asset)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("discoverystore: list assets: %w", err)
	}
	return out, nil
}

func (s *Store) CreateCrawlEdge(ctx context.Context, edge discovery.CrawlEdge) error {
	if ctx == nil {
		return fmt.Errorf("discoverystore: CreateCrawlEdge requires context")
	}
	normalized, err := discovery.NormalizeCrawlEdge(edge)
	if err != nil {
		return err
	}
	edge = normalized
	_, err = s.db.ExecContext(ctx, `INSERT INTO sc_crawl_edge
		(id, project_id, source_key, from_location, to_location, relation, status, skip_reason, depth, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		edge.ID, edge.ProjectID, edge.SourceKey, edge.FromLocation, edge.ToLocation, edge.Relation,
		edge.Status, edge.SkipReason, edge.Depth, db.FormatTime(edge.CreatedAt))
	if err != nil {
		if isUniqueViolation(err) {
			return discovery.ErrConflict
		}
		return fmt.Errorf("discoverystore: create crawl edge: %w", err)
	}
	return nil
}

func (s *Store) ListCrawlEdges(ctx context.Context, projectID, sourceKey string) ([]discovery.CrawlEdge, error) {
	if ctx == nil {
		return nil, fmt.Errorf("discoverystore: ListCrawlEdges requires context")
	}
	query := `SELECT ` + edgeColumns + ` FROM sc_crawl_edge WHERE project_id = ?`
	args := []any{strings.TrimSpace(projectID)}
	if strings.TrimSpace(sourceKey) != "" {
		query += ` AND source_key = ?`
		args = append(args, strings.TrimSpace(sourceKey))
	}
	query += ` ORDER BY created_at DESC, id DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]discovery.CrawlEdge, 0)
	for rows.Next() {
		edge, err := scanEdge(rows)
		if err != nil {
			return nil, fmt.Errorf("discoverystore: list crawl edges: %w", err)
		}
		out = append(out, edge)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("discoverystore: list crawl edges: %w", err)
	}
	return out, nil
}

func (s *Store) CreateFinding(ctx context.Context, finding discovery.EvidenceFinding) error {
	if ctx == nil {
		return fmt.Errorf("discoverystore: CreateFinding requires context")
	}
	normalized, err := discovery.NormalizeFinding(finding)
	if err != nil {
		return err
	}
	finding = normalized
	if err := s.requireCapture(ctx, finding.ProjectID, finding.CaptureID, finding.SourceKey); err != nil {
		return err
	}
	anchorJSON, err := json.Marshal(finding.Anchor)
	if err != nil {
		return fmt.Errorf("discoverystore: encode finding anchor: %w", err)
	}
	detailsJSON := ""
	if len(finding.Details) > 0 {
		detailsJSON = string(finding.Details)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO sc_evidence_finding
		(id, project_id, source_key, capture_id, kind, statement, anchor_json, details_json,
		 extractor_version, rights_state, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		finding.ID, finding.ProjectID, finding.SourceKey, finding.CaptureID, finding.Kind,
		finding.Statement, string(anchorJSON), detailsJSON, finding.ExtractorVersion,
		string(finding.RightsState), db.FormatTime(finding.CreatedAt))
	if err != nil {
		if isUniqueViolation(err) {
			return discovery.ErrConflict
		}
		return fmt.Errorf("discoverystore: create finding: %w", err)
	}
	return nil
}

func (s *Store) GetFinding(ctx context.Context, projectID, findingID string) (discovery.EvidenceFinding, error) {
	if ctx == nil {
		return discovery.EvidenceFinding{}, fmt.Errorf("discoverystore: GetFinding requires context")
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT `+findingColumns+`
		FROM sc_evidence_finding WHERE project_id = ? AND id = ?`,
		strings.TrimSpace(projectID), strings.TrimSpace(findingID))
	if err != nil {
		return discovery.EvidenceFinding{}, err
	}
	finding, err := scanFinding(row)
	if err != nil {
		return discovery.EvidenceFinding{}, fmt.Errorf("discoverystore: get finding: %w", err)
	}
	return finding, nil
}

func (s *Store) ListFindings(ctx context.Context, projectID, captureID string) ([]discovery.EvidenceFinding, error) {
	if ctx == nil {
		return nil, fmt.Errorf("discoverystore: ListFindings requires context")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+findingColumns+`
		FROM sc_evidence_finding WHERE project_id = ? AND capture_id = ? ORDER BY created_at ASC, id ASC`,
		strings.TrimSpace(projectID), strings.TrimSpace(captureID))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]discovery.EvidenceFinding, 0)
	for rows.Next() {
		finding, err := scanFinding(rows)
		if err != nil {
			return nil, fmt.Errorf("discoverystore: list findings: %w", err)
		}
		out = append(out, finding)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("discoverystore: list findings: %w", err)
	}
	return out, nil
}

func (s *Store) requireCapture(ctx context.Context, projectID, captureID, sourceKey string) error {
	var found int
	row, err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sc_source_capture
		WHERE project_id = ? AND id = ? AND source_key = ?`,
		strings.TrimSpace(projectID), strings.TrimSpace(captureID), strings.TrimSpace(sourceKey))
	if err != nil {
		return fmt.Errorf("discoverystore: verify capture: %w", err)
	}
	if err := row.Scan(&found); err != nil {
		return fmt.Errorf("discoverystore: verify capture: %w", err)
	}
	if found != 1 {
		return discovery.ErrNotFound
	}
	return nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
