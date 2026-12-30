// Package agenttask adapts SiteCreator Agent runs to EasyAdmin's durable Task Center.
package agenttask

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	easytasks "github.com/iotames/easyadmin/infra/tasks"
	"github.com/iotames/sitecreator/internal/tooldispatch"
	"github.com/iotames/sitecreator/lib/agent"
)

const (
	AgentRunTaskKind  = "sitecreator_agent_run"
	maxRunPromptBytes = 64 * 1024
	maxRunOutputBytes = 64 * 1024
)

// RunRepository is the narrow persistence port needed by the asynchronous Agent runner.
type RunRepository interface {
	GetProfile(context.Context, string, string) (agent.AgentProfile, error)
	GetSession(context.Context, string, string) (agent.AgentSession, error)
	AppendEvent(context.Context, agent.AgentEventDraft) (agent.AgentEvent, error)
	ListEventsByCorrelationID(context.Context, string, string, string, int) ([]agent.AgentEvent, error)
	CreateTaskLink(context.Context, agent.AgentTaskLink) error
	GetTaskLinkByTaskNo(context.Context, string) (agent.AgentTaskLink, error)
	TransitionTaskLink(context.Context, string, string, agent.AgentTaskLinkStatus, agent.AgentTaskLinkStatus) error
	SaveCheckpoint(context.Context, agent.AgentCheckpoint) error
}

// TaskCenter is the part of EasyAdmin's durable task API used by SiteCreator.
type TaskCenter interface {
	RegisterHandler(easytasks.Handler) error
	SubmitWithHooks(context.Context, easytasks.SubmitReq, easytasks.SubmitHooks) (string, error)
}

type RunService struct {
	repository RunRepository
	executors  *agent.ExecutorRegistry
	center     TaskCenter
	dispatcher *tooldispatch.Dispatcher
}

// Option configures optional run-service capabilities without changing the required ports.
type Option func(*RunService)

// WithToolDispatcher governs every tool call an executor makes through the single
// central dispatcher bound to the run's trusted platform scope.
func WithToolDispatcher(dispatcher *tooldispatch.Dispatcher) Option {
	return func(s *RunService) { s.dispatcher = dispatcher }
}

type SubmitRequest struct {
	ProjectID     string
	SessionID     string
	Prompt        string
	InitiatorKind agent.EventActorKind
	InitiatorID   string
}

type Submission struct {
	TaskNo string
	RunID  string
}

// RetryRequest asks the application service to start a new run for a terminal
// failed, cancelled or interrupted TaskLink. The original prompt is immutable and
// is copied from the persisted run.requested event; callers cannot rewrite it.
type RetryRequest struct {
	ProjectID     string
	TaskNo        string
	InitiatorKind agent.EventActorKind
	InitiatorID   string
}

type runRequestPayload struct {
	Prompt      string `json:"prompt"`
	InitiatorID string `json:"initiator_id"`
}

// NewRunService registers one provider-neutral Agent run handler. EasyAdmin owns
// scheduling and persistence of the generic task; SiteCreator owns the run lifecycle.
func NewRunService(repository RunRepository, executors *agent.ExecutorRegistry, center TaskCenter, options ...Option) (*RunService, error) {
	if repository == nil || executors == nil || center == nil {
		return nil, fmt.Errorf("factory tasks: repository, executor registry and Task Center are required")
	}

	service := &RunService{
		repository: repository,
		executors:  executors,
		center:     center,
	}
	for _, option := range options {
		if option != nil {
			option(service)
		}
	}
	err := center.RegisterHandler(easytasks.Handler{
		Kind:  AgentRunTaskKind,
		Title: "SiteCreator Agent run",
		// Generic retry is disabled until the application retry path can atomically
		// create a new TaskLink and bind a new run request.
		Retryable: false,
		Run:       service.handleTask,
	})
	if err != nil {
		return nil, fmt.Errorf("factory tasks: register Agent run handler: %w", err)
	}
	return service, nil
}

// Submit persists the request event before creating the generic task. SubmitWithHooks
// then creates the Agent TaskLink before EasyAdmin allows the worker to start.
func (s *RunService) Submit(ctx context.Context, request SubmitRequest) (Submission, error) {
	if s == nil || s.repository == nil || s.executors == nil || s.center == nil {
		return Submission{}, fmt.Errorf("factory tasks: Agent run service is not initialized")
	}
	if ctx == nil {
		return Submission{}, fmt.Errorf("factory tasks: submit requires context")
	}
	if err := ctx.Err(); err != nil {
		return Submission{}, err
	}

	request.ProjectID = strings.TrimSpace(request.ProjectID)
	request.SessionID = strings.TrimSpace(request.SessionID)
	request.InitiatorID = strings.TrimSpace(request.InitiatorID)
	if request.ProjectID == "" || request.SessionID == "" || request.InitiatorID == "" {
		return Submission{}, fmt.Errorf("factory tasks: project, session and initiator are required")
	}
	if strings.TrimSpace(request.Prompt) == "" {
		return Submission{}, fmt.Errorf("factory tasks: prompt cannot be empty")
	}
	if len(request.Prompt) > maxRunPromptBytes {
		return Submission{}, fmt.Errorf("factory tasks: prompt exceeds %d bytes", maxRunPromptBytes)
	}
	switch request.InitiatorKind {
	case agent.EventActorHuman, agent.EventActorAgent, agent.EventActorSystem:
	default:
		return Submission{}, fmt.Errorf("factory tasks: invalid initiator kind %q", request.InitiatorKind)
	}

	session, err := s.repository.GetSession(ctx, request.ProjectID, request.SessionID)
	if err != nil {
		return Submission{}, fmt.Errorf("factory tasks: load Agent session: %w", err)
	}
	if session.Status != agent.SessionActive {
		return Submission{}, fmt.Errorf("factory tasks: session %q is not active", session.ID)
	}
	profile, err := s.repository.GetProfile(ctx, request.ProjectID, session.ProfileID)
	if err != nil {
		return Submission{}, fmt.Errorf("factory tasks: load Agent profile: %w", err)
	}
	if profile.Status != agent.ProfileActive || profile.ExecutorKey != session.ExecutorKey {
		return Submission{}, fmt.Errorf("factory tasks: session profile is disabled or executor binding is inconsistent")
	}
	if _, ok := s.executors.Lookup(session.ExecutorKey); !ok {
		return Submission{}, fmt.Errorf("factory tasks: executor %q is not registered", session.ExecutorKey)
	}

	runID, err := newRunID()
	if err != nil {
		return Submission{}, err
	}
	payload, err := json.Marshal(map[string]string{
		"prompt":       request.Prompt,
		"initiator_id": request.InitiatorID,
	})
	if err != nil {
		return Submission{}, fmt.Errorf("factory tasks: encode run request: %w", err)
	}
	requestEventID, err := newRunID()
	if err != nil {
		return Submission{}, err
	}
	_, err = s.repository.AppendEvent(ctx, agent.AgentEventDraft{
		ID:            requestEventID,
		ProjectID:     request.ProjectID,
		SessionID:     request.SessionID,
		EventType:     "run.requested",
		SchemaVersion: 1,
		ActorKind:     request.InitiatorKind,
		ActorID:       request.InitiatorID,
		CorrelationID: runID,
		Payload:       payload,
		OccurredAt:    time.Now().UTC(),
	})
	if err != nil {
		return Submission{}, fmt.Errorf("factory tasks: persist run request: %w", err)
	}

	taskNo, submitErr := s.center.SubmitWithHooks(ctx,
		easytasks.SubmitReq{
			Kind:           AgentRunTaskKind,
			CreatedBy:      "sitecreator",
			MutexKey:       "sitecreator:project:" + request.ProjectID + ":session:" + request.SessionID,
			PayloadSummary: "session " + request.SessionID,
		},
		easytasks.SubmitHooks{
			Prepare: func(hookCtx context.Context, record easytasks.TaskRecord) error {
				if record.Kind != AgentRunTaskKind || record.AttemptNo < 1 || record.TaskNo == "" {
					return fmt.Errorf("factory tasks: Task Center returned an invalid pending task record")
				}
				return s.repository.CreateTaskLink(hookCtx, agent.AgentTaskLink{
					TaskNo:    record.TaskNo,
					ProjectID: request.ProjectID,
					SessionID: request.SessionID,
					RunID:     runID,
					TaskKind:  AgentRunTaskKind,
					AttemptNo: record.AttemptNo,
					Status:    agent.AgentTaskPending,
				})
			},
			Rollback: func(hookCtx context.Context, record easytasks.TaskRecord) error {
				link, err := s.repository.GetTaskLinkByTaskNo(hookCtx, record.TaskNo)
				if errors.Is(err, agent.ErrNotFound) {
					return nil
				}
				if err != nil {
					return err
				}
				if link.Status != agent.AgentTaskPending {
					return nil
				}
				return s.repository.TransitionTaskLink(
					hookCtx,
					link.ProjectID,
					link.TaskNo,
					agent.AgentTaskPending,
					agent.AgentTaskFailed,
				)
			},
		},
	)
	if submitErr != nil {
		rejectedPayload, _ := json.Marshal(map[string]string{"reason_code": "TASK_SUBMISSION_FAILED"})
		_, auditErr := s.repository.AppendEvent(context.WithoutCancel(ctx), agent.AgentEventDraft{
			ID:            requestEventID + "-rejected",
			ProjectID:     request.ProjectID,
			SessionID:     request.SessionID,
			EventType:     "run.submission_failed",
			SchemaVersion: 1,
			ActorKind:     agent.EventActorSystem,
			ActorID:       "sitecreator",
			CorrelationID: runID,
			Payload:       rejectedPayload,
			OccurredAt:    time.Now().UTC(),
		})
		return Submission{}, errors.Join(
			fmt.Errorf("factory tasks: submit Agent run: %w", submitErr),
			auditErr,
		)
	}

	return Submission{TaskNo: taskNo, RunID: runID}, nil
}

// Retry creates a domain-owned retry: a new run ID, request event, TaskLink and
// EasyAdmin task row. Generic Task Center retry remains disabled for Agent runs.
func (s *RunService) Retry(ctx context.Context, request RetryRequest) (Submission, error) {
	if s == nil || s.repository == nil || s.executors == nil || s.center == nil {
		return Submission{}, fmt.Errorf("factory tasks: Agent run service is not initialized")
	}
	request.ProjectID = strings.TrimSpace(request.ProjectID)
	request.TaskNo = strings.TrimSpace(request.TaskNo)
	request.InitiatorID = strings.TrimSpace(request.InitiatorID)
	if ctx == nil || ctx.Err() != nil {
		if ctx != nil {
			return Submission{}, ctx.Err()
		}
		return Submission{}, fmt.Errorf("factory tasks: retry requires context")
	}
	if request.ProjectID == "" || request.TaskNo == "" || request.InitiatorID == "" {
		return Submission{}, fmt.Errorf("factory tasks: project, task and initiator are required for retry")
	}

	link, err := s.repository.GetTaskLinkByTaskNo(ctx, request.TaskNo)
	if err != nil {
		return Submission{}, fmt.Errorf("factory tasks: load retry TaskLink: %w", err)
	}
	if link.ProjectID != request.ProjectID {
		return Submission{}, fmt.Errorf("factory tasks: %w: retry task belongs to another project", agent.ErrNotFound)
	}
	switch link.Status {
	case agent.AgentTaskFailed, agent.AgentTaskCancelled, agent.AgentTaskInterrupted:
	default:
		return Submission{}, fmt.Errorf("factory tasks: %w: TaskLink status %s is not retryable", agent.ErrConflict, link.Status)
	}

	events, err := s.repository.ListEventsByCorrelationID(ctx, link.ProjectID, link.SessionID, link.RunID, 50)
	if err != nil {
		return Submission{}, fmt.Errorf("factory tasks: load retry run events: %w", err)
	}
	var requestEvent *agent.AgentEvent
	for i := range events {
		if events[i].EventType == "run.requested" {
			requestEvent = &events[i]
			break
		}
	}
	if requestEvent == nil {
		return Submission{}, fmt.Errorf("factory tasks: retry run has no immutable request event")
	}
	var payload runRequestPayload
	if err := json.Unmarshal(requestEvent.Payload, &payload); err != nil || strings.TrimSpace(payload.Prompt) == "" {
		return Submission{}, fmt.Errorf("factory tasks: retry run request payload is invalid")
	}
	return s.Submit(ctx, SubmitRequest{
		ProjectID:     link.ProjectID,
		SessionID:     link.SessionID,
		Prompt:        payload.Prompt,
		InitiatorKind: request.InitiatorKind,
		InitiatorID:   request.InitiatorID,
	})
}

func (s *RunService) handleTask(ctx context.Context, setProgress easytasks.SetProgressFn) error {
	info, ok := easytasks.ContextInfo(ctx)
	if !ok || info.TaskNo == "" || info.Kind != AgentRunTaskKind || info.AttemptNo < 1 {
		return fmt.Errorf("factory tasks: EasyAdmin task context is missing or invalid")
	}
	return s.executeTask(ctx, easytasks.TaskRecord{
		TaskNo:    info.TaskNo,
		Kind:      info.Kind,
		AttemptNo: info.AttemptNo,
	}, setProgress)
}

func (s *RunService) executeTask(ctx context.Context, record easytasks.TaskRecord, setProgress easytasks.SetProgressFn) error {
	if ctx == nil {
		return fmt.Errorf("factory tasks: task execution requires context")
	}
	if record.Kind != AgentRunTaskKind || record.TaskNo == "" || record.AttemptNo < 1 {
		return fmt.Errorf("factory tasks: invalid persisted task identity")
	}

	link, err := s.repository.GetTaskLinkByTaskNo(ctx, record.TaskNo)
	if err != nil {
		return fmt.Errorf("factory tasks: load task link: %w", err)
	}
	if err := link.Validate(); err != nil {
		return err
	}
	if link.TaskKind != record.Kind || link.AttemptNo != record.AttemptNo {
		return fmt.Errorf("factory tasks: task context does not match persisted TaskLink")
	}

	events, err := s.repository.ListEventsByCorrelationID(
		ctx, link.ProjectID, link.SessionID, link.RunID, 20,
	)
	if err != nil {
		return s.failBeforeOrDuringRun(ctx, link, fmt.Errorf("load run request events: %w", err))
	}
	var requestEvent *agent.AgentEvent
	for i := range events {
		if events[i].EventType == "run.requested" {
			if requestEvent != nil {
				return s.failBeforeOrDuringRun(ctx, link, fmt.Errorf("multiple run.requested events share one run ID"))
			}
			requestEvent = &events[i]
		}
	}
	if requestEvent == nil {
		return s.failBeforeOrDuringRun(ctx, link, fmt.Errorf("run.requested event is missing"))
	}
	var request runRequestPayload
	if err := json.Unmarshal(requestEvent.Payload, &request); err != nil || strings.TrimSpace(request.Prompt) == "" || request.InitiatorID == "" || request.InitiatorID != requestEvent.ActorID {
		return s.failBeforeOrDuringRun(ctx, link, fmt.Errorf("run.requested payload is invalid"))
	}

	session, err := s.repository.GetSession(ctx, link.ProjectID, link.SessionID)
	if err != nil {
		return s.failBeforeOrDuringRun(ctx, link, fmt.Errorf("load run session: %w", err))
	}
	profile, err := s.repository.GetProfile(ctx, link.ProjectID, session.ProfileID)
	if err != nil {
		return s.failBeforeOrDuringRun(ctx, link, fmt.Errorf("load run profile: %w", err))
	}
	if session.Status != agent.SessionActive || profile.Status != agent.ProfileActive ||
		session.ExecutorKey == "" || session.ExecutorKey != profile.ExecutorKey {
		return s.failBeforeOrDuringRun(ctx, link, fmt.Errorf("run session/profile is no longer eligible"))
	}

	if err := s.repository.TransitionTaskLink(
		ctx, link.ProjectID, link.TaskNo, agent.AgentTaskPending, agent.AgentTaskRunning,
	); err != nil {
		return fmt.Errorf("factory tasks: mark TaskLink running: %w", err)
	}
	link.Status = agent.AgentTaskRunning
	if setProgress != nil {
		setProgress(&easytasks.Progress{Text: "Agent executor starting"})
	}
	if err := ctx.Err(); err != nil {
		return s.finish(ctx, link, agent.AgentTaskCancelled, "run.cancelled", "", "CANCELLED", err, nil)
	}

	lease, err := s.executors.Acquire(ctx, session.ExecutorKey)
	if err != nil {
		return s.finish(ctx, link, agent.AgentTaskFailed, "run.failed", "", "EXECUTOR_UNAVAILABLE", err, nil)
	}
	sink := &runEventSink{
		repository:  s.repository,
		projectID:   link.ProjectID,
		sessionID:   link.SessionID,
		runID:       link.RunID,
		causationID: requestEvent.ID,
		executorKey: session.ExecutorKey,
	}
	if setProgress != nil {
		setProgress(&easytasks.Progress{Text: "Agent executor running"})
	}

	invoker, err := s.toolInvokerForRun(link, *requestEvent)
	if err != nil {
		return s.failBeforeOrDuringRun(ctx, link, err)
	}
	result, runErr := lease.Run(ctx, agent.ExecutionRequest{
		RunID:       link.RunID,
		ProjectID:   link.ProjectID,
		SessionID:   link.SessionID,
		TaskID:      link.TaskNo,
		Input:       request.Prompt,
		EventSink:   sink,
		ToolInvoker: invoker,
	})
	if runErr != nil {
		next := agent.AgentTaskFailed
		eventType := "run.failed"
		code := "EXECUTION_FAILED"
		if errors.Is(ctx.Err(), context.Canceled) || errors.Is(runErr, context.Canceled) {
			next = agent.AgentTaskCancelled
			eventType = "run.cancelled"
			code = "CANCELLED"
		} else if errors.Is(runErr, context.DeadlineExceeded) {
			eventType = "run.timed_out"
			code = "TIMED_OUT"
		}
		return s.finish(ctx, link, next, eventType, "", code, runErr, nil)
	}

	inlineOutput, resultExtra, resultErr := s.persistRunResult(ctx, link, result.Output)
	if resultErr != nil {
		return s.finish(
			ctx, link, agent.AgentTaskFailed,
			"run.failed", "", "RESULT_STORAGE_FAILED", resultErr, nil,
		)
	}
	return s.finish(
		ctx, link, agent.AgentTaskSucceeded,
		"run.completed", inlineOutput, "", nil, resultExtra,
	)
}

// toolInvokerForRun binds the central dispatcher to the trusted scope of this run.
// System-initiated runs and unconfigured runtimes receive no tool invoker, so
// executors cannot call any capability without the policy boundary.
func (s *RunService) toolInvokerForRun(link agent.AgentTaskLink, requestEvent agent.AgentEvent) (agent.ToolInvoker, error) {
	if s.dispatcher == nil {
		return nil, nil
	}
	switch requestEvent.ActorKind {
	case agent.EventActorHuman, agent.EventActorAgent:
	default:
		return nil, nil
	}
	scope := agent.ToolScope{
		ProjectID: link.ProjectID,
		SessionID: link.SessionID,
		RunID:     link.RunID,
		ActorKind: requestEvent.ActorKind,
		ActorID:   requestEvent.ActorID,
	}
	invoker, err := tooldispatch.NewRunInvoker(s.dispatcher, scope)
	if err != nil {
		return nil, fmt.Errorf("factory tasks: bind run tool scope: %w", err)
	}
	return invoker, nil
}

func (s *RunService) failBeforeOrDuringRun(ctx context.Context, link agent.AgentTaskLink, cause error) error {
	next := agent.AgentTaskFailed
	eventType := "run.failed"
	code := "RUN_REQUEST_INVALID"
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(cause, context.Canceled) {
		next = agent.AgentTaskCancelled
		eventType = "run.cancelled"
		code = "CANCELLED"
	}
	return s.finish(ctx, link, next, eventType, "", code, cause, nil)
}

func (s *RunService) finish(
	ctx context.Context,
	link agent.AgentTaskLink,
	next agent.AgentTaskLinkStatus,
	eventType string,
	output string,
	errorCode string,
	cause error,
	extra map[string]any,
) error {
	payloadMap := map[string]any{
		"task_no":    link.TaskNo,
		"run_id":     link.RunID,
		"status":     string(next),
		"output":     output,
		"error_code": errorCode,
	}
	for key, value := range extra {
		payloadMap[key] = value
	}
	var payload []byte
	for {
		var err error
		payload, err = json.Marshal(payloadMap)
		if err != nil {
			return errors.Join(cause, fmt.Errorf("encode terminal Agent event: %w", err))
		}
		if len(payload) <= agent.MaxAgentEventPayloadBytes {
			break
		}
		current, _ := payloadMap["output"].(string)
		if current == "" {
			return errors.Join(cause, fmt.Errorf("encode terminal Agent event: payload exceeds %d bytes", agent.MaxAgentEventPayloadBytes))
		}
		nextOutput := truncateText(current, len(current)/2)
		if len(nextOutput) >= len(current) {
			nextOutput = current[:len(current)-1]
		}
		payloadMap["output"] = nextOutput
		payloadMap["output_truncated"] = true
	}
	eventID, err := newRunID()
	if err != nil {
		return errors.Join(cause, err)
	}
	_, err = s.repository.AppendEvent(context.WithoutCancel(ctx), agent.AgentEventDraft{
		ID:            eventID,
		ProjectID:     link.ProjectID,
		SessionID:     link.SessionID,
		EventType:     eventType,
		SchemaVersion: 1,
		ActorKind:     agent.EventActorSystem,
		ActorID:       "sitecreator",
		CorrelationID: link.RunID,
		CausationID:   link.RunID,
		Payload:       payload,
		OccurredAt:    time.Now().UTC(),
	})
	if err != nil {
		return errors.Join(cause, fmt.Errorf("persist terminal Agent event: %w", err))
	}
	if err := s.repository.TransitionTaskLink(
		context.WithoutCancel(ctx),
		link.ProjectID,
		link.TaskNo,
		link.Status,
		next,
	); err != nil {
		return errors.Join(cause, fmt.Errorf("persist terminal TaskLink state: %w", err))
	}
	return cause
}

type runEventSink struct {
	repository  RunRepository
	projectID   string
	sessionID   string
	runID       string
	causationID string
	executorKey string
}

func (s *runEventSink) Emit(ctx context.Context, event agent.ExecutionEvent) error {
	if s == nil || s.repository == nil || ctx == nil {
		return fmt.Errorf("factory tasks: execution event sink and context are required")
	}
	payload := event.Payload
	if len(payload) == 0 {
		payload = json.RawMessage("{}")
	}
	if len(payload) > agent.MaxAgentEventPayloadBytes {
		return fmt.Errorf("factory tasks: executor event exceeds %d bytes", agent.MaxAgentEventPayloadBytes)
	}
	eventID, err := newRunID()
	if err != nil {
		return err
	}
	_, err = s.repository.AppendEvent(ctx, agent.AgentEventDraft{
		ID:            eventID,
		ProjectID:     s.projectID,
		SessionID:     s.sessionID,
		EventType:     event.Type,
		SchemaVersion: 1,
		ActorKind:     agent.EventActorAgent,
		ActorID:       "executor:" + s.executorKey,
		CorrelationID: s.runID,
		CausationID:   s.causationID,
		Payload:       payload,
		OccurredAt:    time.Now().UTC(),
	})
	return err
}

type checkpointMeta struct {
	ID        string
	Sequence  int64
	Truncated bool
}

// persistRunResult keeps the terminal event bounded while retaining large model
// output in an immutable session checkpoint tied to the current event sequence.
func (s *RunService) persistRunResult(ctx context.Context, link agent.AgentTaskLink, output string) (string, map[string]any, error) {
	inline := truncateText(output, maxRunOutputBytes)
	if len(output) <= maxRunOutputBytes {
		return inline, nil, nil
	}
	session, err := s.repository.GetSession(ctx, link.ProjectID, link.SessionID)
	if err != nil {
		return "", nil, fmt.Errorf("factory tasks: load session for result checkpoint: %w", err)
	}
	checkpointID, err := newID("ckpt")
	if err != nil {
		return "", nil, err
	}
	checkpointOutput := output
	truncated := false
	var state []byte
	for {
		state, err = json.Marshal(map[string]any{
			"run_id":       link.RunID,
			"output":       checkpointOutput,
			"output_bytes": len(output),
			"truncated":    truncated,
		})
		if err != nil {
			return "", nil, fmt.Errorf("factory tasks: encode result checkpoint: %w", err)
		}
		if len(state) <= agent.MaxAgentCheckpointBytes {
			break
		}
		if len(checkpointOutput) == 0 {
			return "", nil, fmt.Errorf("factory tasks: result checkpoint metadata exceeds %d bytes", agent.MaxAgentCheckpointBytes)
		}
		excess := len(state) - agent.MaxAgentCheckpointBytes
		keep := len(checkpointOutput) - excess - 256
		if keep < 0 {
			keep = 0
		}
		checkpointOutput = truncateText(checkpointOutput, keep)
		truncated = true
	}
	checkpoint := agent.AgentCheckpoint{
		ID:            checkpointID,
		ProjectID:     link.ProjectID,
		SessionID:     link.SessionID,
		Sequence:      session.LastSequence,
		SchemaVersion: 1,
		Summary:       "agent run result " + link.RunID,
		State:         json.RawMessage(state),
		CreatedAt:     time.Now().UTC(),
	}
	if err := s.repository.SaveCheckpoint(ctx, checkpoint); err != nil {
		return "", nil, fmt.Errorf("factory tasks: persist result checkpoint: %w", err)
	}
	meta := checkpointMeta{ID: checkpoint.ID, Sequence: checkpoint.Sequence, Truncated: truncated}
	return inline, map[string]any{
		"output_checkpoint_id":        meta.ID,
		"output_checkpoint_sequence":  meta.Sequence,
		"output_checkpoint_truncated": meta.Truncated,
	}, nil
}

func newID(prefix string) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("factory tasks: generate %s ID: %w", prefix, err)
	}
	return prefix + "_" + hex.EncodeToString(raw[:]), nil
}

func newRunID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("factory tasks: generate run ID: %w", err)
	}
	return "run_" + hex.EncodeToString(raw[:]), nil
}

func truncateText(value string, maxBytes int) string {
	if len(value) <= maxBytes {
		return value
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}
