package agentchat

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/internal/agentchatstore"
	"github.com/iotames/sitecreator/lib/codexcli"
	"github.com/iotames/sitecreator/lib/rendering"
	_ "modernc.org/sqlite"
)

type fakeRunner struct {
	fn func(ctx context.Context, req codexcli.Request) (codexcli.Result, error)
}

func (f *fakeRunner) Run(ctx context.Context, req codexcli.Request) (codexcli.Result, error) {
	return f.fn(ctx, req)
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newTestService(t *testing.T, runner Runner) (*Service, *agentchatstore.Store, string, string) {
	t.Helper()
	dataDir := t.TempDir()
	siteDir := filepath.Join(dataDir, "sites", "demo")
	writeTestFile(t, filepath.Join(siteDir, "templates", "index.html"), "<html><body>old</body></html>")
	writeTestFile(t, filepath.Join(siteDir, "static", "app.js"), "console.log('old');")
	writeTestFile(t, filepath.Join(siteDir, "runtime-manifest.json"), "{}")
	database, err := db.Open("sqlite", filepath.Join(dataDir, "easyadmin.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	database.EasyDB().GetSqlDB().SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })
	store, err := agentchatstore.New(database)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(database, store, Options{
		DataDir:    dataDir,
		SiteDir:    func() string { return siteDir },
		ProjectKey: func() string { return "demo" },
		BinaryPath: `C:\fake\sitecreator.exe`,
		Timeout:    10 * time.Second,
		Probe: func(context.Context) codexcli.Availability {
			return codexcli.Availability{Available: true, Version: "codex-cli test"}
		},
		Runner: runner,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, store, dataDir, siteDir
}

func waitRun(t *testing.T, store *agentchatstore.Store, runID string) agentchatstore.Run {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		run, err := store.GetRun(context.Background(), runID)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status != agentchatstore.RunRunning {
			return run
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run %s did not finish in time", runID)
	return agentchatstore.Run{}
}

func TestServiceRunRecordsChangesAndRollback(t *testing.T) {
	ctx := context.Background()
	var gotPrompt string
	runner := &fakeRunner{fn: func(_ context.Context, req codexcli.Request) (codexcli.Result, error) {
		gotPrompt = req.Prompt
		if req.WorkDir == "" || req.WorkDir == "." {
			t.Errorf("work dir should be absolute data dir, got %q", req.WorkDir)
		}
		writeTestFile(t, filepath.Join(req.WorkDir, "sites", "demo", "templates", "index.html"), "<html><body>new</body></html>")
		writeTestFile(t, filepath.Join(req.WorkDir, "sites", "demo", "static", "new.css"), "body{}")
		if err := os.Remove(filepath.Join(req.WorkDir, "sites", "demo", "static", "app.js")); err != nil {
			t.Errorf("remove fixture: %v", err)
		}
		req.OnEvent(codexcli.Event{Type: "thread.started", ThreadID: "th-1"})
		req.OnEvent(codexcli.Event{Type: "item.started", ItemType: "command_execution", Command: "echo hi"})
		req.OnEvent(codexcli.Event{Type: "item.completed", ItemType: "command_execution", Command: "echo hi", Output: "hi", ExitCode: intPtr(0)})
		req.OnEvent(codexcli.Event{Type: "item.completed", ItemType: "agent_message", Text: "已把首页改成 new"})
		req.OnEvent(codexcli.Event{Type: "turn.completed", InputTokens: 10, OutputTokens: 5})
		return codexcli.Result{ThreadID: "th-1", FinalMessage: "已把首页改成 new"}, nil
	}}
	svc, store, _, siteDir := newTestService(t, runner)

	session, err := svc.CreateSession(ctx, "demo", "", "admin")
	if err != nil {
		t.Fatal(err)
	}
	sent, err := svc.SendMessage(ctx, session.ID, "把首页改成 new", map[string]any{"route": "/", "tab": "pages"}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	runID := sent["run"].(agentchatstore.Run).ID
	run := waitRun(t, store, runID)
	if run.Status != agentchatstore.RunSucceeded {
		t.Fatalf("status = %s, error=%s", run.Status, run.Error)
	}
	if run.Reply != "已把首页改成 new" {
		t.Fatalf("reply = %q", run.Reply)
	}
	if run.ThreadID != "th-1" || !run.RollbackReady {
		t.Fatalf("thread/rollback = %q/%v", run.ThreadID, run.RollbackReady)
	}
	if !strings.Contains(gotPrompt, "export --data-dir") || !strings.Contains(gotPrompt, "把首页改成 new") {
		t.Fatalf("prompt missing instructions or user text: %s", gotPrompt)
	}
	if !strings.Contains(gotPrompt, `data\agent-chat`) && !strings.Contains(gotPrompt, "data/agent-chat") {
		t.Fatalf("prompt should mention protected agent-chat dir: %s", gotPrompt)
	}
	if len(run.Changes) != 3 {
		t.Fatalf("changes = %#v", run.Changes)
	}
	actions := map[string]string{}
	for _, change := range run.Changes {
		actions[change.Path] = change.Action
	}
	if actions["templates/index.html"] != "modify" || actions["static/new.css"] != "add" || actions["static/app.js"] != "delete" {
		t.Fatalf("unexpected changes: %#v", actions)
	}
	if len(run.Events) < 4 {
		t.Fatalf("events = %#v", run.Events)
	}
	messages, err := store.ListMessages(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[1].Role != agentchatstore.RoleAssistant || messages[1].RunID != runID {
		t.Fatalf("messages = %#v", messages)
	}

	rollback, err := svc.Rollback(ctx, runID, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if rollback["files_restored"] != 3 || rollback["cms_restored"] != false {
		t.Fatalf("rollback = %#v", rollback)
	}
	indexHTML, _ := os.ReadFile(filepath.Join(siteDir, "templates", "index.html"))
	if !strings.Contains(string(indexHTML), "old") {
		t.Fatalf("index.html not restored: %s", indexHTML)
	}
	if _, err := os.Stat(filepath.Join(siteDir, "static", "app.js")); err != nil {
		t.Fatalf("deleted file not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(siteDir, "static", "new.css")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("added file should be removed, err=%v", err)
	}
	messages, _ = store.ListMessages(ctx, session.ID)
	if len(messages) != 3 || !strings.Contains(messages[2].Content, "已回滚") {
		t.Fatalf("rollback message missing: %#v", messages)
	}
}

func TestServiceRollsBackCMSSnapshot(t *testing.T) {
	ctx := context.Background()
	var svcRef *Service
	runner := &fakeRunner{fn: func(_ context.Context, _ codexcli.Request) (codexcli.Result, error) {
		if _, err := svcRef.cms.UpdateSite(ctx, "demo", 1, rendering.SiteContent{Name: "被助手改过的名字"}, "agent"); err != nil {
			t.Errorf("update site: %v", err)
		}
		return codexcli.Result{FinalMessage: "已改站点名称"}, nil
	}}
	svc, store, _, _ := newTestService(t, runner)
	svcRef = svc
	if _, err := svc.cms.Seed(ctx, "demo", rendering.SiteContent{Name: "Demo"}, []rendering.PageContent{{Route: "/", Title: "首页", Template: "index.html"}}, "seed"); err != nil {
		t.Fatal(err)
	}
	session, err := svc.CreateSession(ctx, "demo", "", "admin")
	if err != nil {
		t.Fatal(err)
	}
	sent, err := svc.SendMessage(ctx, session.ID, "把站点名称改掉", nil, "admin")
	if err != nil {
		t.Fatal(err)
	}
	runID := sent["run"].(agentchatstore.Run).ID
	run := waitRun(t, store, runID)
	if run.Status != agentchatstore.RunSucceeded || !run.RollbackReady {
		t.Fatalf("run = %#v", run)
	}
	detail, err := svc.SessionDetail(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	detailRuns := detail["runs"].([]agentchatstore.Run)
	if len(detailRuns) != 1 || !detailRuns[0].CMSRollbackReady {
		t.Fatalf("CMS-only run should expose cms_rollback_ready: %#v", detailRuns)
	}
	site, err := svc.cms.GetSite(ctx, "demo")
	if err != nil || site.Name != "被助手改过的名字" {
		t.Fatalf("site before rollback = %#v err=%v", site, err)
	}
	rollback, err := svc.Rollback(ctx, runID, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if rollback["cms_restored"] != true {
		t.Fatalf("rollback = %#v", rollback)
	}
	site, err = svc.cms.GetSite(ctx, "demo")
	if err != nil || site.Name != "Demo" {
		t.Fatalf("site after rollback = %#v err=%v", site, err)
	}
}

func TestServiceRejectsConcurrentRuns(t *testing.T) {
	ctx := context.Background()
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	runner := &fakeRunner{fn: func(runCtx context.Context, _ codexcli.Request) (codexcli.Result, error) {
		started <- struct{}{}
		select {
		case <-release:
			return codexcli.Result{FinalMessage: "done"}, nil
		case <-runCtx.Done():
			return codexcli.Result{}, runCtx.Err()
		}
	}}
	svc, store, _, _ := newTestService(t, runner)
	session, _ := svc.CreateSession(ctx, "demo", "", "admin")
	sent, err := svc.SendMessage(ctx, session.ID, "第一个任务", nil, "admin")
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if _, err := svc.SendMessage(ctx, session.ID, "第二个任务", nil, "admin"); !errors.Is(err, ErrRunInProgress) {
		t.Fatalf("expected ErrRunInProgress, got %v", err)
	}
	close(release)
	waitRun(t, store, sent["run"].(agentchatstore.Run).ID)
}

func TestServiceCancelStopsRunningRun(t *testing.T) {
	ctx := context.Background()
	started := make(chan struct{}, 1)
	runner := &fakeRunner{fn: func(runCtx context.Context, _ codexcli.Request) (codexcli.Result, error) {
		started <- struct{}{}
		<-runCtx.Done()
		return codexcli.Result{}, runCtx.Err()
	}}
	svc, store, _, _ := newTestService(t, runner)
	session, _ := svc.CreateSession(ctx, "demo", "", "admin")
	sent, err := svc.SendMessage(ctx, session.ID, "一个很慢的任务", nil, "admin")
	if err != nil {
		t.Fatal(err)
	}
	runID := sent["run"].(agentchatstore.Run).ID
	<-started
	if err := svc.Cancel(ctx, runID); err != nil {
		t.Fatal(err)
	}
	run := waitRun(t, store, runID)
	if run.Status != agentchatstore.RunCancelled {
		t.Fatalf("status = %s, error=%s", run.Status, run.Error)
	}
}

func TestServiceValidatesMessage(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newTestService(t, &fakeRunner{fn: func(context.Context, codexcli.Request) (codexcli.Result, error) {
		return codexcli.Result{}, nil
	}})
	session, _ := svc.CreateSession(ctx, "demo", "", "admin")
	var validation *ValidationError
	if _, err := svc.SendMessage(ctx, session.ID, "   ", nil, "admin"); !errors.As(err, &validation) {
		t.Fatalf("expected validation error, got %v", err)
	}
	if _, err := svc.SendMessage(ctx, "missing-session", "hi", nil, "admin"); !errors.Is(err, agentchatstore.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestRollbackUnavailableWhenManifestFailed(t *testing.T) {
	ctx := context.Background()
	svc, store, _, _ := newTestService(t, &fakeRunner{fn: func(context.Context, codexcli.Request) (codexcli.Result, error) {
		return codexcli.Result{FinalMessage: "ok"}, nil
	}})
	// 站点目录被移除后运行：无法做运行前清单，回滚应被拒绝。
	if err := os.RemoveAll(svc.opts.SiteDir()); err != nil {
		t.Fatal(err)
	}
	session, _ := svc.CreateSession(ctx, "demo", "", "admin")
	sent, err := svc.SendMessage(ctx, session.ID, "x", nil, "admin")
	if err != nil {
		t.Fatal(err)
	}
	run := waitRun(t, store, sent["run"].(agentchatstore.Run).ID)
	if run.RollbackReady {
		t.Fatalf("rollback should be unavailable: %#v", run)
	}
	if _, err := svc.Rollback(ctx, run.ID, "admin"); !errors.Is(err, ErrRollbackUnavailable) {
		t.Fatalf("expected ErrRollbackUnavailable, got %v", err)
	}
}

func TestSafeJoinRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if _, err := safeJoin(root, "../escape.txt"); err == nil {
		t.Fatal("expected traversal rejection")
	}
	if _, err := safeJoin(root, `C:\Windows\x`); err == nil {
		t.Fatal("expected absolute path rejection")
	}
	if _, err := safeJoin(root, "templates/a.html"); err != nil {
		t.Fatalf("valid path rejected: %v", err)
	}
}

func TestDiffManifests(t *testing.T) {
	before := manifest{"a": {Size: 1, ModTime: 1}, "b": {Size: 2, ModTime: 2}, "c": {Size: 3, ModTime: 3}}
	after := manifest{"a": {Size: 1, ModTime: 1}, "b": {Size: 2, ModTime: 9}, "d": {Size: 4, ModTime: 4}}
	changes := diffManifests(before, after)
	if len(changes) != 3 {
		t.Fatalf("changes = %#v", changes)
	}
	if changes[0].Path != "b" || changes[0].Action != "modify" || changes[1].Path != "c" || changes[1].Action != "delete" || changes[2].Path != "d" || changes[2].Action != "add" {
		t.Fatalf("unexpected changes: %#v", changes)
	}
}

func TestStatusReportsProbeAndBusy(t *testing.T) {
	svc, _, _, _ := newTestService(t, &fakeRunner{fn: func(context.Context, codexcli.Request) (codexcli.Result, error) {
		return codexcli.Result{}, nil
	}})
	status := svc.Status(context.Background())
	if status["available"] != true || status["version"] != "codex-cli test" {
		t.Fatalf("status = %#v", status)
	}
	if status["busy"] != false {
		t.Fatalf("busy = %#v", status["busy"])
	}
}

func intPtr(value int) *int { return &value }
