package packsstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/solutionpacks/manifest"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
)

// SavePack 保存不可变 Pack 版本；同一 key+version 内容一致幂等，内容不一致冲突拒绝。
func (s *Store) SavePack(ctx context.Context, m manifest.Manifest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.Validate(); err != nil {
		return err
	}
	digest := m.Digest()
	encoded, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("packsstore: encode pack manifest: %w", err)
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var existing string
		err := tx.QueryRowContext(ctx, `SELECT digest FROM sc_pack_version WHERE pack_key = ? AND version = ?`, m.Key, m.Version).Scan(&existing)
		if err == nil {
			if existing != digest {
				return fmt.Errorf("%w: %s@%s", registry.ErrPackConflict, m.Key, m.Version)
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO sc_pack_version (pack_key, version, digest, kind, license, manifest_json, registered_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			m.Key, m.Version, digest, string(m.Kind), m.License, string(encoded), db.FormatTime(s.now().UTC()))
		return err
	})
}

// ListPacks 按登记顺序恢复全部不可变 Pack 版本。
func (s *Store) ListPacks(ctx context.Context) ([]manifest.Manifest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT manifest_json FROM sc_pack_version ORDER BY registered_at ASC, pack_key ASC, version ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]manifest.Manifest, 0)
	for rows.Next() {
		var encoded string
		if err := rows.Scan(&encoded); err != nil {
			return nil, err
		}
		var item manifest.Manifest
		if err := json.Unmarshal([]byte(encoded), &item); err != nil {
			return nil, fmt.Errorf("packsstore: decode pack manifest: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// SaveActivation 保存解析后的激活计划；同一摘要在内容一致时幂等复用。
func (s *Store) SaveActivation(ctx context.Context, record registry.ActivationRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if record.Plan.Digest == "" || record.Plan.RootKey == "" {
		return errors.New("packsstore: activation plan digest and root key are required")
	}
	packsJSON, err := json.Marshal(record.Plan.Packs)
	if err != nil {
		return fmt.Errorf("packsstore: encode activation packs: %w", err)
	}
	hostJSON, err := json.Marshal(record.Host)
	if err != nil {
		return fmt.Errorf("packsstore: encode activation host: %w", err)
	}
	createdAt := record.CreatedAt
	if createdAt.IsZero() {
		createdAt = s.now().UTC()
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var existingRoot, existingPacks string
		err := tx.QueryRowContext(ctx,
			`SELECT root_key, packs_json FROM sc_pack_activation WHERE plan_digest = ?`, record.Plan.Digest).
			Scan(&existingRoot, &existingPacks)
		if err == nil {
			if existingRoot != record.Plan.RootKey || existingPacks != string(packsJSON) {
				return fmt.Errorf("%w: %s", registry.ErrActivationConflict, record.Plan.Digest)
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return insertActivation(ctx, tx, record, string(packsJSON), string(hostJSON), createdAt)
	})
}

func insertActivation(ctx context.Context, tx *sql.Tx, record registry.ActivationRecord, packsJSON, hostJSON string, createdAt time.Time) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO sc_pack_activation (plan_digest, root_key, packs_json, host_json, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		record.Plan.Digest, record.Plan.RootKey, packsJSON, hostJSON, db.FormatTime(createdAt))
	return err
}

// GetActivation 查询单个激活计划。
func (s *Store) GetActivation(ctx context.Context, digest string) (registry.ActivationRecord, error) {
	if err := ctx.Err(); err != nil {
		return registry.ActivationRecord{}, err
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT root_key, packs_json, host_json, created_at FROM sc_pack_activation WHERE plan_digest = ?`, digest)
	if err != nil {
		return registry.ActivationRecord{}, err
	}
	var (
		rootKey, packsJSON, hostJSON, createdAt string
	)
	if err := row.Scan(&rootKey, &packsJSON, &hostJSON, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return registry.ActivationRecord{}, fmt.Errorf("%w: %s", registry.ErrActivationNotFound, digest)
		}
		return registry.ActivationRecord{}, err
	}
	return decodeActivation(digest, rootKey, packsJSON, hostJSON, createdAt)
}

// ListActivations 按创建顺序恢复全部激活计划。
func (s *Store) ListActivations(ctx context.Context) ([]registry.ActivationRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT plan_digest, root_key, packs_json, host_json, created_at FROM sc_pack_activation ORDER BY created_at ASC, plan_digest ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]registry.ActivationRecord, 0)
	for rows.Next() {
		var digest, rootKey, packsJSON, hostJSON, createdAt string
		if err := rows.Scan(&digest, &rootKey, &packsJSON, &hostJSON, &createdAt); err != nil {
			return nil, err
		}
		record, err := decodeActivation(digest, rootKey, packsJSON, hostJSON, createdAt)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

func decodeActivation(digest, rootKey, packsJSON, hostJSON, createdAt string) (registry.ActivationRecord, error) {
	var packs []registry.ResolvedPack
	if err := json.Unmarshal([]byte(packsJSON), &packs); err != nil {
		return registry.ActivationRecord{}, fmt.Errorf("packsstore: decode activation packs: %w", err)
	}
	var host manifest.HostRequirements
	if err := json.Unmarshal([]byte(hostJSON), &host); err != nil {
		return registry.ActivationRecord{}, fmt.Errorf("packsstore: decode activation host: %w", err)
	}
	at, _ := db.ParseTime(createdAt)
	return registry.ActivationRecord{
		Plan: registry.ActivationPlan{RootKey: rootKey, Packs: packs, Digest: digest},
		Host: host, CreatedAt: at,
	}, nil
}

// RestoreActivations 用升级前快照恢复激活计划；Pack 版本不可变保留，不在此删除。
func (s *Store) RestoreActivations(ctx context.Context, records []registry.ActivationRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sc_pack_activation`); err != nil {
			return err
		}
		for _, record := range records {
			if record.Plan.Digest == "" || record.Plan.RootKey == "" {
				continue
			}
			packsJSON, err := json.Marshal(record.Plan.Packs)
			if err != nil {
				return err
			}
			hostJSON, err := json.Marshal(record.Host)
			if err != nil {
				return err
			}
			createdAt := record.CreatedAt
			if createdAt.IsZero() {
				createdAt = s.now().UTC()
			}
			if err := insertActivation(ctx, tx, record, string(packsJSON), string(hostJSON), createdAt); err != nil {
				return err
			}
		}
		return nil
	})
}

var _ registry.Repository = (*Store)(nil)
