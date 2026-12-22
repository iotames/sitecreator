package agent

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultExecutorTimeoutMillis       int64 = 30_000
	defaultExecutorMaxTimeoutMillis    int64 = 5 * 60 * 1000
	maxExecutorTimeoutMillis           int64 = 24 * 60 * 60 * 1000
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
	frozen    bool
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
	if spec.DefaultTimeoutMillis == 0 {
		spec.DefaultTimeoutMillis = defaultExecutorTimeoutMillis
	}
	if spec.MaxTimeoutMillis == 0 {
		spec.MaxTimeoutMillis = defaultExecutorMaxTimeoutMillis
	}
	if err := validateExecutorSpec(spec); err != nil {
		return err
	}
	spec.Capabilities = append([]string(nil), spec.Capabilities...)

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.frozen {
		return fmt.Errorf("agent: executor registry is frozen")
	}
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

// Freeze prevents adapter registration after application startup begins.
func (r *ExecutorRegistry) Freeze() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frozen = true
}

// IsFrozen reports whether the registry has entered its startup-frozen state.
func (r *ExecutorRegistry) IsFrozen() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.frozen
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	entry, ok := r.executors[key]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("agent: executor %q is not registered", key)
	}

	select {
	case entry.permits <- struct{}{}:
		// select may choose the available slot even when cancellation is already
		// observable. Return the slot rather than handing out an expired lease.
		if err := ctx.Err(); err != nil {
			<-entry.permits
			return nil, err
		}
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

type executorSnapshot struct {
	key      string
	executor Executor
}

// snapshot returns an immutable ordered view used by the supervisor.
func (r *ExecutorRegistry) snapshot() []executorSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	keys := make([]string, 0, len(r.executors))
	for key := range r.executors {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]executorSnapshot, 0, len(keys))
	for _, key := range keys {
		out = append(out, executorSnapshot{key: key, executor: r.executors[key].executor})
	}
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

// Run executes work under the declared timeout and releases the concurrency slot
// on every return path. A request may shorten, but never extend, the adapter limit.
func (l *ExecutorLease) Run(ctx context.Context, request ExecutionRequest) (ExecutionResult, error) {
	defer l.Release()
	if ctx == nil {
		return ExecutionResult{}, fmt.Errorf("agent: executor run requires a context")
	}
	timeout := l.spec.DefaultTimeoutMillis
	if request.TimeoutMillis > 0 {
		timeout = request.TimeoutMillis
	}
	if timeout > l.spec.MaxTimeoutMillis {
		return ExecutionResult{}, &ExecutionFailure{
			ExecutorKey: l.spec.Key,
			RunID:       request.RunID,
			Kind:        ExecutionFailureProtocol,
			Cause:       fmt.Errorf("requested timeout %dms exceeds maximum %dms", timeout, l.spec.MaxTimeoutMillis),
		}
	}
	if timeout < 1 {
		return ExecutionResult{}, &ExecutionFailure{
			ExecutorKey: l.spec.Key,
			RunID:       request.RunID,
			Kind:        ExecutionFailureProtocol,
			Cause:       fmt.Errorf("executor timeout must be positive"),
		}
	}

	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	defer cancel()

	result, runErr := l.executor.Execute(runCtx, request)
	if runCtx.Err() != nil {
		return ExecutionResult{}, classifyExecutionFailure(l.spec.Key, request.RunID, runCtx.Err())
	}
	if runErr != nil {
		return ExecutionResult{}, classifyExecutionFailure(l.spec.Key, request.RunID, runErr)
	}
	return result, nil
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
	if spec.DefaultTimeoutMillis < 1 || spec.MaxTimeoutMillis < spec.DefaultTimeoutMillis {
		return fmt.Errorf("agent: executor %q timeout limits must be positive and max must be >= default", spec.Key)
	}
	if spec.MaxTimeoutMillis > maxExecutorTimeoutMillis {
		return fmt.Errorf("agent: executor %q maximum timeout exceeds 24h", spec.Key)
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
