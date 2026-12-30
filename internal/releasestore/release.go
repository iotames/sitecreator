package releasestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/delivery/release"
)

// SaveManifest 持久化不可变 Manifest 与其 Artifact 清单；同一 Release Digest 幂等。
func (s *Store) SaveManifest(ctx context.Context, manifest release.Manifest, at time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	digest := manifest.Digest()
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return fmt.Errorf("releasestore: encode release manifest: %w", err)
	}
	if at.IsZero() {
		at = s.now().UTC()
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var existing string
		err := tx.QueryRowContext(ctx, `SELECT release_digest FROM sc_release WHERE release_digest = ?`, digest).Scan(&existing)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO sc_release (release_digest, schema_version, source_commit, pack_set_digest, runtime_version, content_digest, config_digest, quality_report_digest, manifest_json, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			digest, manifest.SchemaVersion, manifest.SourceCommit, manifest.PackSetDigest, manifest.RuntimeVersion,
			manifest.ContentDigest, manifest.ConfigDigest, manifest.QualityReportDigest, string(encoded),
			db.FormatTime(at),
		); err != nil {
			return err
		}
		for _, artifact := range manifest.Artifacts {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO sc_release_artifact (release_digest, path, digest, size) VALUES (?, ?, ?, ?)`,
				digest, artifact.Path, artifact.Digest, artifact.Size); err != nil {
				return err
			}
		}
		return nil
	})
}

// LoadManifests 按登记顺序恢复全部 Manifest。
func (s *Store) LoadManifests(ctx context.Context) ([]release.Manifest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT manifest_json FROM sc_release ORDER BY created_at ASC, release_digest ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]release.Manifest, 0)
	for rows.Next() {
		var encoded string
		if err := rows.Scan(&encoded); err != nil {
			return nil, err
		}
		var manifest release.Manifest
		if err := json.Unmarshal([]byte(encoded), &manifest); err != nil {
			return nil, fmt.Errorf("releasestore: decode release manifest: %w", err)
		}
		out = append(out, manifest)
	}
	return out, rows.Err()
}

// SaveApproval 保存（覆盖）指定 Release 在环境上的人工审批。
func (s *Store) SaveApproval(ctx context.Context, approval release.Approval) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_release_approval (release_digest, environment, approver, role, actor_kind, policy, quality_report_digest, approved_at, approval_digest)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(release_digest, environment) DO UPDATE SET
		   approver = excluded.approver, role = excluded.role, actor_kind = excluded.actor_kind,
		   policy = excluded.policy, quality_report_digest = excluded.quality_report_digest,
		   approved_at = excluded.approved_at, approval_digest = excluded.approval_digest`,
		approval.ReleaseDigest, approval.Environment, approval.Approver, approval.Role, approval.ActorKind,
		approval.Policy, approval.QualityReportDigest, db.FormatTime(approval.ApprovedAt), approval.Digest())
	return err
}

// LoadApprovals 按环境恢复全部人工审批。
func (s *Store) LoadApprovals(ctx context.Context) ([]release.Approval, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT release_digest, environment, approver, role, actor_kind, policy, quality_report_digest, approved_at
		 FROM sc_release_approval ORDER BY release_digest ASC, environment ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]release.Approval, 0)
	for rows.Next() {
		var (
			approval   release.Approval
			approvedAt string
		)
		if err := rows.Scan(&approval.ReleaseDigest, &approval.Environment, &approval.Approver, &approval.Role,
			&approval.ActorKind, &approval.Policy, &approval.QualityReportDigest, &approvedAt); err != nil {
			return nil, err
		}
		if parsed, err := db.ParseTime(approvedAt); err == nil {
			approval.ApprovedAt = parsed
		}
		out = append(out, approval)
	}
	return out, rows.Err()
}

// AppendReleaseEvent 追加只追加的 Release 审计事件。
func (s *Store) AppendReleaseEvent(ctx context.Context, event release.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_release_event (release_digest, environment, event_type, actor, role, detail, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		event.ReleaseDigest, event.Environment, event.Type, event.Actor, event.Role, event.Detail,
		db.FormatTime(event.At))
	return err
}

// LoadEvents 按发生顺序恢复全部 Release 审计事件。
func (s *Store) LoadEvents(ctx context.Context) ([]release.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT release_digest, environment, event_type, actor, role, detail, created_at FROM sc_release_event ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]release.Event, 0)
	for rows.Next() {
		var (
			event     release.Event
			createdAt string
		)
		if err := rows.Scan(&event.ReleaseDigest, &event.Environment, &event.Type, &event.Actor, &event.Role,
			&event.Detail, &createdAt); err != nil {
			return nil, err
		}
		if parsed, err := db.ParseTime(createdAt); err == nil {
			event.At = parsed
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

var _ release.Store = (*Store)(nil)
