package packsstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/solutionpacks/upgrade"
)

// SaveApplied 原子保存升级记录与对应只追加事件；失败/应用/回滚状态均可持久化。
func (s *Store) SaveApplied(ctx context.Context, applied upgrade.Applied, event upgrade.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch applied.Status {
	case "applied", "rolled_back", "failed":
	default:
		return fmt.Errorf("packsstore: invalid upgrade status %q", applied.Status)
	}
	if applied.Plan.Digest == "" {
		return fmt.Errorf("packsstore: upgrade plan digest is required")
	}
	if event.Type == "" {
		return fmt.Errorf("packsstore: upgrade event type is required")
	}
	planJSON, err := json.Marshal(applied.Plan)
	if err != nil {
		return fmt.Errorf("packsstore: encode upgrade plan: %w", err)
	}
	appliedAt := applied.AppliedAt
	if appliedAt.IsZero() {
		appliedAt = s.now().UTC()
	}
	rolledBackAt := ""
	if applied.RolledBackAt != nil && !applied.RolledBackAt.IsZero() {
		rolledBackAt = db.FormatTime(*applied.RolledBackAt)
	}
	if event.PlanDigest == "" {
		event.PlanDigest = applied.Plan.Digest
	}
	if event.PackKey == "" {
		event.PackKey = applied.Plan.PackKey
	}
	if event.At.IsZero() {
		event.At = appliedAt
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO sc_pack_upgrade
			   (plan_digest, pack_key, from_version, to_version, plan_json, backup_required, reversible, checkpoint, status, approver, applied_at, rolled_back_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(plan_digest) DO UPDATE SET
			   checkpoint = excluded.checkpoint, status = excluded.status, approver = excluded.approver,
			   applied_at = excluded.applied_at, rolled_back_at = excluded.rolled_back_at`,
			applied.Plan.Digest, applied.Plan.PackKey, applied.Plan.FromVersion, applied.Plan.ToVersion,
			string(planJSON), boolInt(applied.Plan.BackupRequired), boolInt(applied.Plan.Preview.Reversible),
			applied.Checkpoint, applied.Status, applied.Approval.Approver, db.FormatTime(appliedAt), rolledBackAt,
		); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO sc_pack_event (event_type, pack_key, plan_digest, actor, role, detail, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			event.Type, event.PackKey, event.PlanDigest, event.Actor, event.Role, event.Detail, db.FormatTime(event.At))
		return err
	})
}

// ListApplied 按执行时间恢复正常升级记录并重建 Approval 事实。
func (s *Store) ListApplied(ctx context.Context) ([]upgrade.Applied, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT plan_json, checkpoint, status, approver, applied_at, rolled_back_at
		 FROM sc_pack_upgrade ORDER BY applied_at ASC, plan_digest ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]upgrade.Applied, 0)
	for rows.Next() {
		var (
			planJSON, checkpoint, status, approver, appliedAt, rolledBackAt string
		)
		if err := rows.Scan(&planJSON, &checkpoint, &status, &approver, &appliedAt, &rolledBackAt); err != nil {
			return nil, err
		}
		var plan upgrade.Plan
		if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
			return nil, fmt.Errorf("packsstore: decode upgrade plan: %w", err)
		}
		appliedTime, _ := db.ParseTime(appliedAt)
		item := upgrade.Applied{
			Plan: plan,
			Approval: upgrade.Approval{
				PlanDigest: plan.Digest, Approver: approver, Role: upgrade.RolePackApprover,
				ActorKind: upgrade.ActorHuman, ApprovedAt: appliedTime,
			},
			Checkpoint: checkpoint, Status: status, AppliedAt: appliedTime,
		}
		if rolledBackAt != "" {
			parsed, err := db.ParseTime(rolledBackAt)
			if err != nil {
				return nil, fmt.Errorf("packsstore: parse rolled_back_at: %w", err)
			}
			item.RolledBackAt = &parsed
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListEvents 恢复只追加升级事件；从升级记录补齐版本与计划绑定信息。
func (s *Store) ListEvents(ctx context.Context) ([]upgrade.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT e.event_type, e.pack_key, COALESCE(u.from_version, ''), COALESCE(u.to_version, ''),
		        e.plan_digest, e.actor, e.role, e.detail, e.created_at
		 FROM sc_pack_event e
		 LEFT JOIN sc_pack_upgrade u ON e.plan_digest = u.plan_digest
		 ORDER BY e.id ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]upgrade.Event, 0)
	for rows.Next() {
		var (
			event     upgrade.Event
			createdAt string
		)
		if err := rows.Scan(&event.Type, &event.PackKey, &event.FromVersion, &event.ToVersion,
			&event.PlanDigest, &event.Actor, &event.Role, &event.Detail, &createdAt); err != nil {
			return nil, err
		}
		if parsed, err := db.ParseTime(createdAt); err == nil {
			event.At = parsed
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

var _ upgrade.Store = (*Store)(nil)
