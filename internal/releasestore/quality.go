package releasestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/quality/profile"
	"github.com/iotames/sitecreator/lib/quality/runner"
)

// SaveReport 按报告摘要幂等保存质量报告与发现项；同一摘要重复保存返回既有记录。
func (s *Store) SaveReport(ctx context.Context, report profile.Report) (profile.Report, error) {
	if err := ctx.Err(); err != nil {
		return profile.Report{}, err
	}
	if report.GeneratedAt.IsZero() {
		report.GeneratedAt = s.now().UTC()
	}
	digest := report.Digest()
	var stored profile.Report
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		existing, err := scanReport(tx.QueryRowContext(ctx, `SELECT report_json FROM sc_quality_report WHERE report_digest = ?`, digest))
		if err == nil {
			stored = existing
			return nil
		}
		if !errors.Is(err, profile.ErrReportNotFound) {
			return err
		}
		encoded, err := json.Marshal(report)
		if err != nil {
			return fmt.Errorf("releasestore: encode quality report: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO sc_quality_report (report_digest, project_key, profile_key, profile_version, profile_digest, policy, source_commit, input_digest, gate_passed, report_json, generated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			digest, report.ProjectKey, report.ProfileKey, report.ProfileVersion, report.ProfileDigest,
			string(report.Policy), report.SourceCommit, report.InputDigest, boolInt(report.Gate.Passed),
			string(encoded), db.FormatTime(report.GeneratedAt),
		); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, finding := range report.Findings {
			if finding.ID == "" || seen[finding.ID] {
				continue
			}
			seen[finding.ID] = true
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO sc_quality_finding (report_digest, finding_id, dimension, rule, severity, status, message, evaluator, evaluator_version, input_digest)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				digest, finding.ID, finding.Dimension, finding.Rule, string(finding.Severity), string(finding.Status),
				finding.Message, finding.Evaluator, finding.EvaluatorVersion, finding.InputDigest,
			); err != nil {
				return err
			}
		}
		stored = report
		return nil
	})
	if err != nil {
		return profile.Report{}, err
	}
	return stored, nil
}

// GetReport 读取指定摘要的质量报告。
func (s *Store) GetReport(ctx context.Context, digest string) (profile.Report, error) {
	if err := ctx.Err(); err != nil {
		return profile.Report{}, err
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT report_json FROM sc_quality_report WHERE report_digest = ?`, digest)
	if err != nil {
		return profile.Report{}, err
	}
	return scanReport(row)
}

// ListReports 按生成时间倒序列出报告；projectKey/sourceCommit 为空表示不过滤，limit<=0 取默认 50，上限 200。
func (s *Store) ListReports(ctx context.Context, projectKey, sourceCommit string, limit int) ([]profile.Report, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	query := `SELECT report_json FROM sc_quality_report WHERE 1 = 1`
	args := make([]any, 0, 3)
	if projectKey != "" {
		query += ` AND project_key = ?`
		args = append(args, projectKey)
	}
	if sourceCommit != "" {
		query += ` AND source_commit = ?`
		args = append(args, sourceCommit)
	}
	query += ` ORDER BY generated_at DESC, report_digest ASC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]profile.Report, 0)
	for rows.Next() {
		var encoded string
		if err := rows.Scan(&encoded); err != nil {
			return nil, err
		}
		report, err := decodeReport(encoded)
		if err != nil {
			return nil, err
		}
		out = append(out, report)
	}
	return out, rows.Err()
}

// ListFindings 按维度、规则与 ID 顺序返回报告发现项。
func (s *Store) ListFindings(ctx context.Context, reportDigest string) ([]profile.Finding, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT finding_id, dimension, rule, severity, status, message, evaluator, evaluator_version, input_digest
		 FROM sc_quality_finding WHERE report_digest = ? ORDER BY dimension ASC, rule ASC, finding_id ASC`, reportDigest)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]profile.Finding, 0)
	for rows.Next() {
		var (
			finding  profile.Finding
			severity string
			status   string
		)
		if err := rows.Scan(&finding.ID, &finding.Dimension, &finding.Rule, &severity, &status, &finding.Message,
			&finding.Evaluator, &finding.EvaluatorVersion, &finding.InputDigest); err != nil {
			return nil, err
		}
		finding.Severity = profile.Severity(severity)
		finding.Status = profile.Status(status)
		out = append(out, finding)
	}
	return out, rows.Err()
}

// SaveReview 追加只允许人类的审查事实，并回写报告的 gate_passed 与 report_json。
func (s *Store) SaveReview(ctx context.Context, report profile.Report, review profile.HumanReview) (profile.Report, error) {
	if err := ctx.Err(); err != nil {
		return profile.Report{}, err
	}
	digest := report.Digest()
	if review.ReportDigest != digest {
		return profile.Report{}, profile.ErrDigestMismatch
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		return profile.Report{}, fmt.Errorf("releasestore: encode quality report: %w", err)
	}
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO sc_quality_human_review (report_digest, reviewer, role, actor_kind, decision, comment, reviewed_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			digest, review.Reviewer, review.Role, review.ActorKind, review.Decision, review.Comment,
			db.FormatTime(review.ReviewedAt)); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx,
			`UPDATE sc_quality_report SET gate_passed = ?, report_json = ? WHERE report_digest = ?`,
			boolInt(report.Gate.Passed), string(encoded), digest)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return profile.ErrReportNotFound
		}
		return nil
	})
	if err != nil {
		return profile.Report{}, err
	}
	return report, nil
}

func scanReport(row *sql.Row) (profile.Report, error) {
	var encoded string
	if err := row.Scan(&encoded); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return profile.Report{}, profile.ErrReportNotFound
		}
		return profile.Report{}, err
	}
	return decodeReport(encoded)
}

func decodeReport(encoded string) (profile.Report, error) {
	var report profile.Report
	if err := json.Unmarshal([]byte(encoded), &report); err != nil {
		return profile.Report{}, fmt.Errorf("releasestore: decode quality report: %w", err)
	}
	return report, nil
}

var _ runner.Store = (*Store)(nil)
