package packsstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/iotames/easyadmin/infra/storage"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
	"github.com/iotames/sitecreator/lib/solutionpacks/upgrade"
)

var (
	// ErrCheckpointNotFound 表示升级备份检查点不存在或格式非法。
	ErrCheckpointNotFound = errors.New("packsstore: pack checkpoint not found")
	// ErrCheckpointMismatch 表示检查点内容与其内容寻址摘要不一致。
	ErrCheckpointMismatch = errors.New("packsstore: pack checkpoint digest mismatch")
)

type packSnapshot struct {
	PackKey     string                      `json:"pack_key"`
	FromVersion string                      `json:"from_version"`
	ToVersion   string                      `json:"to_version"`
	Activations []registry.ActivationRecord `json:"activations"`
}

// SnapshotMigrator 在升级前写入内容寻址的 Pack 激活快照，并在回滚时校验、恢复该快照。
// 当前基础实现不执行具体业务数据变换；具体 Solution Pack 可通过 DataMigrator 扩展真实迁移。
type SnapshotMigrator struct {
	store   *Store
	objects *storage.Local
}

// NewSnapshotMigrator 创建基于 EasyAdmin 内容寻址本地存储的升级快照迁移器。
func NewSnapshotMigrator(store *Store, local *storage.Local) (*SnapshotMigrator, error) {
	if store == nil {
		return nil, errors.New("packsstore: snapshot migrator requires a store")
	}
	if local == nil {
		return nil, errors.New("packsstore: snapshot migrator requires EasyAdmin storage")
	}
	return &SnapshotMigrator{store: store, objects: local}, nil
}

// Backup 保存升级前激活计划快照并返回带内容寻址摘要的检查点。
func (m *SnapshotMigrator) Backup(ctx context.Context, packKey, fromVersion, toVersion string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	activations, err := m.store.ListActivations(ctx)
	if err != nil {
		return "", fmt.Errorf("packsstore: snapshot activations: %w", err)
	}
	raw, err := json.Marshal(packSnapshot{PackKey: packKey, FromVersion: fromVersion, ToVersion: toVersion, Activations: activations})
	if err != nil {
		return "", fmt.Errorf("packsstore: encode pack snapshot: %w", err)
	}
	_, sum, _, err := m.objects.Put(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("packsstore: store pack snapshot: %w", err)
	}
	return "pack-checkpoint:" + sum, nil
}

// Migrate 校验显式迁移声明；业务数据迁移由具体 Solution Pack 的 DataMigrator 扩展实现。
func (m *SnapshotMigrator) Migrate(ctx context.Context, migration upgrade.Migration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return migration.Validate()
}

// Restore 校验检查点摘要并恢复升级前的激活计划快照。
func (m *SnapshotMigrator) Restore(ctx context.Context, checkpoint string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	digest := strings.TrimPrefix(strings.TrimSpace(checkpoint), "pack-checkpoint:")
	if len(digest) != 64 {
		return fmt.Errorf("%w: %s", ErrCheckpointNotFound, checkpoint)
	}
	reader, err := m.objects.Open(digest[:2] + "/" + digest)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrCheckpointNotFound, checkpoint)
	}
	defer func() { _ = reader.Close() }()
	raw, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != digest {
		return fmt.Errorf("%w: %s", ErrCheckpointMismatch, checkpoint)
	}
	var snapshot packSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return fmt.Errorf("packsstore: decode pack snapshot: %w", err)
	}
	return m.store.RestoreActivations(ctx, snapshot.Activations)
}

var _ upgrade.DataMigrator = (*SnapshotMigrator)(nil)
