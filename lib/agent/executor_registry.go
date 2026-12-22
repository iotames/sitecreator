package agent

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

type executorEntry struct {
	executor Executor
	spec     ExecutorSpec
	permits  chan struct{}
}

// ExecutorRegistry is an explicit, concurrency-safe registry for provider adapters.
// It does not load providers from package init hooks, reflection or filesystem scans.
type ExecutorRegistry struct {
	mu        sync.RWMutex
	executors map[string]executorEntry
}

func NewExecutorRegistry() *ExecutorRegistry {
	return &ExecutorRegistry{executors: make(map[string]executorEntry)}
}

// Register validates and stores an immutable metadata snapshot of an executor.
func (r *ExecutorRegistry) Register(executor Executor) error {
	if executor == nil {
		return fmt.Errorf("agent: executor is nil")
	}

	spec := executor.Spec()
	if err := validateExecutorSpec(spec); err != nil {
		return err
	}
	spec.Capabilities = append([]string(nil), spec.Capabilities...)

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.executors == nil {
		r.executors = make(map[string]executorEntry)
	}
	if _, exists := r.executors[spec.Key]; exists {
		return fmt.Errorf("agent: executor %q is already registered", spec.Key)
	}
	r.executors[spec.Key] = executorEntry{
		executor: executor,
		spec:     spec,
		permits:  make(chan struct{}, spec.MaxConcurrentRuns),
	}
	return nil
}

// Lookup returns the executor adapter for an exact registered key.
func (r *ExecutorRegistry) Lookup(key string) (Executor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.executors[key]
	return entry.executor, ok
}

// Acquire obtains a concurrency permit for one executor. Waiting is cancellable.
// Callers must release the returned lease or invoke its Run method.
func (r *ExecutorRegistry) Acquire(ctx context.Context, key string) (*ExecutorLease, error) {
	if ctx == nil {
		return nil, fmt.Errorf("agent: executor acquire requires a context")
	}

	r.mu.RLock()
	entry, ok := r.executors[key]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("agent: executor %q is not registered", key)
	}

	select {
	case entry.permits <- struct{}{}:
		return &ExecutorLease{
			executor: entry.executor,
			spec:     entry.spec,
			permits:  entry.permits,
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// List returns a deterministic metadata snapshot without exposing registry storage.
func (r *ExecutorRegistry) List() []ExecutorSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ExecutorSpec, 0, len(r.executors))
	for _, entry := range r.executors {
		spec := entry.spec
		spec.Capabilities = append([]string(nil), entry.spec.Capabilities...)
		out = append(out, spec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// ExecutorLease represents one reserved run slot. Release is idempotent.
type ExecutorLease struct {
	executor Executor
	spec     ExecutorSpec
	permits  chan struct{}
	once     sync.Once
}

// Spec returns the immutable executor metadata associated with this lease.
func (l *ExecutorLease) Spec() ExecutorSpec {
	spec := l.spec
	spec.Capabilities = append([]string(nil), l.spec.Capabilities...)
	return spec
}

// Release frees the executor run slot. Calling Release more than once is safe.
func (l *ExecutorLease) Release() {
	l.once.Do(func() {
		<-l.permits
	})
}

// Run executes work and releases the concurrency slot on every return path.
func (l *ExecutorLease) Run(ctx context.Context, request ExecutionRequest) (ExecutionResult, error) {
	defer l.Release()
	return l.executor.Execute(ctx, request)
}

func validateExecutorSpec(spec ExecutorSpec) error {
	if !validName(spec.Key) {
		return fmt.Errorf("agent: invalid executor key %q", spec.Key)
	}
	if strings.TrimSpace(spec.Version) == "" {
		return fmt.Errorf("agent: executor %q has no version", spec.Key)
	}
	if strings.TrimSpace(spec.Description) == "" {
		return fmt.Errorf("agent: executor %q has no description", spec.Key)
	}
	if spec.MaxConcurrentRuns < 1 {
		return fmt.Errorf("agent: executor %q max_concurrent_runs must be positive", spec.Key)
	}
	if len(spec.Capabilities) == 0 {
		return fmt.Errorf("agent: executor %q must declare at least one capability", spec.Key)
	}

	seen := make(map[string]bool, len(spec.Capabilities))
	for _, capability := range spec.Capabilities {
		if !validExecutorCapability(capability) {
			return fmt.Errorf("agent: executor %q has invalid capability %q", spec.Key, capability)
		}
		if seen[capability] {
			return fmt.Errorf("agent: executor %q has duplicate capability %q", spec.Key, capability)
		}
		seen[capability] = true
	}
	return nil
}

func validExecutorCapability(value string) bool {
	if value == "" || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return true
}
