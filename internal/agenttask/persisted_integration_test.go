package agenttask

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/iotames/easyadmin/infra/db"
	easytasks "github.com/iotames/easyadmin/infra/tasks"
	sqlassets "github.com/iotames/easyadmin/sql"
	"github.com/iotames/sitecreator/internal/agentstore"
	"github.com/iotames/sitecreator/lib/agent"
)

type persistedIntegrationExecutor struct {
	spec agent.ExecutorSpec
	run  func(context.Context, agent.ExecutionRequest) (agent.ExecutionResult, error)
}

func (e persistedIntegrationExecutor) Spec() agent.ExecutorSpec { return e.spec }

func (e persistedIntegrationExecutor) Execute(ctx context.Context, request agent.ExecutionRequest) (agent.ExecutionResult, error) {
	if e.run != nil {
		return e.run(ctx, request)
	}
	if request.EventSink != nil {
		if err := request.EventSink.Emit(ctx, agent.ExecutionEvent{
			Type: "message.delta", Payload: json.RawMessage(`{"phase":"integration"}`),
		}); err != nil {
			return agent.ExecutionResult{}, err
		}
	}
	return agent.ExecutionResult{Output: "integration-complete"}, nil
}

type persistedIntegrationEnvironment struct {
	db        *db.DB
	store     *agentstore.Store
	taskStore *easytasks.SQLStore
	center    *easytasks.PersistedCenter
	executors *agent.ExecutorRegistry
	service   *RunService
}

func newPersistedIntegrationEnvironment(t *testing.T, executor persistedIntegrationExecutor) *persistedIntegrationEnvironment {
	t.Helper()

	dsn := filepath.ToSlash(t.TempDir()) + "/sitecreator.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	database, err := db.Open("sqlite", dsn, sqlassets.CoreSource())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("close integration database: %v", err)
		}
	})

	for _, name := range []string{
		"sqlite/core/sys_task.sql",
		"sqlite/core/sys_task_idx.sql",
		"sqlite/core/sys_task_log.sql",
		"sqlite/core/sys_task_log_idx.sql",
	} {
		script, err := database.SQL(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.EasyDB().Exec(script); err != nil {
			t.Fatalf("apply EasyAdmin task schema %q: %v", name, err)
		}
	}

	store, err := agentstore.New(database)
	if err != nil {
		t.Fatalf("initialize real Agent SQLite repository: %v", err)
	}
	executors := agent.NewExecutorRegistry()
	if err := executors.Register(executor); err != nil {
		t.Fatalf("register integration executor: %v", err)
	}

	registry := easytasks.NewHandlerRegistry()
	center := easytasks.NewPersistedCenter(
		easytasks.New(time.Now().Unix()),
		easytasks.NewSQLStore(database),
		registry,
	)
	service, err := NewRunService(store, executors, center)
	if err != nil {
		t.Fatalf("register Agent handler on real PersistedCenter: %v", err)
	}
	center.FreezeHandlers()

	return &persistedIntegrationEnvironment{
		db: database, store: store, taskStore: easytasks.NewSQLStore(database),
		center: center, executors: executors, service: service,
	}
}

func (e *persistedIntegrationEnvironment) createSession(t *testing.T, sessionID string) {
	t.Helper()
	ctx := context.Background()
	profile := agent.AgentProfile{
		ID: "profile-integration", ProjectID: "project-integration",
		Key: "project_lead", Role: "Project lead", ExecutorKey: "provider.integration",
		Status: agent.ProfileActive, ConfigVersion: 1, Config: json.RawMessage("{}"),
	}
	_, profileErr := e.store.GetProfile(ctx, profile.ProjectID, profile.ID)
	if errors.Is(profileErr, agent.ErrNotFound) {
		if err := e.store.CreateProfile(ctx, profile); err != nil {
			t.Fatalf("create Agent profile: %v", err)
		}
	} else if profileErr != nil {
		t.Fatalf("load Agent profile: %v", profileErr)
	}
	session := agent.AgentSession{
		ID: sessionID, ProjectID: "project-integration", ProfileID: profile.ID,
		ExecutorKey: profile.ExecutorKey, Status: agent.SessionActive, ContextVersion: 1,
	}
	_, err := e.store.CreateSession(ctx, session, agent.AgentEventDraft{
		ID: "event-start-" + sessionID, ProjectID: session.ProjectID, SessionID: session.ID,
		EventType: "session.started", SchemaVersion: 1,
		ActorKind: agent.EventActorSystem, ActorID: "integration-test",
		Payload: json.RawMessage("{}"), OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("create Agent session %q: %v", sessionID, err)
	}
}

func (e *persistedIntegrationEnvironment) waitTask(t *testing.T, taskNo string, want easytasks.PersistStatus) easytasks.TaskRecord {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		record, err := e.taskStore.GetTask(context.Background(), taskNo)
		if err == nil && record.Status == want {
			return record
		}
		time.Sleep(10 * time.Millisecond)
	}
	record, err := e.taskStore.GetTask(context.Background(), taskNo)
	if err != nil {
		t.Fatalf("read persisted task %q: %v", taskNo, err)
	}
	t.Fatalf("persisted task %q status = %s, want %s", taskNo, record.Status, want)
	return easytasks.TaskRecord{}
}

func (e *persistedIntegrationEnvironment) waitLink(t *testing.T, taskNo string, want agent.AgentTaskLinkStatus) agent.AgentTaskLink {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		link, err := e.store.GetTaskLinkByTaskNo(context.Background(), taskNo)
		if err == nil && link.Status == want {
			return link
		}
		time.Sleep(10 * time.Millisecond)
	}
	link, err := e.store.GetTaskLinkByTaskNo(context.Background(), taskNo)
	if err != nil {
		t.Fatalf("read Agent TaskLink %q: %v", taskNo, err)
	}
	t.Fatalf("Agent TaskLink %q status = %s, want %s", taskNo, link.Status, want)
	return agent.AgentTaskLink{}
}

func TestPersistedCenterSQLiteExecutesAgentRunEndToEnd(t *testing.T) {
	env := newPersistedIntegrationEnvironment(t, persistedIntegrationExecutor{
		spec: agent.ExecutorSpec{
			Key: "provider.integration", Version: "1.0.0", Description: "SQLite integration executor",
			Capabilities: []string{"text"}, MaxConcurrentRuns: 2,
			DefaultTimeoutMillis: 30000, MaxTimeoutMillis: 60000,
		},
	})
	env.createSession(t, "session-success")

	submission, err := env.service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-integration", SessionID: "session-success",
		Prompt: "run the integration acceptance", InitiatorKind: agent.EventActorHuman,
		InitiatorID: "integration-user",
	})
	if err != nil {
		t.Fatal(err)
	}
	env.waitTask(t, submission.TaskNo, easytasks.PersistSuccess)
	env.waitLink(t, submission.TaskNo, agent.AgentTaskSucceeded)

	events, err := env.store.ListEventsByCorrelationID(
		context.Background(), "project-integration", "session-success", submission.RunID, 50,
	)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, event := range events {
		seen[event.EventType] = true
	}
	for _, eventType := range []string{"run.requested", "message.delta", "run.completed"} {
		if !seen[eventType] {
			t.Errorf("run event history does not contain %q: %+v", eventType, events)
		}
	}
}

func TestPersistedCenterSQLiteRollsBackTaskWhenAgentLinkPrepareFails(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	env := newPersistedIntegrationEnvironment(t, persistedIntegrationExecutor{
		spec: agent.ExecutorSpec{
			Key: "provider.integration", Version: "1.0.0", Description: "SQLite integration executor",
			Capabilities: []string{"text"}, MaxConcurrentRuns: 2,
			DefaultTimeoutMillis: 30000, MaxTimeoutMillis: 60000,
		},
		run: func(ctx context.Context, request agent.ExecutionRequest) (agent.ExecutionResult, error) {
			close(started)
			select {
			case <-release:
				return agent.ExecutionResult{Output: "finished"}, nil
			case <-ctx.Done():
				return agent.ExecutionResult{}, ctx.Err()
			}
		},
	})
	env.createSession(t, "session-single-active")

	first, err := env.service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-integration", SessionID: "session-single-active",
		Prompt: "first run", InitiatorKind: agent.EventActorHuman, InitiatorID: "integration-user",
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("real PersistedCenter worker did not start")
	}

	_, secondErr := env.service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-integration", SessionID: "session-single-active",
		Prompt: "overlapping run", InitiatorKind: agent.EventActorHuman, InitiatorID: "integration-user",
	})
	if secondErr == nil {
		close(release)
		t.Fatal("second run for the active session was accepted")
	}
	records, total, err := env.taskStore.ListTasks(context.Background(), easytasks.TaskFilter{
		Kind: AgentRunTaskKind, Limit: 20,
	})
	if err != nil {
		close(release)
		t.Fatal(err)
	}
	if total != 1 || len(records) != 1 || records[0].TaskNo != first.TaskNo {
		close(release)
		t.Fatalf("failed TaskLink prepare left an orphan EasyAdmin task: total=%d records=%+v", total, records)
	}

	close(release)
	env.waitTask(t, first.TaskNo, easytasks.PersistSuccess)
	env.waitLink(t, first.TaskNo, agent.AgentTaskSucceeded)
}

func TestPersistedCenterSQLiteAllowsDifferentSessionsAndCancelsOneRun(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	env := newPersistedIntegrationEnvironment(t, persistedIntegrationExecutor{
		spec: agent.ExecutorSpec{
			Key: "provider.integration", Version: "1.0.0", Description: "SQLite concurrency executor",
			Capabilities: []string{"text"}, MaxConcurrentRuns: 2,
			DefaultTimeoutMillis: 30000, MaxTimeoutMillis: 60000,
		},
		run: func(ctx context.Context, request agent.ExecutionRequest) (agent.ExecutionResult, error) {
			started <- request.SessionID
			select {
			case <-release:
				return agent.ExecutionResult{Output: "finished"}, nil
			case <-ctx.Done():
				return agent.ExecutionResult{}, ctx.Err()
			}
		},
	})
	env.createSession(t, "session-parallel-a")
	env.createSession(t, "session-parallel-b")

	first, err := env.service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-integration", SessionID: "session-parallel-a",
		Prompt: "parallel a", InitiatorKind: agent.EventActorHuman, InitiatorID: "integration-user",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := env.service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-integration", SessionID: "session-parallel-b",
		Prompt: "parallel b", InitiatorKind: agent.EventActorHuman, InitiatorID: "integration-user",
	})
	if err != nil {
		t.Fatal(err)
	}

	observed := map[string]bool{}
	for range 2 {
		select {
		case sessionID := <-started:
			observed[sessionID] = true
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatalf("different sessions did not both start: %+v", observed)
		}
	}
	if !observed["session-parallel-a"] || !observed["session-parallel-b"] {
		close(release)
		t.Fatalf("unexpected sessions started concurrently: %+v", observed)
	}

	if _, _, ok := env.center.Cancel(first.TaskNo); !ok {
		close(release)
		t.Fatal("cancellation of the first persisted task was not accepted")
	}
	env.waitTask(t, first.TaskNo, easytasks.PersistCancelled)
	env.waitLink(t, first.TaskNo, agent.AgentTaskCancelled)

	close(release)
	env.waitTask(t, second.TaskNo, easytasks.PersistSuccess)
	env.waitLink(t, second.TaskNo, agent.AgentTaskSucceeded)
}

func TestPersistedCenterSQLiteRecoversInterruptedTaskAndAgentLink(t *testing.T) {
	env := newPersistedIntegrationEnvironment(t, persistedIntegrationExecutor{
		spec: agent.ExecutorSpec{
			Key: "provider.integration", Version: "1.0.0", Description: "SQLite recovery executor",
			Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
			DefaultTimeoutMillis: 30000, MaxTimeoutMillis: 60000,
		},
	})
	env.createSession(t, "session-recovery-pending")
	env.createSession(t, "session-recovery-running")

	now := time.Now().UTC()
	pendingTask := easytasks.TaskRecord{
		TaskNo: "task-recovery-pending", AttemptNo: 1, Kind: AgentRunTaskKind,
		Title: "pending recovery", Status: easytasks.PersistPending,
		CreatedBy: "sitecreator", CreatedAt: now,
	}
	runningTask := easytasks.TaskRecord{
		TaskNo: "task-recovery-running", AttemptNo: 1, Kind: AgentRunTaskKind,
		Title: "running recovery", Status: easytasks.PersistPending,
		CreatedBy: "sitecreator", CreatedAt: now,
	}
	if err := env.taskStore.InsertTask(context.Background(), pendingTask); err != nil {
		t.Fatal(err)
	}
	if err := env.taskStore.InsertTask(context.Background(), runningTask); err != nil {
		t.Fatal(err)
	}
	if err := env.taskStore.MarkRunning(context.Background(), runningTask.TaskNo, now); err != nil {
		t.Fatal(err)
	}

	for _, item := range []struct {
		taskNo    string
		sessionID string
		runID     string
	}{
		{pendingTask.TaskNo, "session-recovery-pending", "run-recovery-pending"},
		{runningTask.TaskNo, "session-recovery-running", "run-recovery-running"},
	} {
		if err := env.store.CreateTaskLink(context.Background(), agent.AgentTaskLink{
			TaskNo: item.taskNo, ProjectID: "project-integration",
			SessionID: item.sessionID, RunID: item.runID,
			TaskKind: AgentRunTaskKind, AttemptNo: 1, Status: agent.AgentTaskPending,
		}); err != nil {
			t.Fatal(err)
		}
		if item.taskNo == runningTask.TaskNo {
			if err := env.store.TransitionTaskLink(context.Background(), "project-integration", item.taskNo,
				agent.AgentTaskPending, agent.AgentTaskRunning); err != nil {
				t.Fatal(err)
			}
		}
	}

	recoveredLinks, err := env.store.RecoverInterruptedTaskLinks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(recoveredLinks) != 2 {
		t.Fatalf("recovered Agent TaskLinks = %d, want 2", len(recoveredLinks))
	}
	if err := env.center.RecoverInterrupted(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, taskNo := range []string{pendingTask.TaskNo, runningTask.TaskNo} {
		env.waitTask(t, taskNo, easytasks.PersistInterrupted)
		env.waitLink(t, taskNo, agent.AgentTaskInterrupted)
	}
}
