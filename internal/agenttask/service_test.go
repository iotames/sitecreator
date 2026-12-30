package agenttask

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	easytasks "github.com/iotames/easyadmin/infra/tasks"
	"github.com/iotames/sitecreator/lib/agent"
)

type memoryRunRepository struct {
	profile     agent.AgentProfile
	session     agent.AgentSession
	events      []agent.AgentEvent
	links       map[string]agent.AgentTaskLink
	checkpoints []agent.AgentCheckpoint
}

func newMemoryRunRepository() *memoryRunRepository {
	return &memoryRunRepository{
		profile: agent.AgentProfile{
			ID: "profile-1", ProjectID: "project-1", Key: "lead", Role: "Project lead",
			ExecutorKey: "provider.test", Status: agent.ProfileActive, ConfigVersion: 1,
			Config: json.RawMessage("{}"),
		},
		session: agent.AgentSession{
			ID: "session-1", ProjectID: "project-1", ProfileID: "profile-1",
			ExecutorKey: "provider.test", Status: agent.SessionActive, ContextVersion: 1,
		},
		links: make(map[string]agent.AgentTaskLink),
	}
}

func (r *memoryRunRepository) GetProfile(_ context.Context, projectID, profileID string) (agent.AgentProfile, error) {
	if projectID != r.profile.ProjectID || profileID != r.profile.ID {
		return agent.AgentProfile{}, agent.ErrNotFound
	}
	return r.profile, nil
}

func (r *memoryRunRepository) GetSession(_ context.Context, projectID, sessionID string) (agent.AgentSession, error) {
	if projectID != r.session.ProjectID || sessionID != r.session.ID {
		return agent.AgentSession{}, agent.ErrNotFound
	}
	return r.session, nil
}

func (r *memoryRunRepository) AppendEvent(_ context.Context, draft agent.AgentEventDraft) (agent.AgentEvent, error) {
	if err := draft.Validate(); err != nil {
		return agent.AgentEvent{}, err
	}
	r.session.LastSequence++
	event := agent.AgentEvent{
		AgentEventDraft: draft,
		Sequence:        r.session.LastSequence,
		CreatedAt:       time.Now().UTC(),
	}
	r.events = append(r.events, event)
	return event, nil
}

func (r *memoryRunRepository) ListEventsByCorrelationID(_ context.Context, projectID, sessionID, correlationID string, limit int) ([]agent.AgentEvent, error) {
	out := make([]agent.AgentEvent, 0)
	for _, event := range r.events {
		if event.ProjectID == projectID && event.SessionID == sessionID && event.CorrelationID == correlationID {
			out = append(out, event)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *memoryRunRepository) CreateTaskLink(_ context.Context, link agent.AgentTaskLink) error {
	if link.ID == "" {
		link.ID = "tasklink-" + link.TaskNo
	}
	if link.Status == "" {
		link.Status = agent.AgentTaskPending
	}
	if err := link.Validate(); err != nil {
		return err
	}
	for _, current := range r.links {
		if current.SessionID == link.SessionID && agent.IsActiveTaskLinkStatus(current.Status) {
			return agent.ErrConflict
		}
	}
	r.links[link.TaskNo] = link
	return nil
}

func (r *memoryRunRepository) GetTaskLinkByTaskNo(_ context.Context, taskNo string) (agent.AgentTaskLink, error) {
	link, ok := r.links[taskNo]
	if !ok {
		return agent.AgentTaskLink{}, agent.ErrNotFound
	}
	return link, nil
}

func (r *memoryRunRepository) TransitionTaskLink(_ context.Context, projectID, taskNo string, expected, next agent.AgentTaskLinkStatus) error {
	link, ok := r.links[taskNo]
	if !ok {
		return agent.ErrNotFound
	}
	if link.ProjectID != projectID || link.Status != expected || !agent.CanTransitionTaskLink(expected, next) {
		return agent.ErrConflict
	}
	link.Status = next
	link.UpdatedAt = time.Now().UTC()
	r.links[taskNo] = link
	return nil
}

func (r *memoryRunRepository) SaveCheckpoint(_ context.Context, checkpoint agent.AgentCheckpoint) error {
	if checkpoint.ProjectID != r.session.ProjectID || checkpoint.SessionID != r.session.ID {
		return agent.ErrNotFound
	}
	if checkpoint.Sequence > r.session.LastSequence {
		return agent.ErrConflict
	}
	if len(r.checkpoints) > 0 && checkpoint.Sequence <= r.checkpoints[len(r.checkpoints)-1].Sequence {
		return agent.ErrConflict
	}
	r.checkpoints = append(r.checkpoints, checkpoint)
	return nil
}

type memoryTaskCenter struct {
	handler    easytasks.Handler
	taskNo     string
	lastSubmit easytasks.SubmitReq
}

func (c *memoryTaskCenter) RegisterHandler(handler easytasks.Handler) error {
	if c.handler.Kind != "" {
		return errors.New("handler already registered")
	}
	c.handler = handler
	return nil
}

func (c *memoryTaskCenter) SubmitWithHooks(ctx context.Context, request easytasks.SubmitReq, hooks easytasks.SubmitHooks) (string, error) {
	c.lastSubmit = request
	if c.handler.Kind != request.Kind {
		return "", errors.New("unknown handler")
	}
	record := easytasks.TaskRecord{
		TaskNo: c.taskNo, Kind: request.Kind, AttemptNo: 1,
	}
	if err := hooks.Prepare(ctx, record); err != nil {
		if hooks.Rollback != nil {
			return "", errors.Join(err, hooks.Rollback(context.WithoutCancel(ctx), record))
		}
		return "", err
	}
	return c.taskNo, nil
}

type fakeExecutor struct {
	spec   agent.ExecutorSpec
	output string
}

func (e fakeExecutor) Spec() agent.ExecutorSpec {
	return e.spec
}

func (e fakeExecutor) Execute(ctx context.Context, request agent.ExecutionRequest) (agent.ExecutionResult, error) {
	if request.EventSink == nil {
		return agent.ExecutionResult{}, errors.New("event sink is missing")
	}
	err := request.EventSink.Emit(ctx, agent.ExecutionEvent{
		Type:    "message.delta",
		Payload: json.RawMessage("{\"text\":\"working\"}"),
	})
	if err != nil {
		return agent.ExecutionResult{}, err
	}
	return agent.ExecutionResult{Output: e.output}, nil
}

func newTestService(t *testing.T) (*RunService, *memoryRunRepository, *memoryTaskCenter) {
	t.Helper()
	repository := newMemoryRunRepository()
	executors := agent.NewExecutorRegistry()
	err := executors.Register(fakeExecutor{
		spec: agent.ExecutorSpec{
			Key: "provider.test", Version: "1", Description: "Test executor",
			Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
			DefaultTimeoutMillis: 1000, MaxTimeoutMillis: 5000,
		},
		output: "finished",
	})
	if err != nil {
		t.Fatal(err)
	}
	center := &memoryTaskCenter{taskNo: "task-1"}
	service, err := NewRunService(repository, executors, center)
	if err != nil {
		t.Fatal(err)
	}
	return service, repository, center
}

func TestSubmitCreatesRunEventAndTaskLinkBeforeEnqueue(t *testing.T) {
	service, repository, center := newTestService(t)
	submission, err := service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-1", SessionID: "session-1",
		Prompt: "Build the experience", InitiatorKind: agent.EventActorHuman, InitiatorID: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if submission.TaskNo != "task-1" || submission.RunID == "" {
		t.Fatalf("submission = %+v", submission)
	}
	if center.handler.Kind != AgentRunTaskKind || center.handler.Retryable {
		t.Fatalf("handler registration = %+v", center.handler)
	}
	if want := "sitecreator:project:project-1:session:session-1"; center.lastSubmit.MutexKey != want {
		t.Fatalf("Task Center mutex key = %q, want %q", center.lastSubmit.MutexKey, want)
	}
	link, err := repository.GetTaskLinkByTaskNo(context.Background(), submission.TaskNo)
	if err != nil {
		t.Fatal(err)
	}
	if link.Status != agent.AgentTaskPending || link.RunID != submission.RunID || link.AttemptNo != 1 {
		t.Fatalf("task link = %+v", link)
	}
	events, err := repository.ListEventsByCorrelationID(context.Background(), "project-1", "session-1", submission.RunID, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].EventType != "run.requested" {
		t.Fatalf("run request history = %+v", events)
	}
}

func TestRunExecutionPersistsExecutorEventsAndTerminalState(t *testing.T) {
	service, repository, _ := newTestService(t)
	submission, err := service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-1", SessionID: "session-1",
		Prompt: "Build the experience", InitiatorKind: agent.EventActorHuman, InitiatorID: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	err = service.executeTask(context.Background(), easytasks.TaskRecord{
		TaskNo: submission.TaskNo, Kind: AgentRunTaskKind, AttemptNo: 1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	link, err := repository.GetTaskLinkByTaskNo(context.Background(), submission.TaskNo)
	if err != nil {
		t.Fatal(err)
	}
	if link.Status != agent.AgentTaskSucceeded {
		t.Fatalf("TaskLink status = %s, want succeeded", link.Status)
	}
	events, err := repository.ListEventsByCorrelationID(context.Background(), "project-1", "session-1", submission.RunID, 20)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(events))
	for _, event := range events {
		got = append(got, event.EventType)
	}
	want := []string{"run.requested", "message.delta", "run.completed"}
	if len(got) != len(want) {
		t.Fatalf("event types = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event types = %v, want %v", got, want)
		}
	}
}

func TestRunExecutionHonorsCancellation(t *testing.T) {
	service, repository, _ := newTestService(t)
	submission, err := service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-1", SessionID: "session-1",
		Prompt: "Build the experience", InitiatorKind: agent.EventActorHuman, InitiatorID: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = service.executeTask(ctx, easytasks.TaskRecord{
		TaskNo: submission.TaskNo, Kind: AgentRunTaskKind, AttemptNo: 1,
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("execution error = %v, want context.Canceled", err)
	}
	link, err := repository.GetTaskLinkByTaskNo(context.Background(), submission.TaskNo)
	if err != nil {
		t.Fatal(err)
	}
	if link.Status != agent.AgentTaskCancelled {
		t.Fatalf("TaskLink status = %s, want cancelled", link.Status)
	}
}

func TestTaskHandlerRequiresPersistedTaskContext(t *testing.T) {
	service, _, _ := newTestService(t)
	if err := service.handleTask(context.Background(), nil); err == nil {
		t.Fatal("handler must reject a missing persisted task context")
	}
}

func TestRetryCreatesNewRunFromImmutableRequestEvent(t *testing.T) {
	service, repository, center := newTestService(t)
	first, err := service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-1", SessionID: "session-1", Prompt: "original immutable prompt",
		InitiatorKind: agent.EventActorHuman, InitiatorID: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.TransitionTaskLink(context.Background(), "project-1", first.TaskNo,
		agent.AgentTaskPending, agent.AgentTaskFailed); err != nil {
		t.Fatal(err)
	}
	center.taskNo = "task-retry"
	retry, err := service.Retry(context.Background(), RetryRequest{
		ProjectID: "project-1", TaskNo: first.TaskNo,
		InitiatorKind: agent.EventActorHuman, InitiatorID: "user-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if retry.RunID == first.RunID || retry.TaskNo == first.TaskNo {
		t.Fatalf("retry must create a new run and task: first=%+v retry=%+v", first, retry)
	}
	var requested []agent.AgentEvent
	for _, event := range repository.events {
		if event.EventType == "run.requested" && event.CorrelationID == retry.RunID {
			requested = append(requested, event)
		}
	}
	if len(requested) != 1 {
		t.Fatalf("retry run.requested events = %d, want 1", len(requested))
	}
	var payload runRequestPayload
	if err := json.Unmarshal(requested[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Prompt != "original immutable prompt" || requested[0].ActorID != "user-2" {
		t.Fatalf("unexpected retry request event: %+v", requested[0])
	}
}

func TestRetryRejectsActiveOrSucceededLinks(t *testing.T) {
	service, repository, _ := newTestService(t)
	first, err := service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-1", SessionID: "session-1", Prompt: "run",
		InitiatorKind: agent.EventActorHuman, InitiatorID: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Retry(context.Background(), RetryRequest{
		ProjectID: "project-1", TaskNo: first.TaskNo,
		InitiatorKind: agent.EventActorHuman, InitiatorID: "user-1",
	}); !errors.Is(err, agent.ErrConflict) {
		t.Fatalf("retry active link err = %v, want conflict", err)
	}
	if err := repository.TransitionTaskLink(context.Background(), "project-1", first.TaskNo,
		agent.AgentTaskPending, agent.AgentTaskRunning); err != nil {
		t.Fatal(err)
	}
	if err := repository.TransitionTaskLink(context.Background(), "project-1", first.TaskNo,
		agent.AgentTaskRunning, agent.AgentTaskSucceeded); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Retry(context.Background(), RetryRequest{
		ProjectID: "project-1", TaskNo: first.TaskNo,
		InitiatorKind: agent.EventActorHuman, InitiatorID: "user-1",
	}); !errors.Is(err, agent.ErrConflict) {
		t.Fatalf("retry succeeded link err = %v, want conflict", err)
	}
}

func TestLargeModelOutputIsPersistedAsCheckpoint(t *testing.T) {
	repository := newMemoryRunRepository()
	executors := agent.NewExecutorRegistry()
	large := strings.Repeat("large-output-", 6000)
	if err := executors.Register(fakeExecutor{
		spec: agent.ExecutorSpec{
			Key: "provider.test", Version: "1", Description: "Test executor",
			Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
			DefaultTimeoutMillis: 1000, MaxTimeoutMillis: 5000,
		},
		output: large,
	}); err != nil {
		t.Fatal(err)
	}
	center := &memoryTaskCenter{taskNo: "task-large"}
	service, err := NewRunService(repository, executors, center)
	if err != nil {
		t.Fatal(err)
	}
	submission, err := service.Submit(context.Background(), SubmitRequest{
		ProjectID: "project-1", SessionID: "session-1", Prompt: "produce a long result",
		InitiatorKind: agent.EventActorHuman, InitiatorID: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.executeTask(context.Background(), easytasks.TaskRecord{
		TaskNo: submission.TaskNo, Kind: AgentRunTaskKind, AttemptNo: 1,
	}, nil); err != nil {
		t.Fatal(err)
	}
	if len(repository.checkpoints) != 1 {
		t.Fatalf("checkpoints = %d, want 1", len(repository.checkpoints))
	}
	checkpoint := repository.checkpoints[0]
	if checkpoint.Sequence < 1 || !strings.Contains(string(checkpoint.State), large) {
		t.Fatalf("checkpoint does not retain the full model output")
	}
	var terminal map[string]any
	for _, event := range repository.events {
		if event.EventType == "run.completed" {
			if err := json.Unmarshal(event.Payload, &terminal); err != nil {
				t.Fatal(err)
			}
		}
	}
	if terminal["output_checkpoint_id"] != checkpoint.ID {
		t.Fatalf("terminal event does not reference checkpoint: %v", terminal)
	}
	if output, _ := terminal["output"].(string); len(output) > maxRunOutputBytes {
		t.Fatalf("inline terminal output = %d bytes, want <= %d", len(output), maxRunOutputBytes)
	}
}
