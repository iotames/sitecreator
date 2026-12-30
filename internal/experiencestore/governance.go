package experiencestore

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/experience"
)

// NextGovernanceSequence 返回下一个治理记录序号。
func (s *Store) NextGovernanceSequence(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sc_blueprint_governance`)
	if err != nil {
		return 0, err
	}
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count + 1, nil
}

// AppendGovernance 追加一条只读治理记录。
func (s *Store) AppendGovernance(ctx context.Context, record experience.GovernanceRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rolesJSON, err := json.Marshal(record.Actor.Roles)
	if err != nil {
		return fmt.Errorf("experiencestore: encode actor roles: %w", err)
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sc_blueprint_governance (record_id, project_key, experience_key, version, digest, decision, actor_id, actor_kind, actor_roles_json, reason, policy_version, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		record.ID, record.ProjectKey, record.ExperienceKey, record.Version, record.Digest, string(record.Decision),
		record.Actor.ID, record.Actor.Kind, string(rolesJSON), record.Reason, record.PolicyVersion,
		db.FormatTime(record.CreatedAt))
	return err
}

// ListGovernance 按发生顺序返回治理历史。
func (s *Store) ListGovernance(ctx context.Context, projectKey, experienceKey string) ([]experience.GovernanceRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT record_id, project_key, experience_key, version, digest, decision, actor_id, actor_kind, actor_roles_json, reason, policy_version, created_at
		 FROM sc_blueprint_governance WHERE project_key = ? AND experience_key = ? ORDER BY id ASC`,
		projectKey, experienceKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]experience.GovernanceRecord, 0)
	for rows.Next() {
		var (
			record    experience.GovernanceRecord
			decision  string
			rolesJSON string
			createdAt string
		)
		if err := rows.Scan(
			&record.ID, &record.ProjectKey, &record.ExperienceKey, &record.Version, &record.Digest,
			&decision, &record.Actor.ID, &record.Actor.Kind, &rolesJSON, &record.Reason,
			&record.PolicyVersion, &createdAt,
		); err != nil {
			return nil, err
		}
		record.Decision = experience.ReviewDecision(decision)
		if rolesJSON != "" {
			if err := json.Unmarshal([]byte(rolesJSON), &record.Actor.Roles); err != nil {
				return nil, fmt.Errorf("experiencestore: decode actor roles: %w", err)
			}
		}
		if parsed, err := db.ParseTime(createdAt); err == nil {
			record.CreatedAt = parsed
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

var _ experience.GovernanceStore = (*Store)(nil)
