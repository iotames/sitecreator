package agentpolicy

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/internal/agentstore"
	"github.com/iotames/sitecreator/lib/agent"
	_ "modernc.org/sqlite"
)

func openApprovalEnv(t *testing.T) (*ApprovalService, *agentstore.Store) {
	t.Helper()
	database, err := db.Open("sqlite", filepath.Join(t.TempDir(), "approval.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	database.EasyDB().GetSqlDB().SetMaxOpenConns(1)
	store, err := agentstore.New(database)
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })

	ctx := context.Background()
	profile := agent.AgentProfile{
		ID: "profile-1", ProjectID: "jianye", Key: "project_lead", Role: "Project Lead",
		ExecutorKey: "provider.test", Status: agent.ProfileActive,
		Config: json.RawMessage(`{}`), ConfigVersion: 1,
	}
	if err := store.CreateProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	session := agent.AgentSession{
		ID: "session-1", ProjectID: "jianye", ProfileID: profile.ID,
		ExecutorKey: profile.ExecutorKey, Status: agent.SessionActive, ContextVersion: 1,
	}
	started := agent.AgentEventDraft{
		ID: "evt-started", ProjectID: "jianye", SessionID: session.ID,
		EventType: "session.started", SchemaVersion: 1,
		ActorKind: agent.EventActorHuman, ActorID: "editor", Payload: json.RawMessage(`{}`),
	}
	if _, err := store.CreateSession(ctx, session, started); err != nil {
		t.Fatal(err)
	}

	service, err := NewApprovalService(store)
	if err != nil {
		t.Fatal(err)
	}
	return service, store
}

func approvalScope() agent.ToolScope {
	return agent.ToolScope{
		ProjectID: "jianye", SessionID: "session-1", RunID: "run-1",
		ActorKind: agent.EventActorHuman, ActorID: "editor",
	}
}

func requestAndApprove(t *testing.T, service *ApprovalService, scope agent.ToolScope, spec agent.ToolSpec, actionDigest string) string {
	t.Helper()
	request := ApprovalRequest{
		Scope: scope, Spec: spec, InputHash: "input-hash", ActionDigest: actionDigest,
		RequestedBy: "editor", TTL: time.Hour,
	}
	approval, token, err := service.RequestApproval(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.DecideApproval(context.Background(), scope.ProjectID, approval.ID, agent.EventActorHuman, "reviewer", true); err != nil {
		t.Fatal(err)
	}
	return token
}

func TestApprovalVerifyConsumesTokenOnce(t *testing.T) {
	service, _ := openApprovalEnv(t)
	scope := approvalScope()
	spec := readTool()
	token := requestAndApprove(t, service, scope, spec, "action-digest")

	if err := service.Verify(context.Background(), scope, spec, "action-digest", token); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	err := service.Verify(context.Background(), scope, spec, "action-digest", token)
	if !errors.Is(err, agent.ErrToolApprovalInvalid) {
		t.Fatalf("replay verify error = %v, want ErrToolApprovalInvalid", err)
	}
}

func TestApprovalVerifyRejectsMismatchedActionAndScope(t *testing.T) {
	service, _ := openApprovalEnv(t)
	scope := approvalScope()
	spec := readTool()
	token := requestAndApprove(t, service, scope, spec, "action-digest")

	if err := service.Verify(context.Background(), scope, spec, "other-digest", token); !errors.Is(err, agent.ErrToolApprovalInvalid) {
		t.Fatalf("mismatched digest error = %v", err)
	}
	otherScope := scope
	otherScope.ActorID = "someone-else"
	if err := service.Verify(context.Background(), otherScope, spec, "action-digest", token); !errors.Is(err, agent.ErrToolApprovalInvalid) {
		t.Fatalf("mismatched actor error = %v", err)
	}
	otherRun := scope
	otherRun.RunID = "run-2"
	if err := service.Verify(context.Background(), otherRun, spec, "action-digest", token); !errors.Is(err, agent.ErrToolApprovalInvalid) {
		t.Fatalf("mismatched run error = %v", err)
	}
}

func TestApprovalVerifyRejectsPendingRejectedAndUnknownTokens(t *testing.T) {
	service, _ := openApprovalEnv(t)
	scope := approvalScope()
	spec := readTool()
	ctx := context.Background()

	approval, token, err := service.RequestApproval(ctx, ApprovalRequest{
		Scope: scope, Spec: spec, InputHash: "input-hash", ActionDigest: "action-digest",
		RequestedBy: "editor", TTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Verify(ctx, scope, spec, "action-digest", token); !errors.Is(err, agent.ErrToolApprovalInvalid) {
		t.Fatalf("pending approval must not verify: %v", err)
	}
	if err := service.DecideApproval(ctx, scope.ProjectID, approval.ID, agent.EventActorHuman, "reviewer", false); err != nil {
		t.Fatal(err)
	}
	if err := service.Verify(ctx, scope, spec, "action-digest", token); !errors.Is(err, agent.ErrToolApprovalInvalid) {
		t.Fatalf("rejected approval must not verify: %v", err)
	}
	if err := service.Verify(ctx, scope, spec, "action-digest", "not-a-real-token"); !errors.Is(err, agent.ErrToolApprovalInvalid) {
		t.Fatalf("unknown token error = %v", err)
	}
}

func TestApprovalVerifyRejectsExpiredDecision(t *testing.T) {
	service, _ := openApprovalEnv(t)
	scope := approvalScope()
	spec := readTool()
	token := requestAndApprove(t, service, scope, spec, "action-digest")

	service.now = func() time.Time { return time.Now().UTC().Add(2 * time.Hour) }
	if err := service.Verify(context.Background(), scope, spec, "action-digest", token); !errors.Is(err, agent.ErrToolApprovalInvalid) {
		t.Fatalf("expired approval error = %v", err)
	}
}

func TestApprovalDecisionRequiresHumanApprover(t *testing.T) {
	service, _ := openApprovalEnv(t)
	scope := approvalScope()
	approval, _, err := service.RequestApproval(context.Background(), ApprovalRequest{
		Scope: scope, Spec: readTool(), InputHash: "input-hash", ActionDigest: "action-digest",
		RequestedBy: "editor", TTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.DecideApproval(context.Background(), scope.ProjectID, approval.ID, agent.EventActorAgent, "agent-1", true); err == nil {
		t.Fatal("non-human approver must be rejected")
	}
}

func TestConcurrentVerifyAllowsOnlyOneConsumer(t *testing.T) {
	service, _ := openApprovalEnv(t)
	scope := approvalScope()
	spec := readTool()
	token := requestAndApprove(t, service, scope, spec, "action-digest")

	const workers = 8
	var wg sync.WaitGroup
	results := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- service.Verify(context.Background(), scope, spec, "action-digest", token)
		}()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful verifications = %d, want 1", successes)
	}
}
