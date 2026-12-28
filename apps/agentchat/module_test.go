package agentchat

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/codexcli"
	_ "modernc.org/sqlite"
)

type testRegistrar struct {
	routes map[string]http.Handler
}

func (r *testRegistrar) Handle(pattern string, handler http.Handler) error {
	r.routes[pattern] = handler
	return nil
}

func (r *testRegistrar) RegisterPage(module.PageMeta) error             { return nil }
func (r *testRegistrar) RegisterPermission(module.PermissionMeta) error { return nil }

func newRequest(method, target, cookie, origin string, body []byte) *http.Request {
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

func newTestModule(t *testing.T) (*Module, *testRegistrar, string, string) {
	t.Helper()
	ctx := context.Background()
	dataDir := t.TempDir()
	siteDir := filepath.Join(dataDir, "sites", "demo")
	writeTestFile(t, filepath.Join(siteDir, "templates", "index.html"), "<html>ok</html>")
	writeTestFile(t, filepath.Join(siteDir, "runtime-manifest.json"), "{}")

	database, err := db.Open("sqlite", filepath.Join(dataDir, "app.db"), system.CoreSource())
	if err != nil {
		t.Fatal(err)
	}
	database.EasyDB().GetSqlDB().SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })
	if err := system.EnsureSchema(database); err != nil {
		t.Fatal(err)
	}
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

	runner := &fakeRunner{fn: func(context.Context, codexcli.Request) (codexcli.Result, error) {
		return codexcli.Result{FinalMessage: "ok"}, nil
	}}
	m, err := New(database, nil, Options{
		DataDir:    dataDir,
		SiteDir:    func() string { return siteDir },
		ProjectKey: func() string { return "demo" },
		Probe: func(context.Context) codexcli.Availability {
			return codexcli.Availability{Available: true, Version: "codex-cli test"}
		},
		Runner: runner,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	registrar := &testRegistrar{routes: map[string]http.Handler{}}
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}
	return m, registrar, adminCookie, viewerCookie
}

func TestModuleRegistersChatRoutes(t *testing.T) {
	_, registrar, _, _ := newTestModule(t)
	for _, pattern := range []string{
		"GET /api/sitecreator/agent-chat/status",
		"GET /api/sitecreator/agent-chat/sessions",
		"POST /api/sitecreator/agent-chat/session",
		"GET /api/sitecreator/agent-chat/session",
		"POST /api/sitecreator/agent-chat/message",
		"POST /api/sitecreator/agent-chat/cancel",
		"POST /api/sitecreator/agent-chat/rollback",
	} {
		if registrar.routes[pattern] == nil {
			t.Errorf("route %q not registered", pattern)
		}
	}
}

func TestNewReusesSharedCMSStore(t *testing.T) {
	database, err := db.Open("sqlite", filepath.Join(t.TempDir(), "shared.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	cms, err := cmsstore.New(database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(database, nil, Options{CMS: cms}); err != nil {
		t.Fatalf("New must reuse the composition-root CMS store: %v", err)
	}
}

func TestChatAuthAndCSRF(t *testing.T) {
	_, registrar, adminCookie, viewerCookie := newTestModule(t)
	status := registrar.routes["GET /api/sitecreator/agent-chat/status"]

	recorder := httptest.NewRecorder()
	status.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test/api/sitecreator/agent-chat/status", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", recorder.Code)
	}
	recorder = httptest.NewRecorder()
	status.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/agent-chat/status", viewerCookie, "", nil))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d, want 403", recorder.Code)
	}
	recorder = httptest.NewRecorder()
	status.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/agent-chat/status", adminCookie, "", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"available":true`) {
		t.Fatalf("admin status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	create := registrar.routes["POST /api/sitecreator/agent-chat/session"]
	// 缺少同源请求头：拒绝。
	noCSRF := httptest.NewRequest(http.MethodPost, "http://example.test/api/sitecreator/agent-chat/session", strings.NewReader(`{}`))
	noCSRF.Header.Set("Content-Type", "application/json")
	noCSRF.AddCookie(&http.Cookie{Name: auth.CookieName, Value: adminCookie})
	recorder = httptest.NewRecorder()
	create.ServeHTTP(recorder, noCSRF)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status = %d, want 403; body=%s", recorder.Code, recorder.Body.String())
	}
	// 跨站 Origin：拒绝。
	recorder = httptest.NewRecorder()
	create.ServeHTTP(recorder, newRequest(http.MethodPost, "http://example.test/api/sitecreator/agent-chat/session", adminCookie, "http://evil.test", []byte(`{}`)))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("cross origin status = %d, want 403", recorder.Code)
	}
	// 正常同源请求：创建会话。
	recorder = httptest.NewRecorder()
	create.ServeHTTP(recorder, newRequest(http.MethodPost, "http://example.test/api/sitecreator/agent-chat/session", adminCookie, "http://example.test", []byte(`{"project_key":"demo","title":"测试会话"}`)))
	if recorder.Code != http.StatusOK {
		t.Fatalf("create session status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var created struct {
		Data struct {
			Item struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"item"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Data.Item.ID == "" || created.Data.Item.Title != "测试会话" {
		t.Fatalf("created session = %#v", created.Data.Item)
	}

	detail := registrar.routes["GET /api/sitecreator/agent-chat/session"]
	recorder = httptest.NewRecorder()
	detail.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/agent-chat/session?id="+created.Data.Item.ID, adminCookie, "", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"messages":[]`) {
		t.Fatalf("session detail = %d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	detail.ServeHTTP(recorder, newRequest(http.MethodGet, "http://example.test/api/sitecreator/agent-chat/session?id=missing", adminCookie, "", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("missing session status = %d, want 404", recorder.Code)
	}
}
