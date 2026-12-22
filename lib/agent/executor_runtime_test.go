package agent

import (
	"context"
	"errors"
	"testing"
	"time"
)

type blockingExecutor struct {
	spec ExecutorSpec
}

func (e blockingExecutor) Spec() ExecutorSpec { return e.spec }
func (e blockingExecutor) Execute(ctx context.Context, _ ExecutionRequest) (ExecutionResult, error) {
	<-ctx.Done()
	return ExecutionResult{}, ctx.Err()
}

func TestExecutorLeaseRunNormalizesTimeoutAndReleasesPermit(t *testing.T) {
	registry := NewExecutorRegistry()
	spec := validExecutorSpec("provider.timeout")
	spec.DefaultTimeoutMillis = 10
	spec.MaxTimeoutMillis = 100
	if err := registry.Register(blockingExecutor{spec: spec}); err != nil {
		t.Fatal(err)
	}
	lease, err := registry.Acquire(context.Background(), spec.Key)
	if err != nil {
		t.Fatal(err)
	}
	_, err = lease.Run(context.Background(), ExecutionRequest{RunID: "run-timeout"})
	var failure *ExecutionFailure
	if !errors.As(err, &failure) || failure.Kind != ExecutionFailureTimedOut {
		t.Fatalf("Run() error = %v, want timed_out ExecutionFailure", err)
	}
	if _, err := registry.Acquire(context.Background(), spec.Key); err != nil {
		t.Fatalf("timed-out run did not release executor slot: %v", err)
	}
}

func TestExecutorLeaseRunRejectsTimeoutAboveMaximum(t *testing.T) {
	registry := NewExecutorRegistry()
	spec := validExecutorSpec("provider.timeout")
	spec.DefaultTimeoutMillis = 10
	spec.MaxTimeoutMillis = 100
	if err := registry.Register(fakeExecutor{spec: spec}); err != nil {
		t.Fatal(err)
	}
	lease, err := registry.Acquire(context.Background(), spec.Key)
	if err != nil {
		t.Fatal(err)
	}
	_, err = lease.Run(context.Background(), ExecutionRequest{RunID: "run-limit", TimeoutMillis: 101})
	var failure *ExecutionFailure
	if !errors.As(err, &failure) || failure.Kind != ExecutionFailureProtocol {
		t.Fatalf("Run() error = %v, want protocol failure", err)
	}
}

func TestExecutorLeaseRunNormalizesCancellation(t *testing.T) {
	registry := NewExecutorRegistry()
	spec := validExecutorSpec("provider.cancel")
	spec.DefaultTimeoutMillis = 5000
	spec.MaxTimeoutMillis = 5000
	if err := registry.Register(blockingExecutor{spec: spec}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	lease, err := registry.Acquire(ctx, spec.Key)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	_, err = lease.Run(ctx, ExecutionRequest{RunID: "run-cancel"})
	var failure *ExecutionFailure
	if !errors.As(err, &failure) || failure.Kind != ExecutionFailureCancelled {
		t.Fatalf("Run() error = %v, want cancelled ExecutionFailure", err)
	}
}

func TestExecutorLeaseRunAcceptsShorterPerRequestTimeout(t *testing.T) {
	registry := NewExecutorRegistry()
	spec := validExecutorSpec("provider.short")
	spec.DefaultTimeoutMillis = 5000
	spec.MaxTimeoutMillis = 10000
	if err := registry.Register(blockingExecutor{spec: spec}); err != nil {
		t.Fatal(err)
	}
	lease, err := registry.Acquire(context.Background(), spec.Key)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = lease.Run(context.Background(), ExecutionRequest{RunID: "run-short", TimeoutMillis: 5})
	if err == nil {
		t.Fatal("expected timeout")
	}
	if time.Since(start) > time.Second {
		t.Fatal("short per-request timeout was not enforced promptly")
	}
}
