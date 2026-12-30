package factory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/sitecreator/internal/tooldispatch"
	"github.com/iotames/sitecreator/lib/agent"
)

type mcpTestTool struct {
	spec    agent.ToolSpec
	execute func(context.Context, agent.ToolCall) (agent.ToolResult, error)
}

func (t mcpTestTool) Spec() agent.ToolSpec { return t.spec }

func (t mcpTestTool) Execute(ctx context.Context, call agent.ToolCall) (agent.ToolResult, error) {
	if t.execute != nil {
		return t.execute(ctx, call)
	}
	return agent.ToolResult{Data: json.RawMessage(`{"echo":"ok"}`)}, nil
}

func mcpTestRegistry(t *testing.T) *agent.Registry {
	t.Helper()
	registry := agent.NewRegistry()
	readSpec := agent.ToolSpec{
		Name:               "demo.read",
		Version:            "1.0.0",
		Description:        "Read demo data",
		InputSchema:        json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}`),
		OutputSchema:       json.RawMessage(`{"type":"object","properties":{"echo":{"type":"string"}},"required":["echo"],"additionalProperties":false}`),
		Effect:             agent.EffectRead,
		Scope:              agent.ToolScopeProject,
		RequiredPermission: PermissionRead,
		Idempotent:         true,
		TimeoutMillis:      5000,
		AuditCategory:      "agent_test",
		InputSensitivity:   agent.SensitivityInternal,
		OutputSensitivity:  agent.SensitivityInternal,
	}
	writeSpec := agent.ToolSpec{
		Name:               "demo.write",
		Version:            "1.0.0",
		Description:        "Write demo data",
		InputSchema:        json.RawMessage(`{"type":"object","properties":{"value":{"type":"string"}},"additionalProperties":false}`),
		Effect:             agent.EffectWrite,
		Scope:              agent.ToolScopeProject,
		RequiredPermission: PermissionWrite,
		Idempotent:         true,
		TimeoutMillis:      5000,
		AuditCategory:      "agent_test",
		InputSensitivity:   agent.SensitivityInternal,
		OutputSensitivity:  agent.SensitivityInternal,
	}
	if err := registry.Register(mcpTestTool{spec: readSpec}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(mcpTestTool{spec: writeSpec}); err != nil {
		t.Fatal(err)
	}
	return registry
}

type mcpTestResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *mcpError       `json:"error"`
}

func serveMCPRequest(t *testing.T, env *runtimeHTTPEnvironment, cookie, origin, contentType string, body any) *httptest.ResponseRecorder {
	t.Helper()
	handler := env.registrar.routes["POST /api/sitecreator/agent/mcp"]
	if handler == nil {
		t.Fatal("MCP route is not registered")
	}
	var encoded []byte
	switch typed := body.(type) {
	case nil:
	case []byte:
		encoded = typed
	default:
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(http.MethodPost, "http://example.test/api/sitecreator/agent/mcp", bytes.NewReader(encoded))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if cookie != "" {
		request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookie})
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeMCPResponse(t *testing.T, recorder *httptest.ResponseRecorder) mcpTestResponse {
	t.Helper()
	var response mcpTestResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode MCP response %q: %v", recorder.Body.String(), err)
	}
	return response
}

func mcpCallBody(id int, name string, arguments any, meta *mcpCallMeta) map[string]any {
	params := map[string]any{"name": name, "arguments": arguments}
	if meta != nil {
		params["_meta"] = map[string]any{"sitecreator": meta}
	}
	return map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call", "params": params}
}

func mcpRuntimeEnvironment(t *testing.T) *runtimeHTTPEnvironment {
	t.Helper()
	return newRuntimeHTTPEnvironmentWithRegistry(t, &runtimeTestExecutor{spec: agent.ExecutorSpec{
		Key: "provider.test", Version: "1", Description: "MCP test executor",
		Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
		DefaultTimeoutMillis: 10000, MaxTimeoutMillis: 60000,
	}}, mcpTestRegistry(t))
}

func TestMCPProtocolNegotiationAuthAndCatalogue(t *testing.T) {
	env := mcpRuntimeEnvironment(t)

	// 未认证、无权限、错误 Content-Type、跨站 Origin 全部在协议层被拒绝。
	recorder := serveMCPRequest(t, env, "", "", "application/json", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", recorder.Code)
	}
	recorder = serveMCPRequest(t, env, env.viewerCookie, "", "application/json", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d, want 403", recorder.Code)
	}
	recorder = serveMCPRequest(t, env, env.adminCookie, "", "text/plain", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("non JSON content type status = %d, want 415", recorder.Code)
	}
	recorder = serveMCPRequest(t, env, env.adminCookie, "http://evil.example", "application/json", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("cross origin status = %d, want 403", recorder.Code)
	}

	// initialize 固定协议基线。
	recorder = serveMCPRequest(t, env, env.adminCookie, "", "application/json", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": MCPProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "test", "version": "1"},
		},
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("initialize status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	response := decodeMCPResponse(t, recorder)
	if response.Error != nil {
		t.Fatalf("initialize returned error: %+v", response.Error)
	}
	var initResult mcpInitializeResult
	if err := json.Unmarshal(response.Result, &initResult); err != nil {
		t.Fatalf("decode initialize result: %v", err)
	}
	if initResult.ProtocolVersion != MCPProtocolVersion || initResult.ServerInfo.Name != "sitecreator" {
		t.Fatalf("unexpected initialize result: %+v", initResult)
	}
	if _, ok := initResult.Capabilities["tools"]; !ok {
		t.Fatalf("initialize did not advertise tools capability: %+v", initResult.Capabilities)
	}

	// notifications/initialized 是通知，返回 202 且无响应体。
	recorder = serveMCPRequest(t, env, env.adminCookie, "", "application/json", map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	if recorder.Code != http.StatusAccepted || recorder.Body.Len() != 0 {
		t.Fatalf("notification status = %d body=%q, want 202 with empty body", recorder.Code, recorder.Body.String())
	}

	// 不支持的协议版本显式失败，并给出受支持版本。
	recorder = serveMCPRequest(t, env, env.adminCookie, "", "application/json", map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2024-11-05"},
	})
	response = decodeMCPResponse(t, recorder)
	if response.Error == nil || response.Error.Code != mcpCodeInvalidParams {
		t.Fatalf("unsupported protocol version response = %+v, want invalid params error", response)
	}
	if data, _ := json.Marshal(response.Error.Data); !strings.Contains(string(data), MCPProtocolVersion) {
		t.Fatalf("unsupported version error does not advertise %q: %s", MCPProtocolVersion, data)
	}

	// 后续请求头版本不匹配同样显式失败。
	request := httptest.NewRequest(http.MethodPost, "http://example.test/api/sitecreator/agent/mcp",
		bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":3,"method":"ping"}`)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(mcpProtocolHeader, "2024-11-05")
	request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: env.adminCookie})
	recorder = httptest.NewRecorder()
	env.registrar.routes["POST /api/sitecreator/agent/mcp"].ServeHTTP(recorder, request)
	response = decodeMCPResponse(t, recorder)
	if response.Error == nil || response.Error.Code != mcpCodeInvalidParams {
		t.Fatalf("protocol header mismatch response = %+v, want invalid params error", response)
	}

	// tools/list 只发布冻结 Registry 中已注册的工具及其元数据。
	recorder = serveMCPRequest(t, env, env.adminCookie, "", "application/json", map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/list"})
	response = decodeMCPResponse(t, recorder)
	if response.Error != nil {
		t.Fatalf("tools/list returned error: %+v", response.Error)
	}
	var toolsResult mcpToolsListResult
	if err := json.Unmarshal(response.Result, &toolsResult); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	if len(toolsResult.Tools) != 2 || toolsResult.Tools[0].Name != "demo.read" || toolsResult.Tools[1].Name != "demo.write" {
		t.Fatalf("unexpected tools: %+v", toolsResult.Tools)
	}
	if !toolsResult.Tools[0].Annotations.ReadOnlyHint || toolsResult.Tools[0].Annotations.DestructiveHint {
		t.Fatalf("read tool annotations are wrong: %+v", toolsResult.Tools[0].Annotations)
	}
	if toolsResult.Tools[1].Annotations.ReadOnlyHint || !toolsResult.Tools[1].Annotations.IdempotentHint {
		t.Fatalf("write tool annotations are wrong: %+v", toolsResult.Tools[1].Annotations)
	}
	if len(toolsResult.Tools[0].InputSchema) == 0 {
		t.Fatal("tools/list omitted inputSchema")
	}

	// 未知方法显式返回 method not found。
	recorder = serveMCPRequest(t, env, env.adminCookie, "", "application/json", map[string]any{"jsonrpc": "2.0", "id": 5, "method": "unknown/method"})
	response = decodeMCPResponse(t, recorder)
	if response.Error == nil || response.Error.Code != mcpCodeMethodNotFound {
		t.Fatalf("unknown method response = %+v, want method not found", response)
	}

	// ping 可用。
	recorder = serveMCPRequest(t, env, env.adminCookie, "", "application/json", map[string]any{"jsonrpc": "2.0", "id": 6, "method": "ping"})
	response = decodeMCPResponse(t, recorder)
	if response.Error != nil || string(bytes.TrimSpace(response.Result)) != "{}" {
		t.Fatalf("ping response = %+v, want empty result", response)
	}
}

func TestMCPToolCallPolicyParityWithRunPath(t *testing.T) {
	env := mcpRuntimeEnvironment(t)
	ctx := context.Background()

	adminPrincipal, err := env.sys.Authenticate(ctx, env.adminCookie)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.sys.RegisterPermission(ctx, PermissionRead, "Factory read"); err != nil {
		t.Fatal(err)
	}
	if err := env.sys.RegisterPermission(ctx, PermissionWrite, "Factory write"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.sys.CreateRole(ctx, adminPrincipal, "factory_reader", "Factory reader", "", []string{PermissionRead}, "127.0.0.1", "test", "req-role"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.sys.CreateUser(ctx, adminPrincipal, "reader", "Reader", "Password123!", []string{"factory_reader"}, "127.0.0.1", "test", "req-reader"); err != nil {
		t.Fatal(err)
	}
	readerCookie, _, _, err := env.sys.Login(ctx, "reader", "Password123!", "127.0.0.1", "test", "req-login-reader")
	if err != nil {
		t.Fatal(err)
	}

	// 通过既有 HTTP 入口创建 Profile 与 active Session，作为 MCP 的可信 scope 来源。
	origin := "http://example.test"
	recorder := serveRuntimeRoute(t, env.registrar, http.MethodPost, "/api/sitecreator/agent/profiles", env.adminCookie, origin,
		map[string]any{"key": "lead", "role": "Project lead", "executor_key": "provider.test"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("create profile = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var profile agent.AgentProfile
	decodeEnvelope(t, recorder, &profile)
	recorder = serveRuntimeRoute(t, env.registrar, http.MethodPost, "/api/sitecreator/agent/sessions", env.adminCookie, origin,
		map[string]any{"profile_id": profile.ID, "summary": "MCP parity session"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("create session = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var sessionResponse struct {
		Session agent.AgentSession `json:"session"`
	}
	decodeEnvelope(t, recorder, &sessionResponse)
	session := sessionResponse.Session

	// reader 持有 factory.read：通过 MCP 调用读工具成功。
	recorder = serveMCPRequest(t, env, readerCookie, "", "application/json",
		mcpCallBody(1, "demo.read", map[string]any{"query": "hello"}, &mcpCallMeta{SessionID: session.ID}))
	if recorder.Code != http.StatusOK {
		t.Fatalf("MCP read status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	response := decodeMCPResponse(t, recorder)
	if response.Error != nil {
		t.Fatalf("MCP read returned JSON-RPC error: %+v", response.Error)
	}
	var callResult mcpCallResult
	if err := json.Unmarshal(response.Result, &callResult); err != nil {
		t.Fatalf("decode MCP read result: %v", err)
	}
	if callResult.IsError || !strings.Contains(string(callResult.StructuredContent), `"echo":"ok"`) {
		t.Fatalf("MCP read result = %s", response.Result)
	}

	// reader 缺少 factory.write：MCP 写调用被集中 Dispatcher 的策略拒绝。
	recorder = serveMCPRequest(t, env, readerCookie, "", "application/json",
		mcpCallBody(2, "demo.write", map[string]any{"value": "x"}, &mcpCallMeta{SessionID: session.ID, IdempotencyKey: "mcp-write-001"}))
	response = decodeMCPResponse(t, recorder)
	if err := json.Unmarshal(response.Result, &callResult); err != nil {
		t.Fatalf("decode MCP write result: %v", err)
	}
	if !callResult.IsError || mcpErrorCode(callResult) != "POLICY_DENIED" {
		t.Fatalf("MCP write was not denied by policy: %s", response.Result)
	}

	// HTTP/Run 路径使用同一 Dispatcher 与同一 Actor，得到完全一致的策略结果。
	runScope := agent.ToolScope{
		ProjectID: "demo", SessionID: session.ID, RunID: "run-http-parity",
		ActorKind: agent.EventActorHuman, ActorID: "reader",
	}
	invoker, err := tooldispatch.NewRunInvoker(env.module.toolDispatcher, runScope)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := invoker.Invoke(ctx, agent.ToolInvocation{
		Name: "demo.write", IdempotencyKey: "http-write-001", Arguments: json.RawMessage(`{"value":"x"}`),
	}); !errors.Is(err, agent.ErrToolPolicyDenied) {
		t.Fatalf("HTTP run path write error = %v, want ErrToolPolicyDenied", err)
	}
	if _, err := invoker.Invoke(ctx, agent.ToolInvocation{
		Name: "demo.read", Arguments: json.RawMessage(`{"query":"hello"}`),
	}); err != nil {
		t.Fatalf("HTTP run path read error = %v", err)
	}

	// MCP 调用的事件进入与 Run 路径相同的 Agent 事件流。
	events, err := env.module.AgentRepository().ListEventsByCorrelationID(ctx, "demo", session.ID, "mcp:"+session.ID, 50)
	if err != nil {
		t.Fatal(err)
	}
	eventTypes := map[string]bool{}
	for _, event := range events {
		eventTypes[event.EventType] = true
	}
	for _, want := range []string{"tool.call", "tool.result", "tool.failed"} {
		if !eventTypes[want] {
			t.Errorf("MCP tool events missing %q; got %v", want, eventTypes)
		}
	}

	// 管理员调用写工具：缺少幂等键明确失败，提供幂等键后成功。
	recorder = serveMCPRequest(t, env, env.adminCookie, "", "application/json",
		mcpCallBody(3, "demo.write", map[string]any{"value": "y"}, &mcpCallMeta{SessionID: session.ID}))
	response = decodeMCPResponse(t, recorder)
	if err := json.Unmarshal(response.Result, &callResult); err != nil {
		t.Fatalf("decode MCP write without key result: %v", err)
	}
	if !callResult.IsError {
		t.Fatalf("mutating tool without idempotency key should fail: %s", response.Result)
	}
	recorder = serveMCPRequest(t, env, env.adminCookie, "", "application/json",
		mcpCallBody(4, "demo.write", map[string]any{"value": "y"}, &mcpCallMeta{SessionID: session.ID, IdempotencyKey: "mcp-admin-write-001"}))
	response = decodeMCPResponse(t, recorder)
	if err := json.Unmarshal(response.Result, &callResult); err != nil {
		t.Fatalf("decode MCP admin write result: %v", err)
	}
	if callResult.IsError {
		t.Fatalf("admin write failed: %s", response.Result)
	}

	// 参数边界：缺少 session、未知 session、未知工具均显式失败。
	recorder = serveMCPRequest(t, env, readerCookie, "", "application/json",
		mcpCallBody(5, "demo.read", map[string]any{"query": "hi"}, nil))
	response = decodeMCPResponse(t, recorder)
	if response.Error == nil || response.Error.Code != mcpCodeInvalidParams {
		t.Fatalf("missing session response = %+v, want invalid params", response)
	}
	recorder = serveMCPRequest(t, env, readerCookie, "", "application/json",
		mcpCallBody(6, "demo.read", map[string]any{"query": "hi"}, &mcpCallMeta{SessionID: "session_missing"}))
	response = decodeMCPResponse(t, recorder)
	if response.Error == nil || response.Error.Code != mcpCodeInvalidParams {
		t.Fatalf("unknown session response = %+v, want invalid params", response)
	}
	recorder = serveMCPRequest(t, env, readerCookie, "", "application/json",
		mcpCallBody(7, "demo.unknown", map[string]any{}, &mcpCallMeta{SessionID: session.ID}))
	response = decodeMCPResponse(t, recorder)
	if response.Error == nil || response.Error.Code != mcpCodeInvalidParams {
		t.Fatalf("unknown tool response = %+v, want invalid params", response)
	}
}

func mcpErrorCode(result mcpCallResult) string {
	raw, ok := result.Meta["sitecreator"].(map[string]any)
	if !ok {
		return ""
	}
	code, _ := raw["error_code"].(string)
	return code
}
