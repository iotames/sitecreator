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

type runRequestPayload struct {
	Prompt      string `json:"prompt"`
	InitiatorID string `json:"initiator_id"`
}

// NewRunService registers one provider-neutral Agent run handler. EasyAdmin owns
// scheduling and persistence of the generic task; SiteCreator owns the run lifecycle.
func NewRunService(repository RunRepository, executors *agent.ExecutorRegistry, center TaskCenter) (*RunService, error) {
	if repository == nil || executors == nil || center == nil {
		return nil, fmt.Errorf("factory tasks: repository, executor registry and Task Center are required")
	}

	service := &RunService{
		repository: repository,
		executors:  executors,
		center:     center,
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
		return s.finish(ctx, link, agent.AgentTaskCancelled, "run.cancelled", "", "CANCELLED", err)
	}

	lease, err := s.executors.Acquire(ctx, session.ExecutorKey)
	if err != nil {
		return s.finish(ctx, link, agent.AgentTaskFailed, "run.failed", "", "EXECUTOR_UNAVAILABLE", err)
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

	result, runErr := lease.Run(ctx, agent.ExecutionRequest{
		RunID:     link.RunID,
		ProjectID: link.ProjectID,
		SessionID: link.SessionID,
		TaskID:    link.TaskNo,
		Input:     request.Prompt,
		EventSink: sink,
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
		return s.finish(ctx, link, next, eventType, "", code, runErr)
	}

	return s.finish(
		ctx, link, agent.AgentTaskSucceeded,
		"run.completed", truncateText(result.Output, maxRunOutputBytes), "", nil,
	)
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
	return s.finish(ctx, link, next, eventType, "", code, cause)
}

func (s *RunService) finish(
	ctx context.Context,
	link agent.AgentTaskLink,
	next agent.AgentTaskLinkStatus,
	eventType string,
	output string,
	errorCode string,
	cause error,
) error {
	payload, err := json.Marshal(map[string]string{
		"task_no":    link.TaskNo,
		"run_id":     link.RunID,
		"status":     string(next),
		"output":     output,
		"error_code": errorCode,
	})
	if err != nil {
		return errors.Join(cause, fmt.Errorf("encode terminal Agent event: %w", err))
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
