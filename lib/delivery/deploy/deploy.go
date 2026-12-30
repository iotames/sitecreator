// Package deploy 通过显式 Adapter 切换环境、执行健康检查并记录可审计的回滚。
package deploy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/iotames/sitecreator/lib/delivery/release"
)

// 部署操作者角色与身份。
const (
	ActorHuman = "human"

	RoleReleaseOperator = "release-operator"
)

var (
	ErrNoActiveRelease   = errors.New("deploy: environment has no active release")
	ErrUnauthorized      = errors.New("deploy: actor is not authorized to deploy")
	ErrNotApproved       = errors.New("deploy: release is not approved for this environment")
	ErrBundleUnavailable = errors.New("deploy: immutable bundle is unavailable for rollback")
	ErrHealthCheckFailed = errors.New("deploy: health check failed")
)

// Authorization 是部署/回滚授权事实；Production 操作必须是人类。
type Authorization struct {
	Actor     string `json:"actor"`
	Role      string `json:"role"`
	ActorKind string `json:"actor_kind"`
}

// ActiveRelease 是环境当前激活的 Release。
type ActiveRelease struct {
	Environment   string    `json:"environment"`
	ReleaseDigest string    `json:"release_digest"`
	BundleDigest  string    `json:"bundle_digest"`
	ActivatedAt   time.Time `json:"activated_at"`
}

// HealthResult 是切换后的健康检查结果。
type HealthResult struct {
	Healthy bool   `json:"healthy"`
	Detail  string `json:"detail,omitempty"`
}

// Adapter 是显式部署适配器（如本地目录切换、CDN、容器编排）。
type Adapter interface {
	Active(ctx context.Context, environment string) (ActiveRelease, error)
	Activate(ctx context.Context, environment string, manifest release.Manifest, bundle []byte) error
	HealthCheck(ctx context.Context, environment string, manifest release.Manifest) (HealthResult, error)
}

// Repository 是部署事实与只追加部署审计事件的持久化端口。
type Repository interface {
	AppendDeployment(ctx context.Context, deployment Deployment) error
	AppendDeploymentEvent(ctx context.Context, event Event) error
	ListDeployments(ctx context.Context, environment string) ([]Deployment, error)
	ListEvents(ctx context.Context, environment string) ([]Event, error)
}

// Deployment 是一次部署或回滚的事实记录。
type Deployment struct {
	ID                string    `json:"id"`
	Environment       string    `json:"environment"`
	Action            string    `json:"action"`
	FromReleaseDigest string    `json:"from_release_digest,omitempty"`
	ToReleaseDigest   string    `json:"to_release_digest"`
	BundleDigest      string    `json:"bundle_digest"`
	Actor             string    `json:"actor"`
	Role              string    `json:"role"`
	Status            string    `json:"status"`
	HealthDetail      string    `json:"health_detail,omitempty"`
	StartedAt         time.Time `json:"started_at"`
	FinishedAt        time.Time `json:"finished_at"`
}

// Event 是只追加的部署审计事件。
type Event struct {
	DeploymentID  string    `json:"deployment_id"`
	Environment   string    `json:"environment"`
	Type          string    `json:"type"`
	Detail        string    `json:"detail,omitempty"`
	ReleaseDigest string    `json:"release_digest,omitempty"`
	At            time.Time `json:"at"`
}

// DeployRequest 是部署请求。
type DeployRequest struct {
	Environment   string
	ReleaseDigest string
	Bundle        []byte
	Authorization Authorization
}

// RollbackRequest 是回滚请求；Bundle 为空时使用服务已保存的不可变 Bundle。
type RollbackRequest struct {
	Environment         string
	TargetReleaseDigest string
	Bundle              []byte
	Authorization       Authorization
}

// Service 编排审批校验、Bundle 校验、环境切换、健康检查与回滚。
type Service struct {
	Releases *release.Registry
	Adapter  Adapter
	// Repository 非空时部署事实与事件写穿到持久化仓储，并按环境读回。
	Repository Repository
	Now        func() time.Time

	mu          sync.Mutex
	deployments []Deployment
	events      []Event
	bundles     map[string][]byte // release digest -> immutable bundle
}

// NewService 创建部署服务。
func NewService(releases *release.Registry, adapter Adapter) (*Service, error) {
	if releases == nil || adapter == nil {
		return nil, errors.New("deploy: service requires release registry and adapter")
	}
	return &Service{Releases: releases, Adapter: adapter, Now: time.Now, bundles: map[string][]byte{}}, nil
}

// Deploy 部署一个已审批的不可变 Release；切换后健康检查失败时记录并使结果失败。
func (s *Service) Deploy(ctx context.Context, request DeployRequest) (Deployment, error) {
	if err := authorize(request.Authorization); err != nil {
		return Deployment{}, err
	}
	if strings.TrimSpace(request.Environment) == "" || strings.TrimSpace(request.ReleaseDigest) == "" {
		return Deployment{}, errors.New("deploy: environment and release digest are required")
	}
	manifest, err := s.Releases.Manifest(request.ReleaseDigest)
	if err != nil {
		return Deployment{}, err
	}
	if _, err := s.Releases.Approval(request.ReleaseDigest, request.Environment); err != nil {
		return Deployment{}, ErrNotApproved
	}
	if err := release.VerifyPackage(manifest, request.Bundle); err != nil {
		return Deployment{}, err
	}
	previous, prevErr := s.Adapter.Active(ctx, request.Environment)
	if prevErr != nil && !errors.Is(prevErr, ErrNoActiveRelease) {
		return Deployment{}, prevErr
	}
	started := s.now()
	deployment := Deployment{
		Environment: request.Environment, Action: "deploy", FromReleaseDigest: previous.ReleaseDigest,
		ToReleaseDigest: request.ReleaseDigest, BundleDigest: digestBytes(request.Bundle),
		Actor: request.Authorization.Actor, Role: request.Authorization.Role, StartedAt: started,
	}
	s.storeBundle(request.ReleaseDigest, request.Bundle)
	if err := s.Adapter.Activate(ctx, request.Environment, manifest, request.Bundle); err != nil {
		deployment.Status = "failed"
		deployment.HealthDetail = err.Error()
		deployment.FinishedAt = s.now()
		if recErr := s.record(ctx, &deployment, "deploy.failed", err.Error()); recErr != nil {
			return deployment, errors.Join(fmt.Errorf("deploy: activate: %w", err), recErr)
		}
		return deployment, fmt.Errorf("deploy: activate: %w", err)
	}
	health, healthErr := s.Adapter.HealthCheck(ctx, request.Environment, manifest)
	deployment.FinishedAt = s.now()
	if healthErr != nil || !health.Healthy {
		deployment.Status = "unhealthy"
		deployment.HealthDetail = health.Detail
		if healthErr != nil {
			deployment.HealthDetail = healthErr.Error()
		}
		healthFailure := fmt.Errorf("%w: %s", ErrHealthCheckFailed, deployment.HealthDetail)
		if recErr := s.record(ctx, &deployment, "deploy.health_failed", deployment.HealthDetail); recErr != nil {
			return deployment, errors.Join(healthFailure, recErr)
		}
		return deployment, healthFailure
	}
	deployment.Status = "healthy"
	deployment.HealthDetail = health.Detail
	if err := s.record(ctx, &deployment, "deploy.healthy", ""); err != nil {
		return deployment, err
	}
	return deployment, nil
}

// Rollback 回滚到先前已批准且已有不可变 Bundle 的 Release。
func (s *Service) Rollback(ctx context.Context, request RollbackRequest) (Deployment, error) {
	if err := authorize(request.Authorization); err != nil {
		return Deployment{}, err
	}
	if strings.TrimSpace(request.Environment) == "" || strings.TrimSpace(request.TargetReleaseDigest) == "" {
		return Deployment{}, errors.New("deploy: environment and target release digest are required")
	}
	manifest, err := s.Releases.Manifest(request.TargetReleaseDigest)
	if err != nil {
		return Deployment{}, err
	}
	if _, err := s.Releases.Approval(request.TargetReleaseDigest, request.Environment); err != nil {
		return Deployment{}, ErrNotApproved
	}
	bundle := request.Bundle
	if len(bundle) == 0 {
		bundle = s.bundle(request.TargetReleaseDigest)
	}
	if len(bundle) == 0 {
		return Deployment{}, ErrBundleUnavailable
	}
	if err := release.VerifyPackage(manifest, bundle); err != nil {
		return Deployment{}, err
	}
	previous, prevErr := s.Adapter.Active(ctx, request.Environment)
	if prevErr != nil && !errors.Is(prevErr, ErrNoActiveRelease) {
		return Deployment{}, prevErr
	}
	deployment := Deployment{
		Environment: request.Environment, Action: "rollback", FromReleaseDigest: previous.ReleaseDigest,
		ToReleaseDigest: request.TargetReleaseDigest, BundleDigest: digestBytes(bundle),
		Actor: request.Authorization.Actor, Role: request.Authorization.Role, StartedAt: s.now(),
	}
	if err := s.Adapter.Activate(ctx, request.Environment, manifest, bundle); err != nil {
		deployment.Status = "failed"
		deployment.HealthDetail = err.Error()
		deployment.FinishedAt = s.now()
		if recErr := s.record(ctx, &deployment, "rollback.failed", err.Error()); recErr != nil {
			return deployment, errors.Join(fmt.Errorf("deploy: rollback activate: %w", err), recErr)
		}
		return deployment, fmt.Errorf("deploy: rollback activate: %w", err)
	}
	health, healthErr := s.Adapter.HealthCheck(ctx, request.Environment, manifest)
	deployment.FinishedAt = s.now()
	if healthErr != nil || !health.Healthy {
		deployment.Status = "unhealthy"
		deployment.HealthDetail = health.Detail
		if healthErr != nil {
			deployment.HealthDetail = healthErr.Error()
		}
		healthFailure := fmt.Errorf("%w: rollback: %s", ErrHealthCheckFailed, deployment.HealthDetail)
		if recErr := s.record(ctx, &deployment, "rollback.health_failed", deployment.HealthDetail); recErr != nil {
			return deployment, errors.Join(healthFailure, recErr)
		}
		return deployment, healthFailure
	}
	deployment.Status = "healthy"
	deployment.HealthDetail = health.Detail
	if err := s.record(ctx, &deployment, "rollback.healthy", ""); err != nil {
		return deployment, err
	}
	return deployment, nil
}

// Deployments 返回部署记录副本（按发生顺序）。
func (s *Service) Deployments() []Deployment {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Deployment(nil), s.deployments...)
}

// Events 返回只追加部署审计事件副本。
func (s *Service) Events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Event(nil), s.events...)
}

// DeploymentsFor 返回指定环境的部署记录；配置 Repository 时读持久化事实。
func (s *Service) DeploymentsFor(ctx context.Context, environment string) ([]Deployment, error) {
	if s.Repository != nil {
		return s.Repository.ListDeployments(ctx, environment)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Deployment, 0, len(s.deployments))
	for _, deployment := range s.deployments {
		if environment == "" || deployment.Environment == environment {
			out = append(out, deployment)
		}
	}
	return out, nil
}

// EventsFor 返回指定环境的部署审计事件；配置 Repository 时读持久化事实。
func (s *Service) EventsFor(ctx context.Context, environment string) ([]Event, error) {
	if s.Repository != nil {
		return s.Repository.ListEvents(ctx, environment)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, 0, len(s.events))
	for _, event := range s.events {
		if environment == "" || event.Environment == environment {
			out = append(out, event)
		}
	}
	return out, nil
}

func (s *Service) record(ctx context.Context, deployment *Deployment, eventType, detail string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if deployment.ID == "" {
		seed := fmt.Sprintf("%s|%s|%s|%d|%d", deployment.Environment, deployment.ToReleaseDigest, deployment.Action, deployment.StartedAt.UnixNano(), len(s.deployments)+1)
		deployment.ID = "dep-" + digestBytes([]byte(seed))[:16]
	}
	event := Event{
		DeploymentID: deployment.ID, Environment: deployment.Environment, Type: eventType,
		Detail: detail, ReleaseDigest: deployment.ToReleaseDigest, At: s.now().UTC(),
	}
	if s.Repository != nil {
		if err := s.Repository.AppendDeployment(ctx, *deployment); err != nil {
			return err
		}
		if err := s.Repository.AppendDeploymentEvent(ctx, event); err != nil {
			return err
		}
	}
	s.deployments = append(s.deployments, *deployment)
	s.events = append(s.events, event)
	return nil
}

func (s *Service) storeBundle(releaseDigest string, bundle []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bundles == nil {
		s.bundles = map[string][]byte{}
	}
	s.bundles[releaseDigest] = append([]byte(nil), bundle...)
}

func (s *Service) bundle(releaseDigest string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.bundles[releaseDigest]...)
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now().UTC()
	}
	return s.Now().UTC()
}

func authorize(auth Authorization) error {
	if auth.ActorKind != ActorHuman || auth.Role != RoleReleaseOperator || strings.TrimSpace(auth.Actor) == "" {
		return ErrUnauthorized
	}
	return nil
}

func digestBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
