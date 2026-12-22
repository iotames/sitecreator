package agent

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type lifecycleExecutor struct {
	spec     ExecutorSpec
	name     string
	events   *[]string
	readyErr error
	stopErr  error
}

func (e *lifecycleExecutor) Spec() ExecutorSpec { return e.spec }
func (e *lifecycleExecutor) Execute(context.Context, ExecutionRequest) (ExecutionResult, error) {
	return ExecutionResult{}, nil
}
func (e *lifecycleExecutor) Start(context.Context) error {
	*e.events = append(*e.events, "start:"+e.name)
	return nil
}
func (e *lifecycleExecutor) Ready(context.Context) error {
	*e.events = append(*e.events, "ready:"+e.name)
	return e.readyErr
}
func (e *lifecycleExecutor) Stop(context.Context) error {
	*e.events = append(*e.events, "stop:"+e.name)
	if e.stopErr != nil {
		err := e.stopErr
		e.stopErr = nil
		return err
	}
	return nil
}

func TestExecutorSupervisorStartsSortedAndStopsReverse(t *testing.T) {
	var events []string
	registry := NewExecutorRegistry()
	for _, name := range []string{"zeta", "alpha"} {
		executor := &lifecycleExecutor{
			spec: validExecutorSpec("provider." + name),
			name: name, events: &events,
		}
		if err := registry.Register(executor); err != nil {
			t.Fatal(err)
		}
	}
	supervisor, err := NewExecutorSupervisor(registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := supervisor.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !registry.IsFrozen() {
		t.Fatal("registry must freeze before adapters start")
	}
	if err := registry.Register(fakeExecutor{spec: validExecutorSpec("provider.late")}); err == nil {
		t.Fatal("registration after supervisor startup must fail")
	}
	if err := supervisor.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"start:alpha", "ready:alpha", "start:zeta", "ready:zeta",
		"stop:zeta", "stop:alpha",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("lifecycle order = %#v, want %#v", events, want)
	}
}

func TestExecutorSupervisorRollsBackReadinessFailure(t *testing.T) {
	var events []string
	registry := NewExecutorRegistry()
	for _, name := range []string{"alpha", "beta"} {
		executor := &lifecycleExecutor{
			spec: validExecutorSpec("provider." + name),
			name: name, events: &events,
		}
		if name == "beta" {
			executor.readyErr = errors.New("not ready")
		}
		if err := registry.Register(executor); err != nil {
			t.Fatal(err)
		}
	}
	supervisor, err := NewExecutorSupervisor(registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := supervisor.Start(context.Background()); err == nil {
		t.Fatal("expected readiness failure")
	}
	want := []string{
		"start:alpha", "ready:alpha", "start:beta", "ready:beta",
		"stop:beta", "stop:alpha",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("rollback order = %#v, want %#v", events, want)
	}
	if err := supervisor.Stop(context.Background()); err != nil {
		t.Fatalf("Stop after completed rollback: %v", err)
	}
}

func TestExecutorSupervisorRetriesFailedStop(t *testing.T) {
	var events []string
	registry := NewExecutorRegistry()
	executor := &lifecycleExecutor{
		spec: validExecutorSpec("provider.retry"),
		name: "retry", events: &events, stopErr: errors.New("temporary stop failure"),
	}
	if err := registry.Register(executor); err != nil {
		t.Fatal(err)
	}
	supervisor, err := NewExecutorSupervisor(registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := supervisor.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := supervisor.Stop(context.Background()); err == nil {
		t.Fatal("expected first Stop failure")
	}
	if err := supervisor.Stop(context.Background()); err != nil {
		t.Fatalf("Stop retry failed: %v", err)
	}
}
