package contentstore

import (
	"context"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/content"
)

// AppendTransition 追加一条 Editorial 状态迁移记录（只追加，不修改历史）。
func (s *Store) AppendTransition(ctx context.Context, scope content.Scope, record content.TransitionRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	scheduledFor := ""
	if record.ScheduledFor != nil {
		scheduledFor = db.FormatTime(*record.ScheduledFor)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_content_transition (project_key, experience_key, entry_key, from_state, to_state, actor, role, reason, scheduled_for, at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		scope.ProjectKey, scope.ExperienceKey, record.EntryKey, string(record.From), string(record.To),
		record.Actor, string(record.Role), record.Reason, scheduledFor, db.FormatTime(record.At),
	)
	return err
}

// ListTransitions 按发生顺序返回 Entry 的迁移历史。
func (s *Store) ListTransitions(ctx context.Context, scope content.Scope, entryKey string) ([]content.TransitionRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT entry_key, from_state, to_state, actor, role, reason, scheduled_for, at
		 FROM sc_content_transition WHERE project_key = ? AND experience_key = ? AND entry_key = ? ORDER BY id`,
		scope.ProjectKey, scope.ExperienceKey, entryKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]content.TransitionRecord, 0)
	for rows.Next() {
		var (
			record                            content.TransitionRecord
			from, to, role, reason, scheduled string
			at                                string
		)
		if err := rows.Scan(&record.EntryKey, &from, &to, &record.Actor, &role, &reason, &scheduled, &at); err != nil {
			return nil, err
		}
		record.From = content.WorkflowState(from)
		record.To = content.WorkflowState(to)
		record.Role = content.Role(role)
		record.Reason = reason
		if scheduled != "" {
			if parsed, err := db.ParseTime(scheduled); err == nil {
				record.ScheduledFor = &parsed
			}
		}
		if parsed, err := db.ParseTime(at); err == nil {
			record.At = parsed
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

var _ content.TransitionStore = (*Store)(nil)
