package agent

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type supervisorState uint8

const (
	supervisorNew supervisorState = iota
	supervisorStarting
	supervisorStarted
	supervisorStopping
	supervisorDegraded
	supervisorStopped
)

type supervisedExecutor struct {
	key       string
	lifecycle ExecutorLifecycle
}

// ExecutorSupervisor owns optional adapter lifecycle in deterministic order.
// It never holds its mutex while invoking adapter callbacks.
type ExecutorSupervisor struct {
	mu       sync.Mutex
	registry *ExecutorRegistry
	state    supervisorState
	started  []supervisedExecutor
}

func NewExecutorSupervisor(registry *ExecutorRegistry) (*ExecutorSupervisor, error) {
	if registry == nil {
		return nil, fmt.Errorf("agent: executor supervisor requires a registry")
	}
	return &ExecutorSupervisor{registry: registry}, nil
}

// Start freezes registration, starts stateful adapters by key, and waits for readiness.
// On failure, already-started adapters are stopped in reverse order.
func (s *ExecutorSupervisor) Start(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("agent: executor supervisor start requires a context")
	}
	s.mu.Lock()
	if s.state == supervisorStarted {
		s.mu.Unlock()
		return nil
	}
	if s.state != supervisorNew {
		state := s.state
		s.mu.Unlock()
		return fmt.Errorf("agent: executor supervisor cannot start from state %d", state)
	}
	s.state = supervisorStarting
	s.mu.Unlock()

	s.registry.Freeze()
	var started []supervisedExecutor
	for _, item := range s.registry.snapshot() {
		lifecycle, ok := item.executor.(ExecutorLifecycle)
		if !ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return s.rollbackStart(started, err)
		}
		if err := lifecycle.Start(ctx); err != nil {
			return s.rollbackStart(started, fmt.Errorf("agent: start executor %q: %w", item.key, err))
		}
		current := supervisedExecutor{key: item.key, lifecycle: lifecycle}
		started = append(started, current)
		if err := lifecycle.Ready(ctx); err != nil {
			return s.rollbackStart(started, fmt.Errorf("agent: executor %q did not become ready: %w", item.key, err))
		}
	}

	s.mu.Lock()
	s.started = started
	s.state = supervisorStarted
	s.mu.Unlock()
	return nil
}

func (s *ExecutorSupervisor) rollbackStart(started []supervisedExecutor, cause error) error {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	remaining, cleanupErr := stopReverse(cleanupCtx, started)
	s.mu.Lock()
	s.started = remaining
	if len(remaining) == 0 {
		s.state = supervisorStopped
	} else {
		s.state = supervisorDegraded
	}
	s.mu.Unlock()
	return errors.Join(cause, cleanupErr)
}

// Stop shuts adapters down in reverse startup order. Failed stops remain tracked so
// a later Stop call can retry them; adapter Stop implementations must be idempotent.
func (s *ExecutorSupervisor) Stop(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("agent: executor supervisor stop requires a context")
	}
	s.mu.Lock()
	switch s.state {
	case supervisorNew, supervisorStopped:
		s.state = supervisorStopped
		s.mu.Unlock()
		return nil
	case supervisorStarting, supervisorStopping:
		state := s.state
		s.mu.Unlock()
		return fmt.Errorf("agent: executor supervisor cannot stop from state %d", state)
	}
	s.state = supervisorStopping
	started := append([]supervisedExecutor(nil), s.started...)
	s.mu.Unlock()

	remaining, err := stopReverse(ctx, started)
	s.mu.Lock()
	s.started = remaining
	if len(remaining) == 0 {
		s.state = supervisorStopped
	} else {
		s.state = supervisorDegraded
	}
	s.mu.Unlock()
	return err
}

func stopReverse(ctx context.Context, started []supervisedExecutor) ([]supervisedExecutor, error) {
	remaining := make([]supervisedExecutor, 0, len(started))
	var stopErrors []error
	for i := len(started) - 1; i >= 0; i-- {
		item := started[i]
		if err := ctx.Err(); err != nil {
			remaining = append(remaining, started[:i+1]...)
			stopErrors = append(stopErrors, err)
			break
		}
		if err := item.lifecycle.Stop(ctx); err != nil {
			remaining = append(remaining, item)
			stopErrors = append(stopErrors, fmt.Errorf("agent: stop executor %q: %w", item.key, err))
		}
	}
	// Keep retry order as the original start order.
	for i, j := 0, len(remaining)-1; i < j; i, j = i+1, j-1 {
		remaining[i], remaining[j] = remaining[j], remaining[i]
	}
	return remaining, errors.Join(stopErrors...)
}
