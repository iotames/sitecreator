package agentstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/agent"
	_ "modernc.org/sqlite"
)

func openTestStore(t *testing.T) (*db.DB, *Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sitecreator-agent.db")
	database, err := db.Open("sqlite", path, nil)
	if err != nil {
		t.Fatal(err)
	}
	database.EasyDB().GetSqlDB().SetMaxOpenConns(1)
	store, err := New(database)
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = database.Close()
	})
	return database, store, path
}

func createProfileAndSession(t *testing.T, store *Store, executor string) (agent.AgentProfile, agent.AgentSession) {
	t.Helper()
	ctx := context.Background()
	profile := agent.AgentProfile{
		ID: "profile-1", ProjectID: "project-1", Key: "project_lead",
		Role: "Project Lead", ExecutorKey: executor, Status: agent.ProfileActive,
		Config: json.RawMessage(`{"dispatch":"enabled"}`), ConfigVersion: 1,
	}
	if err := store.CreateProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	session := agent.AgentSession{
		ID: "session-1", ProjectID: "project-1", ProfileID: profile.ID,
		ExecutorKey: executor, Status: agent.SessionActive, ContextVersion: 1,
	}
	started := eventDraft("event-session-started", session.ID, "session.started")
	if _, err := store.CreateSession(ctx, session, started); err != nil {
		t.Fatal(err)
	}
	session.LastSequence = 1
	return profile, session
}

func eventDraft(id, sessionID, eventType string) agent.AgentEventDraft {
	return agent.AgentEventDraft{
		ID: id, ProjectID: "project-1", SessionID: sessionID,
		EventType: eventType, SchemaVersion: 1,
		ActorKind: agent.EventActorAgent, ActorID: "agent-project-lead",
		Payload: json.RawMessage(`{"message":"persisted"}`),
	}
}

func TestConcurrentEventAppendAssignsUniqueMonotonicSequences(t *testing.T) {
	_, store, _ := openTestStore(t)
	_, session := createProfileAndSession(t, store, "provider.local")

	const count = 32
	var wg sync.WaitGroup
	errs := make(chan error, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := store.AppendEvent(context.Background(), eventDraft(
				fmt.Sprintf("event-%02d", i), session.ID, "message.received"))
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("AppendEvent: %v", err)
	}
	if t.Failed() {
		return
	}

	events, err := store.ListEvents(context.Background(), session.ProjectID, session.ID, 0, count+1)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != count+1 {
		t.Fatalf("event count = %d, want %d", len(events), count+1)
	}
	for i, event := range events {
		want := int64(i + 1)
		if event.Sequence != want {
			t.Fatalf("event sequence[%d] = %d, want %d", i, event.Sequence, want)
		}
	}
	gotSession, err := store.GetSession(context.Background(), session.ProjectID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotSession.LastSequence != count+1 {
		t.Fatalf("last sequence = %d, want %d", gotSession.LastSequence, count+1)
	}
}

func TestCheckpointAndEventHistorySurviveDatabaseRestart(t *testing.T) {
	database, store, path := openTestStore(t)
	_, session := createProfileAndSession(t, store, "provider.local")
	for _, draft := range []agent.AgentEventDraft{
		eventDraft("event-1", session.ID, "message.received"),
		eventDraft("event-2", session.ID, "message.received"),
	} {
		if _, err := store.AppendEvent(context.Background(), draft); err != nil {
			t.Fatal(err)
		}
	}
	checkpointSession, err := store.GetSession(context.Background(), session.ProjectID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	state, err := json.Marshal(checkpointSession.Projection())
	if err != nil {
		t.Fatal(err)
	}
	checkpoint := agent.AgentCheckpoint{
		ID: "checkpoint-1", ProjectID: session.ProjectID, SessionID: session.ID,
		Sequence: checkpointSession.LastSequence, SchemaVersion: 1,
		Summary: "Initial request captured", State: state,
	}
	if err := store.SaveCheckpoint(context.Background(), checkpoint); err != nil {
		t.Fatal(err)
	}
	if _, err := store.TransitionSession(
		context.Background(), session.ProjectID, session.ID,
		agent.SessionActive, agent.SessionCompleted, "recovered completion",
		eventDraft("event-completed", session.ID, "session.completed"),
	); err != nil {
		t.Fatal(err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := db.Open("sqlite", path, nil)
	if err != nil {
		t.Fatal(err)
	}
	reopened.EasyDB().GetSqlDB().SetMaxOpenConns(1)
	recovered, err := New(reopened)
	if err != nil {
		_ = reopened.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reopened.Close(); err != nil {
			t.Errorf("close reopened database: %v", err)
		}
	})

	gotSession, err := recovered.GetSession(context.Background(), session.ProjectID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotSession.LastSequence != 4 || gotSession.ExecutorKey != "provider.local" || gotSession.Status != agent.SessionCompleted {
		t.Fatalf("recovered session = %+v", gotSession)
	}
	events, err := recovered.ListEvents(context.Background(), session.ProjectID, session.ID, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 4 || events[3].Sequence != 4 {
		t.Fatalf("recovered events = %+v", events)
	}
	gotCheckpoint, err := recovered.GetLatestCheckpoint(context.Background(), session.ProjectID, session.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if gotCheckpoint.Sequence != 3 || gotCheckpoint.Summary != checkpoint.Summary ||
		string(gotCheckpoint.State) != string(checkpoint.State) {
		t.Fatalf("recovered checkpoint = %+v", gotCheckpoint)
	}
	afterCheckpoint, err := recovered.ListEvents(context.Background(), session.ProjectID, session.ID, gotCheckpoint.Sequence, 10)
	if err != nil {
		t.Fatal(err)
	}
	rebuilt, err := agent.ReplaySession(&gotCheckpoint, afterCheckpoint)
	if err != nil {
		t.Fatal(err)
	}
	if rebuilt.Status != agent.SessionCompleted || rebuilt.LastSequence != 4 || rebuilt.ExecutorKey != "provider.local" {
		t.Fatalf("replayed projection = %+v", rebuilt)
	}
	fullReplay, err := agent.ReplaySession(nil, events)
	if err != nil {
		t.Fatal(err)
	}
	if fullReplay.Status != rebuilt.Status || fullReplay.LastSequence != rebuilt.LastSequence ||
		fullReplay.ProfileID != rebuilt.ProfileID {
		t.Fatalf("full replay = %+v, checkpoint replay = %+v", fullReplay, rebuilt)
	}
}

func TestHandoffPersistsContextAndChangesExecutorAtomically(t *testing.T) {
	_, store, _ := openTestStore(t)
	_, session := createProfileAndSession(t, store, "provider.local")
	handoff := agent.AgentHandoff{
		ID: "handoff-1", ProjectID: session.ProjectID, SessionID: session.ID,
		FromExecutor: "provider.local", ToExecutor: "provider.remote",
		Reason: "Local context window exhausted", ActorKind: agent.EventActorAgent,
		ActorID: "agent-project-lead",
		Context: agent.HandoffContext{
			Goal:              "Complete Jianye textile experience",
			CurrentStatus:     "Discovery and blueprint completed",
			CompletedWork:     []string{"Reference audit", "Sitemap draft"},
			RemainingWork:     []string{"Product inventory", "Inquiry workflow"},
			Artifacts:         []agent.HandoffArtifact{{Path: "docs/case-studies/jianye-textiles/EXPERIENCE_BLUEPRINT.json"}},
			Decisions:         []string{"Keep catalog and commerce separate"},
			Blockers:          []string{"Confirm fabric weight unit"},
			LastVerifiedTests: []string{"go test ./..."},
		},
	}
	created, requestedEvent, err := store.CreateHandoff(context.Background(), handoff)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != agent.HandoffPending || requestedEvent.Sequence != 2 {
		t.Fatalf("created handoff/event = %+v / %+v", created, requestedEvent)
	}
	waiting, err := store.GetSession(context.Background(), session.ProjectID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if waiting.Status != agent.SessionWaiting || waiting.ExecutorKey != "provider.local" {
		t.Fatalf("session after request = %+v", waiting)
	}

	completed, completedEvent, err := store.CompleteHandoff(context.Background(), session.ProjectID, handoff.ID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != agent.HandoffCompleted || completed.CompletedAt == nil {
		t.Fatalf("completed handoff = %+v", completed)
	}
	if completedEvent.EventType != "handoff.completed" || completedEvent.Sequence != 3 {
		t.Fatalf("completed event = %+v", completedEvent)
	}
	active, err := store.GetSession(context.Background(), session.ProjectID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if active.Status != agent.SessionActive || active.ExecutorKey != "provider.remote" || active.ContextVersion != 2 {
		t.Fatalf("session after completion = %+v", active)
	}
	history, err := store.ListHandoffs(context.Background(), session.ProjectID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].Context.Goal != handoff.Context.Goal ||
		len(history[0].Context.RemainingWork) != 2 {
		t.Fatalf("handoff history = %+v", history)
	}
	events, err := store.ListEvents(context.Background(), session.ProjectID, session.ID, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	rebuilt, err := agent.ReplaySession(nil, events)
	if err != nil {
		t.Fatal(err)
	}
	if rebuilt.ExecutorKey != "provider.remote" || rebuilt.Status != agent.SessionActive ||
		rebuilt.ContextVersion != 2 || rebuilt.LastSequence != 3 {
		t.Fatalf("replayed handoff projection = %+v", rebuilt)
	}
}

func TestRepositoryEnforcesProjectScopeAndCheckpointMonotonicity(t *testing.T) {
	_, store, _ := openTestStore(t)
	_, session := createProfileAndSession(t, store, "provider.local")
	if _, err := store.GetSession(context.Background(), "another-project", session.ID); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("cross-project GetSession error = %v, want ErrNotFound", err)
	}
	if _, err := store.AppendEvent(context.Background(), eventDraft("event-1", session.ID, "session.started")); err != nil {
		t.Fatal(err)
	}
	future := agent.AgentCheckpoint{
		ID: "checkpoint-future", ProjectID: session.ProjectID, SessionID: session.ID,
		Sequence: 3, SchemaVersion: 1, State: json.RawMessage(`{}`),
	}
	if err := store.SaveCheckpoint(context.Background(), future); !errors.Is(err, agent.ErrConflict) {
		t.Fatalf("future checkpoint error = %v, want ErrConflict", err)
	}
	first := agent.AgentCheckpoint{
		ID: "checkpoint-1", ProjectID: session.ProjectID, SessionID: session.ID,
		Sequence: 2, SchemaVersion: 1, State: json.RawMessage(`{}`),
	}
	if err := store.SaveCheckpoint(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	duplicate := first
	duplicate.ID = "checkpoint-duplicate"
	if err := store.SaveCheckpoint(context.Background(), duplicate); !errors.Is(err, agent.ErrConflict) {
		t.Fatalf("duplicate checkpoint error = %v, want ErrConflict", err)
	}
}

func TestSessionLifecycleUpdateAndEventAreAtomic(t *testing.T) {
	_, store, _ := openTestStore(t)
	_, session := createProfileAndSession(t, store, "provider.local")

	duplicateEvent := eventDraft("event-session-started", session.ID, "session.completed")
	if _, err := store.TransitionSession(
		context.Background(), session.ProjectID, session.ID,
		agent.SessionActive, agent.SessionCompleted, "finished", duplicateEvent,
	); err == nil {
		t.Fatal("duplicate event id must abort the session transition")
	}
	unchanged, err := store.GetSession(context.Background(), session.ProjectID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Status != agent.SessionActive || unchanged.LastSequence != 1 {
		t.Fatalf("failed transaction changed session: %+v", unchanged)
	}

	completedEvent := eventDraft("event-session-completed", session.ID, "session.completed")
	saved, err := store.TransitionSession(
		context.Background(), session.ProjectID, session.ID,
		agent.SessionActive, agent.SessionCompleted, "finished", completedEvent,
	)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Sequence != 2 {
		t.Fatalf("completion sequence = %d, want 2", saved.Sequence)
	}
	completed, err := store.GetSession(context.Background(), session.ProjectID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != agent.SessionCompleted || completed.LastSequence != 2 {
		t.Fatalf("completed session = %+v", completed)
	}
}

func toolExecutionRecord(id, key, inputHash string) agent.ToolExecutionRecord {
	return agent.ToolExecutionRecord{
		ID: id, ProjectID: "project-1", SessionID: "session-1", RunID: "run-1",
		ActorKind: agent.EventActorAgent, ActorID: "agent-lead",
		ToolName: "site.project.inspect", ToolVersion: "1.0.0",
		Effect: agent.EffectRead, IdempotencyKey: key, InputHash: inputHash, ActionDigest: "action-digest",
		Status: agent.ToolExecutionPending,
	}
}

func TestToolExecutionReservationAndResultReplay(t *testing.T) {
	_, store, _ := openTestStore(t)
	createProfileAndSession(t, store, "provider.local")

	first, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-1", "idem-key-0001", "input-hash-a"))
	if err != nil || !reserved {
		t.Fatalf("first reservation = (%+v, %v, %v)", first, reserved, err)
	}
	existing, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-2", "idem-key-0001", "input-hash-a"))
	if err != nil || reserved {
		t.Fatalf("duplicate reservation = (%+v, %v, %v)", existing, reserved, err)
	}
	if existing.ID != first.ID || existing.Status != agent.ToolExecutionPending {
		t.Fatalf("duplicate returned wrong execution: %+v", existing)
	}
	if err := store.CompleteToolExecution(context.Background(), "project-1", first.ID,
		[]byte("{\"ok\":true}"), "result-hash", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	replayed, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-3", "idem-key-0001", "input-hash-a"))
	if err != nil || reserved {
		t.Fatalf("completed replay reservation = (%+v, %v, %v)", replayed, reserved, err)
	}
	if replayed.Status != agent.ToolExecutionSucceeded || string(replayed.ResultJSON) != "{\"ok\":true}" {
		t.Fatalf("completed record is not replayable: %+v", replayed)
	}
	conflicting, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-4", "idem-key-0001", "different-input"))
	if err != nil || reserved || conflicting.ID != first.ID || conflicting.InputHash == "different-input" {
		t.Fatalf("mismatched duplicate = (%+v, %v, %v)", conflicting, reserved, err)
	}
}

func TestToolExecutionSensitiveOutputIsNotStored(t *testing.T) {
	_, store, _ := openTestStore(t)
	createProfileAndSession(t, store, "provider.local")
	record, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-sensitive", "idem-key-secret", "input-hash"))
	if err != nil || !reserved {
		t.Fatalf("ReserveToolExecution = (%+v, %v, %v)", record, reserved, err)
	}
	if err := store.CompleteToolExecution(context.Background(), "project-1", record.ID, nil, "digest-only", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	got, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-retry", "idem-key-secret", "input-hash"))
	if err != nil || reserved {
		t.Fatalf("replay reservation = (%+v, %v, %v)", got, reserved, err)
	}
	if got.Status != agent.ToolExecutionSucceeded || len(got.ResultJSON) != 0 || got.ResultDigest != "digest-only" {
		t.Fatalf("sensitive result storage = %+v", got)
	}
}

func TestToolExecutionOutcomeTransitionsAndPolicyAudit(t *testing.T) {
	_, store, _ := openTestStore(t)
	createProfileAndSession(t, store, "provider.local")
	record, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-denied", "idem-key-denied", "input-hash"))
	if err != nil || !reserved {
		t.Fatalf("ReserveToolExecution = (%+v, %v, %v)", record, reserved, err)
	}
	decision := agent.ToolPolicyDecisionRecord{
		ID: "policy-denied", ExecutionID: record.ID, ProjectID: record.ProjectID,
		SessionID: record.SessionID, ActorKind: record.ActorKind, ActorID: record.ActorID,
		ToolName: record.ToolName, ToolVersion: record.ToolVersion,
		InputHash: record.InputHash, ActionDigest: "action-digest",
		Allowed: false, ApprovalRequired: false, PolicyVersion: "policy-v1",
		ReasonCode: "NOT_ALLOWED", Reason: "project policy denied operation",
	}
	if err := store.RecordToolPolicyDecision(context.Background(), decision); err != nil {
		t.Fatal(err)
	}
	if err := store.FinishToolExecution(context.Background(), record.ProjectID, record.ID,
		agent.ToolExecutionDenied, "POLICY_DENIED", "not allowed", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := store.FinishToolExecution(context.Background(), record.ProjectID, record.ID,
		agent.ToolExecutionSucceeded, "", "", time.Now().UTC()); err == nil {
		t.Fatal("terminal execution must not transition again")
	}
	var allowed, approvalRequired int
	var reasonCode string
	row, err := store.db.QueryRowContext(context.Background(),
		"SELECT allowed, approval_required, reason_code FROM sc_tool_policy_decision WHERE execution_id = ?",
		record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := row.Scan(&allowed, &approvalRequired, &reasonCode); err != nil {
		t.Fatal(err)
	}
	if allowed != 0 || approvalRequired != 0 || reasonCode != "NOT_ALLOWED" {
		t.Fatalf("policy decision audit = %d/%d/%q", allowed, approvalRequired, reasonCode)
	}
}

func TestToolExecutionApprovalCanResumeExactlyOnce(t *testing.T) {
	_, store, _ := openTestStore(t)
	createProfileAndSession(t, store, "provider.local")
	record, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-approval", "idem-key-approval", "input-hash"))
	if err != nil || !reserved {
		t.Fatalf("ReserveToolExecution = (%+v, %v, %v)", record, reserved, err)
	}
	if err := store.FinishToolExecution(context.Background(), record.ProjectID, record.ID,
		agent.ToolExecutionApprovalRequired, "APPROVAL_REQUIRED", "awaiting approval", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	resumed, err := store.ResumeToolExecution(context.Background(), record.ProjectID, record.ID)
	if err != nil || !resumed {
		t.Fatalf("first ResumeToolExecution = (%v, %v)", resumed, err)
	}
	resumed, err = store.ResumeToolExecution(context.Background(), record.ProjectID, record.ID)
	if err != nil || resumed {
		t.Fatalf("second ResumeToolExecution = (%v, %v), want false", resumed, err)
	}
	existing, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-duplicate", "idem-key-approval", "input-hash"))
	if err != nil || reserved || existing.Status != agent.ToolExecutionPending {
		t.Fatalf("resumed reservation = (%+v, %v, %v)", existing, reserved, err)
	}
}

func TestToolExecutionAndPolicyAuditCannotCrossProjectScope(t *testing.T) {
	_, store, _ := openTestStore(t)
	createProfileAndSession(t, store, "provider.local")

	wrongProject := toolExecutionRecord("tool-wrong-project", "idem-key-wrong-project", "input-hash")
	wrongProject.ProjectID = "another-project"
	if _, _, err := store.ReserveToolExecution(context.Background(), wrongProject); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("cross-project reservation error = %v, want ErrNotFound", err)
	}

	record, reserved, err := store.ReserveToolExecution(context.Background(), toolExecutionRecord("tool-scope", "idem-key-scope", "input-hash"))
	if err != nil || !reserved {
		t.Fatalf("ReserveToolExecution = (%+v, %v, %v)", record, reserved, err)
	}
	decision := agent.ToolPolicyDecisionRecord{
		ID: "policy-scope-mismatch", ExecutionID: record.ID, ProjectID: record.ProjectID,
		SessionID: "another-session", ActorKind: record.ActorKind, ActorID: record.ActorID,
		ToolName: record.ToolName, ToolVersion: record.ToolVersion,
		InputHash: record.InputHash, ActionDigest: "action-digest", Allowed: true,
	}
	if err := store.RecordToolPolicyDecision(context.Background(), decision); !errors.Is(err, agent.ErrConflict) {
		t.Fatalf("mismatched policy audit error = %v, want ErrConflict", err)
	}
	var count int
	row, err := store.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM sc_tool_policy_decision WHERE id = ?", decision.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := row.Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("mismatched policy decision inserted %d rows", count)
	}
}

func TestAgentTaskLinkEnforcesOneActiveTaskPerSession(t *testing.T) {
	_, store, _ := openTestStore(t)
	_, session := createProfileAndSession(t, store, "provider.local")

	first := agent.AgentTaskLink{
		TaskNo: "SC-TASK-1", ProjectID: session.ProjectID, SessionID: session.ID,
		RunID: "run-1", TaskKind: "sitecreator_agent_session", AttemptNo: 1,
	}
	if err := store.CreateTaskLink(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	second := first
	second.ID = "tasklink-2"
	second.TaskNo = "SC-TASK-2"
	second.RunID = "run-2"
	if err := store.CreateTaskLink(context.Background(), second); !errors.Is(err, agent.ErrConflict) {
		t.Fatalf("second active task link error = %v, want ErrConflict", err)
	}

	got, err := store.GetTaskLinkByTaskNo(context.Background(), first.TaskNo)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != agent.AgentTaskPending || got.SessionID != session.ID || got.RunID != first.RunID {
		t.Fatalf("task link = %+v", got)
	}
	if err := store.TransitionTaskLink(context.Background(), session.ProjectID, first.TaskNo, agent.AgentTaskPending, agent.AgentTaskRunning); err != nil {
		t.Fatal(err)
	}
	if err := store.TransitionTaskLink(context.Background(), session.ProjectID, first.TaskNo, agent.AgentTaskRunning, agent.AgentTaskSucceeded); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateTaskLink(context.Background(), second); err != nil {
		t.Fatalf("new task should be allowed after prior terminal state: %v", err)
	}
}

func TestAgentTaskLinkRecoversInterruptedTasksAndWritesEvents(t *testing.T) {
	_, store, _ := openTestStore(t)
	_, session := createProfileAndSession(t, store, "provider.local")
	link := agent.AgentTaskLink{
		TaskNo: "SC-TASK-INTERRUPTED", ProjectID: session.ProjectID, SessionID: session.ID,
		RunID: "run-interrupted", TaskKind: "sitecreator_agent_session", AttemptNo: 1,
	}
	if err := store.CreateTaskLink(context.Background(), link); err != nil {
		t.Fatal(err)
	}
	if err := store.TransitionTaskLink(context.Background(), session.ProjectID, link.TaskNo, agent.AgentTaskPending, agent.AgentTaskRunning); err != nil {
		t.Fatal(err)
	}
	recovered, err := store.RecoverInterruptedTaskLinks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(recovered) != 1 || recovered[0].Status != agent.AgentTaskInterrupted {
		t.Fatalf("recovered links = %+v", recovered)
	}
	replayed, err := store.ListEvents(context.Background(), session.ProjectID, session.ID, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(replayed) != 4 || replayed[3].EventType != "task.interrupted" {
		t.Fatalf("task recovery event history = %+v", replayed)
	}
	if _, err := store.GetTaskLinkByTaskNo(context.Background(), link.TaskNo); err != nil {
		t.Fatal(err)
	}
}

func TestListEventsByCorrelationIDReturnsOnlyTheRequestedRun(t *testing.T) {
	_, store, _ := openTestStore(t)
	_, session := createProfileAndSession(t, store, "provider.local")
	first := eventDraft("run-one-1", session.ID, "message.delta")
	first.CorrelationID = "run-one"
	second := eventDraft("run-two-1", session.ID, "message.delta")
	second.CorrelationID = "run-two"
	third := eventDraft("run-one-2", session.ID, "run.completed")
	third.CorrelationID = "run-one"
	for _, draft := range []agent.AgentEventDraft{first, second, third} {
		if _, err := store.AppendEvent(context.Background(), draft); err != nil {
			t.Fatal(err)
		}
	}
	events, err := store.ListEventsByCorrelationID(context.Background(), session.ProjectID, session.ID, "run-one", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("correlated events = %d, want 2: %+v", len(events), events)
	}
	if events[0].ID != "run-one-1" || events[1].ID != "run-one-2" {
		t.Fatalf("correlated event order = [%s, %s]", events[0].ID, events[1].ID)
	}
	otherSessionEvents, err := store.ListEventsByCorrelationID(context.Background(), session.ProjectID, "other-session", "run-one", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(otherSessionEvents) != 0 {
		t.Fatalf("other-session events = %+v, want none", otherSessionEvents)
	}
}
