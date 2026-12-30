package experiencestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/experience"
)

const blueprintColumns = `project_key, experience_key, version, digest, status, blueprint_json, created_at, created_by, from_version, note`

// CreateCandidate 校验 Schema 与业务完整性后追加新的不可变候选版本。
func (s *Store) CreateCandidate(ctx context.Context, input experience.CandidateInput) (experience.BlueprintVersion, error) {
	if err := ctx.Err(); err != nil {
		return experience.BlueprintVersion{}, err
	}
	if err := input.Blueprint.ValidateSchema(); err != nil {
		return experience.BlueprintVersion{}, err
	}
	if err := input.Blueprint.Validate(s.catalog); err != nil {
		return experience.BlueprintVersion{}, err
	}
	digest, err := input.Blueprint.Digest()
	if err != nil {
		return experience.BlueprintVersion{}, err
	}
	encoded, err := json.Marshal(input.Blueprint)
	if err != nil {
		return experience.BlueprintVersion{}, fmt.Errorf("experiencestore: encode blueprint: %w", err)
	}
	var created experience.BlueprintVersion
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(version), 0) FROM sc_blueprint_version WHERE project_key = ? AND experience_key = ?`,
			input.Blueprint.ProjectKey, input.Blueprint.ExperienceKey)
		var maxVersion int
		if err := row.Scan(&maxVersion); err != nil {
			return err
		}
		if maxVersion > 0 {
			latestRow := tx.QueryRowContext(ctx,
				`SELECT digest FROM sc_blueprint_version WHERE project_key = ? AND experience_key = ? ORDER BY version DESC LIMIT 1`,
				input.Blueprint.ProjectKey, input.Blueprint.ExperienceKey)
			var latestDigest string
			if err := latestRow.Scan(&latestDigest); err != nil {
				return err
			}
			if latestDigest == digest {
				return fmt.Errorf("%w: %s/%s", experience.ErrBlueprintDuplicate, input.Blueprint.ProjectKey, input.Blueprint.ExperienceKey)
			}
		}
		created = experience.BlueprintVersion{
			ProjectKey:    input.Blueprint.ProjectKey,
			ExperienceKey: input.Blueprint.ExperienceKey,
			Version:       maxVersion + 1,
			Digest:        digest,
			Status:        experience.VersionCandidate,
			Blueprint:     input.Blueprint,
			CreatedAt:     s.now().UTC(),
			CreatedBy:     input.CreatedBy,
			FromVersion:   input.FromVersion,
			Note:          input.Note,
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO sc_blueprint_version (`+blueprintColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			created.ProjectKey, created.ExperienceKey, created.Version, created.Digest, string(created.Status),
			string(encoded), db.FormatTime(created.CreatedAt), created.CreatedBy, created.FromVersion, created.Note)
		return err
	})
	if err != nil {
		return experience.BlueprintVersion{}, err
	}
	return created, nil
}

// Get 返回指定版本。
func (s *Store) Get(ctx context.Context, projectKey, experienceKey string, version int) (experience.BlueprintVersion, error) {
	if err := ctx.Err(); err != nil {
		return experience.BlueprintVersion{}, err
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT `+blueprintColumns+` FROM sc_blueprint_version WHERE project_key = ? AND experience_key = ? AND version = ?`,
		projectKey, experienceKey, version)
	if err != nil {
		return experience.BlueprintVersion{}, err
	}
	item, err := scanBlueprintVersion(row)
	if err != nil {
		return experience.BlueprintVersion{}, fmt.Errorf("%w: %s/%s v%d", err, projectKey, experienceKey, version)
	}
	return item, nil
}

// Latest 返回最新候选版本。
func (s *Store) Latest(ctx context.Context, projectKey, experienceKey string) (experience.BlueprintVersion, error) {
	if err := ctx.Err(); err != nil {
		return experience.BlueprintVersion{}, err
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT `+blueprintColumns+` FROM sc_blueprint_version WHERE project_key = ? AND experience_key = ? ORDER BY version DESC LIMIT 1`,
		projectKey, experienceKey)
	if err != nil {
		return experience.BlueprintVersion{}, err
	}
	item, err := scanBlueprintVersion(row)
	if err != nil {
		return experience.BlueprintVersion{}, fmt.Errorf("%w: %s/%s", err, projectKey, experienceKey)
	}
	return item, nil
}

// List 按版本号升序返回所有版本。
func (s *Store) List(ctx context.Context, projectKey, experienceKey string) ([]experience.BlueprintVersion, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+blueprintColumns+` FROM sc_blueprint_version WHERE project_key = ? AND experience_key = ? ORDER BY version ASC`,
		projectKey, experienceKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]experience.BlueprintVersion, 0)
	for rows.Next() {
		item, err := scanBlueprintVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBlueprintVersion(row rowScanner) (experience.BlueprintVersion, error) {
	var (
		item          experience.BlueprintVersion
		status        string
		blueprintJSON string
		createdAt     string
	)
	if err := row.Scan(
		&item.ProjectKey, &item.ExperienceKey, &item.Version, &item.Digest, &status,
		&blueprintJSON, &createdAt, &item.CreatedBy, &item.FromVersion, &item.Note,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return experience.BlueprintVersion{}, experience.ErrBlueprintNotFound
		}
		return experience.BlueprintVersion{}, err
	}
	item.Status = experience.VersionStatus(status)
	if err := json.Unmarshal([]byte(blueprintJSON), &item.Blueprint); err != nil {
		return experience.BlueprintVersion{}, fmt.Errorf("experiencestore: decode blueprint: %w", err)
	}
	if parsed, err := db.ParseTime(createdAt); err == nil {
		item.CreatedAt = parsed
	}
	return item, nil
}

var _ experience.BlueprintRepository = (*Store)(nil)
