package releasestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/delivery/deploy"
	"github.com/iotames/sitecreator/lib/delivery/release"
)

// ErrBundleNotFound 表示指定 Release 尚未保存不可变 Bundle 映射。
var ErrBundleNotFound = errors.New("releasestore: release bundle not found")

// AppendDeployment 追加一次部署或回滚事实。
func (s *Store) AppendDeployment(ctx context.Context, deployment deploy.Deployment) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_deployment (deployment_id, environment, action, from_release_digest, to_release_digest, bundle_digest, actor, role, status, health_detail, started_at, finished_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		deployment.ID, deployment.Environment, deployment.Action, deployment.FromReleaseDigest,
		deployment.ToReleaseDigest, deployment.BundleDigest, deployment.Actor, deployment.Role,
		deployment.Status, deployment.HealthDetail, db.FormatTime(deployment.StartedAt), db.FormatTime(deployment.FinishedAt))
	return err
}

// AppendDeploymentEvent 追加只追加的部署审计事件。
func (s *Store) AppendDeploymentEvent(ctx context.Context, event deploy.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_deployment_event (deployment_id, environment, event_type, release_digest, detail, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		event.DeploymentID, event.Environment, event.Type, event.ReleaseDigest, event.Detail,
		db.FormatTime(event.At))
	return err
}

// ListDeployments 按发生顺序返回环境部署记录；environment 为空表示全部环境。
func (s *Store) ListDeployments(ctx context.Context, environment string) ([]deploy.Deployment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT deployment_id, environment, action, from_release_digest, to_release_digest, bundle_digest, actor, role, status, health_detail, started_at, finished_at FROM sc_deployment`
	args := make([]any, 0, 1)
	if environment != "" {
		query += ` WHERE environment = ?`
		args = append(args, environment)
	}
	query += ` ORDER BY started_at ASC, deployment_id ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]deploy.Deployment, 0)
	for rows.Next() {
		var (
			deployment            deploy.Deployment
			startedAt, finishedAt string
		)
		if err := rows.Scan(&deployment.ID, &deployment.Environment, &deployment.Action,
			&deployment.FromReleaseDigest, &deployment.ToReleaseDigest, &deployment.BundleDigest,
			&deployment.Actor, &deployment.Role, &deployment.Status, &deployment.HealthDetail,
			&startedAt, &finishedAt); err != nil {
			return nil, err
		}
		if parsed, err := db.ParseTime(startedAt); err == nil {
			deployment.StartedAt = parsed
		}
		if parsed, err := db.ParseTime(finishedAt); err == nil {
			deployment.FinishedAt = parsed
		}
		out = append(out, deployment)
	}
	return out, rows.Err()
}

// ListEvents 按发生顺序返回环境部署审计事件；environment 为空表示全部环境。
func (s *Store) ListEvents(ctx context.Context, environment string) ([]deploy.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT deployment_id, environment, event_type, release_digest, detail, created_at FROM sc_deployment_event`
	args := make([]any, 0, 1)
	if environment != "" {
		query += ` WHERE environment = ?`
		args = append(args, environment)
	}
	query += ` ORDER BY id ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]deploy.Event, 0)
	for rows.Next() {
		var (
			event     deploy.Event
			createdAt string
		)
		if err := rows.Scan(&event.DeploymentID, &event.Environment, &event.Type, &event.ReleaseDigest,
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

// SaveBundle 记录 Release 与其不可变 Bundle 摘要的映射。
func (s *Store) SaveBundle(ctx context.Context, releaseDigest, bundleDigest string, size int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_release_bundle (release_digest, bundle_digest, size, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(release_digest) DO UPDATE SET bundle_digest = excluded.bundle_digest, size = excluded.size, created_at = excluded.created_at`,
		releaseDigest, bundleDigest, size, db.FormatTime(s.now()))
	return err
}

// BundleDigest 返回 Release 的不可变 Bundle 摘要。
func (s *Store) BundleDigest(ctx context.Context, releaseDigest string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT bundle_digest FROM sc_release_bundle WHERE release_digest = ?`, releaseDigest)
	if err != nil {
		return "", err
	}
	var digest string
	if err := row.Scan(&digest); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: %s", ErrBundleNotFound, releaseDigest)
		}
		return "", err
	}
	return digest, nil
}

var _ deploy.Repository = (*Store)(nil)

// EnvironmentAdapter 是 deploy.Adapter 的 SQLite 持久化实现：环境激活态写入 sc_environment_active，
// 重启后可恢复；健康检查以读回激活态并校验 Release 摘要作为可用性证据。
type EnvironmentAdapter struct {
	store *Store
}

// NewEnvironmentAdapter 创建 SQLite 环境适配器。
func NewEnvironmentAdapter(store *Store) (*EnvironmentAdapter, error) {
	if store == nil {
		return nil, errors.New("releasestore: environment adapter requires a store")
	}
	return &EnvironmentAdapter{store: store}, nil
}

// Active 返回环境当前激活的 Release。
func (a *EnvironmentAdapter) Active(ctx context.Context, environment string) (deploy.ActiveRelease, error) {
	row, err := a.store.db.QueryRowContext(ctx,
		`SELECT environment, release_digest, bundle_digest, activated_at FROM sc_environment_active WHERE environment = ?`, environment)
	if err != nil {
		return deploy.ActiveRelease{}, err
	}
	var (
		active      deploy.ActiveRelease
		activatedAt string
	)
	if err := row.Scan(&active.Environment, &active.ReleaseDigest, &active.BundleDigest, &activatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return deploy.ActiveRelease{}, deploy.ErrNoActiveRelease
		}
		return deploy.ActiveRelease{}, err
	}
	if parsed, err := db.ParseTime(activatedAt); err == nil {
		active.ActivatedAt = parsed
	}
	return active, nil
}

// Activate 切换环境到指定不可变 Release，并持久化激活态。
func (a *EnvironmentAdapter) Activate(ctx context.Context, environment string, manifest release.Manifest, bundle []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := a.store.db.ExecContext(ctx,
		`INSERT INTO sc_environment_active (environment, release_digest, bundle_digest, activated_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(environment) DO UPDATE SET release_digest = excluded.release_digest, bundle_digest = excluded.bundle_digest, activated_at = excluded.activated_at`,
		environment, manifest.Digest(), hashBytes(bundle), db.FormatTime(a.store.now()))
	return err
}

// HealthCheck 读回激活态并校验激活的 Release 摘要与目标 Manifest 一致。
func (a *EnvironmentAdapter) HealthCheck(ctx context.Context, environment string, manifest release.Manifest) (deploy.HealthResult, error) {
	active, err := a.Active(ctx, environment)
	if err != nil {
		if errors.Is(err, deploy.ErrNoActiveRelease) {
			return deploy.HealthResult{Healthy: false, Detail: "environment has no active release"}, nil
		}
		return deploy.HealthResult{}, err
	}
	if active.ReleaseDigest != manifest.Digest() {
		return deploy.HealthResult{Healthy: false, Detail: "active release digest mismatch"}, nil
	}
	return deploy.HealthResult{Healthy: true, Detail: "active release verified: " + active.ReleaseDigest}, nil
}

var _ deploy.Adapter = (*EnvironmentAdapter)(nil)
