package factory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/infra/storage"
	easytasks "github.com/iotames/easyadmin/infra/tasks"
	sqlassets "github.com/iotames/easyadmin/sql"
	"github.com/iotames/sitecreator/lib/agent"
	_ "modernc.org/sqlite"
)

type runtimeTestExecutor struct {
	spec      agent.ExecutorSpec
	failFirst bool
	calls     atomic.Int32
}

func (e *runtimeTestExecutor) Spec() agent.ExecutorSpec { return e.spec }

func (e *runtimeTestExecutor) Execute(ctx context.Context, request agent.ExecutionRequest) (agent.ExecutionResult, error) {
	if e.failFirst && e.calls.Add(1) == 1 {
		return agent.ExecutionResult{}, errors.New("simulated first-run failure")
	}
	if request.EventSink != nil {
		if err := request.EventSink.Emit(ctx, agent.ExecutionEvent{
			Type: "message.delta", Payload: json.RawMessage(`{"text":"working"}`),
		}); err != nil {
			return agent.ExecutionResult{}, err
		}
	}
	return agent.ExecutionResult{Output: "finished"}, nil
}

type runtimeHTTPEnvironment struct {
	module       *Module
	registrar    *testRegistrar
	adminCookie  string
	viewerCookie string
	taskStore    *easytasks.SQLStore
	sys          *system.System
}

func newRuntimeHTTPEnvironment(t *testing.T, executor *runtimeTestExecutor) *runtimeHTTPEnvironment {
	t.Helper()
	return newRuntimeHTTPEnvironmentWithRegistry(t, executor, agent.NewRegistry())
}

func newRuntimeHTTPEnvironmentWithRegistry(t *testing.T, executor *runtimeTestExecutor, registry *agent.Registry) *runtimeHTTPEnvironment {
	t.Helper()
	dsn := filepath.ToSlash(t.TempDir()) + "/sitecreator.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	database, err := db.Open("sqlite", dsn, sqlassets.CoreSource())
	if err != nil {
		t.Fatal(err)
	}
	database.EasyDB().GetSqlDB().SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })
	if err := system.EnsureSchema(database); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"sqlite/core/sys_task.sql", "sqlite/core/sys_task_idx.sql",
		"sqlite/core/sys_task_log.sql", "sqlite/core/sys_task_log_idx.sql",
	} {
		script, err := database.SQL(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.EasyDB().Exec(script); err != nil {
			t.Fatalf("apply EasyAdmin task schema %q: %v", name, err)
		}
	}
	ctx := context.Background()
	sys := system.NewSystem(database, httpapi.NewCatalog(), nil)
	if _, err := sys.Setup(ctx, "admin", "Administrator", "Password123!", "127.0.0.1", "test", "setup", true); err != nil {
		t.Fatal(err)
	}
	adminCookie, _, _, err := sys.Login(ctx, "admin", "Password123!", "127.0.0.1", "test", "login-admin")
	if err != nil {
		t.Fatal(err)
	}
	adminPrincipal, err := sys.Authenticate(ctx, adminCookie)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sys.CreateUser(ctx, adminPrincipal, "viewer", "Viewer", "Password123!", nil, "127.0.0.1", "test", "create-viewer"); err != nil {
		t.Fatal(err)
	}
	viewerCookie, _, _, err := sys.Login(ctx, "viewer", "Password123!", "127.0.0.1", "test", "login-viewer")
	if err != nil {
		t.Fatal(err)
	}

	executors := agent.NewExecutorRegistry()
	if err := executors.Register(executor); err != nil {
		t.Fatal(err)
	}
	taskRegistry := easytasks.NewHandlerRegistry()
	taskStore := easytasks.NewSQLStore(database)
	center := easytasks.NewPersistedCenter(easytasks.New(time.Now().Unix()), taskStore, taskRegistry)
	objectStorage, err := storage.NewLocal(filepath.Join(t.TempDir(), "files"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	module, err := NewWithRuntime(registry, executors, database, center,
		WithProjectKey(func() string { return "demo" }), WithEvidenceStorage(objectStorage),
		WithReleaseStorage(objectStorage), WithPackStorage(objectStorage))
	if err != nil {
		t.Fatal(err)
	}
	center.FreezeHandlers()
	registrar := newTestRegistrar()
	if err := module.Register(registrar); err != nil {
		t.Fatal(err)
	}
	return &runtimeHTTPEnvironment{module: module, registrar: registrar, adminCookie: adminCookie, viewerCookie: viewerCookie, taskStore: taskStore, sys: sys}
}

func runtimeRequest(method, target, cookie, origin string, body []byte) *http.Request {
	request := httptest.NewRequest(method, target, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Requested-With", "fetch")
	if cookie != "" {
		request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	return request
}

func serveRuntimeRoute(t *testing.T, registrar *testRegistrar, method, target, cookie, origin string, body any) *httptest.ResponseRecorder {
	t.Helper()
	pattern := method + " " + target
	if index := strings.Index(target, "?"); index >= 0 {
		pattern = method + " " + target[:index]
	}
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	routeTarget := target
	var pathValues map[string]string
	if strings.HasPrefix(target, "/api/sitecreator/agent/runs/") {
		rest := strings.TrimPrefix(target, "/api/sitecreator/agent/runs/")
		if strings.HasSuffix(rest, "/retry") {
			pattern = method + " /api/sitecreator/agent/runs/{taskNo}/retry"
			pathValues = map[string]string{"taskNo": strings.TrimSuffix(rest, "/retry")}
		} else {
			pattern = method + " /api/sitecreator/agent/runs/{taskNo}"
			pathValues = map[string]string{"taskNo": rest}
		}
	}
	handler := registrar.routes[pattern]
	if handler == nil {
		t.Fatalf("route %q not registered", pattern)
	}
	request := runtimeRequest(method, "http://example.test"+routeTarget, cookie, origin, encoded)
	if len(pathValues) > 0 {
		for key, value := range pathValues {
			request.SetPathValue(key, value)
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

type envelopeResponse struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code string `json:"code"`
	} `json:"error"`
}

func decodeEnvelope(t *testing.T, recorder *httptest.ResponseRecorder, dst any) envelopeResponse {
	t.Helper()
	var envelope envelopeResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}
	if dst != nil && len(envelope.Data) > 0 {
		if err := json.Unmarshal(envelope.Data, dst); err != nil {
			t.Fatalf("decode response data %q: %v", envelope.Data, err)
		}
	}
	return envelope
}

func waitRuntimeLink(t *testing.T, repository agent.AgentRepository, taskNo string, want agent.AgentTaskLinkStatus) agent.AgentTaskLink {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		link, err := repository.GetTaskLinkByTaskNo(context.Background(), taskNo)
		if err == nil && link.Status == want {
			return link
		}
		time.Sleep(10 * time.Millisecond)
	}
	link, err := repository.GetTaskLinkByTaskNo(context.Background(), taskNo)
	if err != nil {
		t.Fatalf("read TaskLink %q: %v", taskNo, err)
	}
	t.Fatalf("TaskLink %q status = %s, want %s", taskNo, link.Status, want)
	return agent.AgentTaskLink{}
}

func TestAgentRuntimeRoutesRegisterAuthAndCSRF(t *testing.T) {
	env := newRuntimeHTTPEnvironment(t, &runtimeTestExecutor{spec: agent.ExecutorSpec{
		Key: "provider.test", Version: "1", Description: "HTTP runtime test executor",
		Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
		DefaultTimeoutMillis: 10000, MaxTimeoutMillis: 60000,
	}})
	for _, pattern := range []string{
		"GET /api/sitecreator/agent/profiles",
		"POST /api/sitecreator/agent/profiles",
		"GET /api/sitecreator/agent/sessions",
		"POST /api/sitecreator/agent/sessions",
		"GET /api/sitecreator/agent/runs",
		"POST /api/sitecreator/agent/runs",
		"GET /api/sitecreator/agent/runs/{taskNo}",
		"POST /api/sitecreator/agent/runs/{taskNo}/retry",
	} {
		if env.registrar.routes[pattern] == nil {
			t.Errorf("route %q not registered", pattern)
		}
	}

	recorder := serveRuntimeRoute(t, env.registrar, http.MethodGet, "/api/sitecreator/agent/profiles", "", "", nil)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", recorder.Code)
	}
	recorder = serveRuntimeRoute(t, env.registrar, http.MethodGet, "/api/sitecreator/agent/profiles", env.viewerCookie, "", nil)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d, want 403", recorder.Code)
	}
	recorder = serveRuntimeRoute(t, env.registrar, http.MethodGet, "/api/sitecreator/agent/profiles", env.adminCookie, "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("admin status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	body := map[string]any{"key": "lead", "role": "Project lead", "executor_key": "provider.test"}
	recorder = serveRuntimeRoute(t, env.registrar, http.MethodPost, "/api/sitecreator/agent/profiles", env.adminCookie, "", body)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", recorder.Code)
	}
	recorder = serveRuntimeRoute(t, env.registrar, http.MethodPost, "/api/sitecreator/agent/profiles", env.adminCookie, "http://example.test", body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("create profile status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var created agent.AgentProfile
	decodeEnvelope(t, recorder, &created)
	if created.ProjectID != "demo" || created.ExecutorKey != "provider.test" || created.ID == "" {
		t.Fatalf("unexpected profile: %+v", created)
	}
}

func TestAgentRuntimeEndToEndSubmitEventsAndApplicationRetry(t *testing.T) {
	env := newRuntimeHTTPEnvironment(t, &runtimeTestExecutor{
		spec: agent.ExecutorSpec{
			Key: "provider.test", Version: "1", Description: "HTTP runtime test executor",
			Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
			DefaultTimeoutMillis: 10000, MaxTimeoutMillis: 60000,
		},
		failFirst: true,
	})
	origin := "http://example.test"
	recorder := serveRuntimeRoute(t, env.registrar, http.MethodPost, "/api/sitecreator/agent/profiles", env.adminCookie, origin,
		map[string]any{"key": "lead", "role": "Project lead", "executor_key": "provider.test"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("create profile = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var profile agent.AgentProfile
	decodeEnvelope(t, recorder, &profile)

	recorder = serveRuntimeRoute(t, env.registrar, http.MethodPost, "/api/sitecreator/agent/sessions", env.adminCookie, origin,
		map[string]any{"profile_id": profile.ID, "summary": "test session"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("create session = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var sessionResponse struct {
		Session agent.AgentSession `json:"session"`
	}
	decodeEnvelope(t, recorder, &sessionResponse)
	session := sessionResponse.Session

	recorder = serveRuntimeRoute(t, env.registrar, http.MethodPost, "/api/sitecreator/agent/runs", env.viewerCookie, origin,
		map[string]any{"session_id": session.ID, "prompt": "hello"})
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer submit = %d, want 403", recorder.Code)
	}
	recorder = serveRuntimeRoute(t, env.registrar, http.MethodPost, "/api/sitecreator/agent/runs", env.adminCookie, origin,
		map[string]any{"session_id": session.ID, "prompt": "hello"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("submit run = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var firstSubmission struct {
		TaskNo string `json:"task_no"`
		RunID  string `json:"run_id"`
	}
	decodeEnvelope(t, recorder, &firstSubmission)
	failedLink := waitRuntimeLink(t, env.module.AgentRepository(), firstSubmission.TaskNo, agent.AgentTaskFailed)

	recorder = serveRuntimeRoute(t, env.registrar, http.MethodPost, "/api/sitecreator/agent/runs/"+firstSubmission.TaskNo+"/retry", env.adminCookie, origin, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("retry run = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var retrySubmission struct {
		TaskNo string `json:"task_no"`
		RunID  string `json:"run_id"`
	}
	decodeEnvelope(t, recorder, &retrySubmission)
	if retrySubmission.TaskNo == "" || retrySubmission.TaskNo == firstSubmission.TaskNo || retrySubmission.RunID == firstSubmission.RunID {
		t.Fatalf("retry did not create a new task/run: first=%+v retry=%+v", firstSubmission, retrySubmission)
	}
	waitRuntimeLink(t, env.module.AgentRepository(), retrySubmission.TaskNo, agent.AgentTaskSucceeded)

	recorder = serveRuntimeRoute(t, env.registrar, http.MethodGet, "/api/sitecreator/agent/runs?session_id="+session.ID, env.adminCookie, "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("list runs = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var listResponse struct {
		Items []agent.AgentTaskLink `json:"items"`
	}
	decodeEnvelope(t, recorder, &listResponse)
	if len(listResponse.Items) != 2 {
		t.Fatalf("listed runs = %d, want 2", len(listResponse.Items))
	}

	recorder = serveRuntimeRoute(t, env.registrar, http.MethodGet, "/api/sitecreator/agent/runs/"+failedLink.TaskNo, env.adminCookie, "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("get run = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var detail struct {
		Link   agent.AgentTaskLink `json:"link"`
		Events []agent.AgentEvent  `json:"events"`
	}
	decodeEnvelope(t, recorder, &detail)
	if detail.Link.TaskNo != failedLink.TaskNo || len(detail.Events) < 2 {
		t.Fatalf("unexpected run detail: %+v", detail)
	}
}
