package deploy

import (
	"context"
	"sync"
	"time"

	"github.com/iotames/sitecreator/lib/delivery/release"
)

// MemoryAdapter 是进程内部署适配器，用于测试与本地验证。
type MemoryAdapter struct {
	mu            sync.Mutex
	active        map[string]ActiveRelease
	Health        func(environment string, manifest release.Manifest) HealthResult
	FailActivate  bool
	ActivateCalls int
}

// NewMemoryAdapter 创建内存部署适配器。
func NewMemoryAdapter() *MemoryAdapter {
	return &MemoryAdapter{active: map[string]ActiveRelease{}}
}

// Active 返回环境当前 Release。
func (m *MemoryAdapter) Active(_ context.Context, environment string) (ActiveRelease, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active, ok := m.active[environment]
	if !ok {
		return ActiveRelease{}, ErrNoActiveRelease
	}
	return active, nil
}

// Activate 切换环境到指定 Release。
func (m *MemoryAdapter) Activate(_ context.Context, environment string, manifest release.Manifest, bundle []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ActivateCalls++
	if m.FailActivate {
		return context.Canceled
	}
	m.active[environment] = ActiveRelease{
		Environment: environment, ReleaseDigest: manifest.Digest(), BundleDigest: digestBytes(bundle), ActivatedAt: time.Now().UTC(),
	}
	return nil
}

// HealthCheck 按 Health 回调返回健康结果；未配置时视为健康。
func (m *MemoryAdapter) HealthCheck(_ context.Context, environment string, manifest release.Manifest) (HealthResult, error) {
	if m.Health != nil {
		return m.Health(environment, manifest), nil
	}
	return HealthResult{Healthy: true, Detail: "ok"}, nil
}
