package agent

import (
	"context"
	"errors"
	"testing"
)

type fakeExecutor struct {
	spec ExecutorSpec
}

func (f fakeExecutor) Spec() ExecutorSpec {
	return f.spec
}

func (f fakeExecutor) Execute(context.Context, ExecutionRequest) (ExecutionResult, error) {
	return ExecutionResult{Output: "completed"}, nil
}

func validExecutorSpec(key string) ExecutorSpec {
	return ExecutorSpec{
		Key:                key,
		Version:            "1.0.0",
		Description:        "Test executor",
		Capabilities:       []string{"text", "tool_calls"},
		MaxConcurrentRuns:  1,
	}
}

func TestExecutorRegistryRegisterLookupAndList(t *testing.T) {
	registry := NewExecutorRegistry()
	executor := fakeExecutor{spec: validExecutorSpec("codex.cli")}

	if err := registry.Register(executor); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if _, ok := registry.Lookup("codex.cli"); !ok {
		t.Fatal("registered executor cannot be found")
	}
	if err := registry.Register(executor); err == nil {
		t.Fatal("duplicate executor registration must fail")
	}

	items := registry.List()
	if len(items) != 1 || items[0].Key != "codex.cli" {
		t.Fatalf("List() = %#v", items)
	}
}

func TestExecutorRegistryValidatesMetadata(t *testing.T) {
	cases := []struct {
		name string
		spec ExecutorSpec
	}{
		{
			name: "invalid key",
			spec: validExecutorSpec("codex"),
		},
		{
			name: "missing version",
			spec: func() ExecutorSpec {
				spec := validExecutorSpec("codex.cli")
				spec.Version = ""
				return spec
			}(),
		},
		{
			name: "zero concurrency",
			spec: func() ExecutorSpec {
				spec := validExecutorSpec("codex.cli")
				spec.MaxConcurrentRuns = 0
				return spec
			}(),
		},
		{
			name: "empty capabilities",
			spec: func() ExecutorSpec {
				spec := validExecutorSpec("codex.cli")
				spec.Capabilities = nil
				return spec
			}(),
		},
		{
			name: "duplicate capabilities",
			spec: func() ExecutorSpec {
				spec := validExecutorSpec("codex.cli")
				spec.Capabilities = []string{"text", "text"}
				return spec
			}(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry := NewExecutorRegistry()
			if err := registry.Register(fakeExecutor{spec: tc.spec}); err == nil {
				t.Fatal("expected executor metadata validation error")
			}
		})
	}
}

func TestExecutorRegistryListReturnsDetachedSortedSnapshot(t *testing.T) {
	registry := NewExecutorRegistry()
	for _, key := range []string{"provider.zeta", "provider.alpha"} {
		if err := registry.Register(fakeExecutor{spec: validExecutorSpec(key)}); err != nil {
			t.Fatal(err)
		}
	}

	items := registry.List()
	if items[0].Key != "provider.alpha" || items[1].Key != "provider.zeta" {
		t.Fatalf("executors are not sorted: %#v", items)
	}

	items[0].Capabilities[0] = "mutated"
	again := registry.List()
	if again[0].Capabilities[0] != "text" {
		t.Fatal("List() leaked mutable capability storage")
	}
}

func TestExecutorRegistryAcquireEnforcesConcurrencyAndCancellation(t *testing.T) {
	registry := NewExecutorRegistry()
	if err := registry.Register(fakeExecutor{spec: validExecutorSpec("codex.cli")}); err != nil {
		t.Fatal(err)
	}

	first, err := registry.Acquire(context.Background(), "codex.cli")
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := registry.Acquire(cancelled, "codex.cli"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Acquire() error = %v, want context.Canceled", err)
	}

	first.Release()
	first.Release()

	second, err := registry.Acquire(context.Background(), "codex.cli")
	if err != nil {
		t.Fatalf("Acquire() after release error = %v", err)
	}
	result, err := second.Run(context.Background(), ExecutionRequest{RunID: "run-1"})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Output != "completed" {
		t.Fatalf("Run() output = %q", result.Output)
	}
}

func TestExecutorRegistryAcquireRejectsUnknownKey(t *testing.T) {
	if _, err := NewExecutorRegistry().Acquire(context.Background(), "missing.executor"); err == nil {
		t.Fatal("Acquire() must reject unknown executor")
	}
}
