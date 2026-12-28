package agentchatstore

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/iotames/easyadmin/infra/db"
	_ "modernc.org/sqlite"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	database, err := db.Open("sqlite", filepath.Join(t.TempDir(), "chat.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	database.EasyDB().GetSqlDB().SetMaxOpenConns(1)
	store, err := New(database)
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return store
}

func TestStoreSessionMessageAndRunLifecycle(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)

	session, err := store.CreateSession(ctx, Session{ProjectKey: "demo", CreatedBy: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if session.ID == "" || session.Title != "新的对话" {
		t.Fatalf("unexpected session: %#v", session)
	}
	if _, err := store.AppendMessage(ctx, Message{SessionID: session.ID, Role: RoleUser, Content: "把首页标题改成你好"}); err != nil {
		t.Fatal(err)
	}
	run, err := store.CreateRun(ctx, Run{SessionID: session.ID, Prompt: "把首页标题改成你好", CreatedBy: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != RunRunning {
		t.Fatalf("status = %q", run.Status)
	}
	if err := store.UpdateRunProgress(ctx, run.ID, "thread-1", []RunEvent{{Kind: "info", Text: "开始"}}); err != nil {
		t.Fatal(err)
	}
	run.Status = RunSucceeded
	run.Reply = "已完成"
	run.Events = append(run.Events, RunEvent{Kind: "message", Text: "已完成"})
	run.Changes = []FileChange{{Path: "templates/index.html", Action: "modify", Size: 12}}
	run.RollbackReady = true
	if err := store.FinishRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendMessage(ctx, Message{SessionID: session.ID, Role: RoleAssistant, Content: "已完成", RunID: run.ID}); err != nil {
		t.Fatal(err)
	}

	messages, err := store.ListMessages(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[0].Seq != 1 || messages[1].Seq != 2 {
		t.Fatalf("unexpected messages: %#v", messages)
	}
	if messages[1].RunID != run.ID {
		t.Fatalf("assistant message run id = %q", messages[1].RunID)
	}

	loaded, err := store.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != RunSucceeded || loaded.Reply != "已完成" || loaded.ThreadID != "thread-1" {
		t.Fatalf("unexpected run: %#v", loaded)
	}
	if len(loaded.Changes) != 1 || loaded.Changes[0].Action != "modify" || !loaded.RollbackReady {
		t.Fatalf("unexpected changes/rollback: %#v", loaded)
	}
	if string(loaded.Context) != "{}" && len(loaded.Context) == 0 {
		t.Fatalf("context = %s", string(loaded.Context))
	}

	runs, err := store.ListRuns(ctx, session.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].ID != run.ID {
		t.Fatalf("unexpected runs: %#v", runs)
	}

	sessions, err := store.ListSessions(ctx, "demo", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].MessageCount != 2 || sessions[0].LastRole != RoleAssistant {
		t.Fatalf("unexpected sessions: %#v", sessions)
	}
	if sessions[0].LastMessage != "已完成" {
		t.Fatalf("last message = %q", sessions[0].LastMessage)
	}

	if _, err := store.GetSession(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
	if _, err := store.GetRun(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestStoreFailInterruptedRuns(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	session, err := store.CreateSession(ctx, Session{ProjectKey: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	run, err := store.CreateRun(ctx, Run{SessionID: session.ID, Prompt: "x", Context: json.RawMessage(`{"route":"/"}`)})
	if err != nil {
		t.Fatal(err)
	}
	count, err := store.FailInterruptedRuns(ctx, "服务重启，运行已中断")
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	loaded, err := store.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != RunFailed || loaded.Error == "" || loaded.FinishedAt.IsZero() {
		t.Fatalf("interrupted run not marked failed: %#v", loaded)
	}
	if string(loaded.Context) != `{"route":"/ "}` && string(loaded.Context) != `{"route":"/"}` {
		t.Fatalf("context = %s", string(loaded.Context))
	}
}
