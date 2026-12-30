package factory

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/lib/agent"
)

// MCPProtocolVersion pins the Model Context Protocol revision served by this
// adapter. Clients negotiating another revision are rejected explicitly instead
// of being downgraded silently.
const MCPProtocolVersion = "2026-07-28"

const (
	mcpProtocolHeader     = "MCP-Protocol-Version"
	mcpJSONRPCVersion     = "2.0"
	mcpMaxResultBytes     = 256 << 10
	mcpMaxResponseBytes   = 512 << 10
	mcpCodeParseError     = -32700
	mcpCodeInvalidRequest = -32600
	mcpCodeMethodNotFound = -32601
	mcpCodeInvalidParams  = -32602
	mcpCodeInternalError  = -32603
)

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpInitializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

type mcpServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type mcpInitializeResult struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    map[string]any `json:"capabilities"`
	ServerInfo      mcpServerInfo  `json:"serverInfo"`
	Instructions    string         `json:"instructions,omitempty"`
}

type mcpToolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	IdempotentHint  bool `json:"idempotentHint"`
	OpenWorldHint   bool `json:"openWorldHint"`
}

type mcpTool struct {
	Name         string              `json:"name"`
	Description  string              `json:"description,omitempty"`
	InputSchema  json.RawMessage     `json:"inputSchema"`
	OutputSchema json.RawMessage     `json:"outputSchema,omitempty"`
	Annotations  *mcpToolAnnotations `json:"annotations,omitempty"`
	Meta         map[string]any      `json:"_meta,omitempty"`
}

type mcpToolsListResult struct {
	Tools []mcpTool `json:"tools"`
}

type mcpCallMeta struct {
	SessionID      string `json:"session_id"`
	RunID          string `json:"run_id"`
	IdempotencyKey string `json:"idempotency_key"`
	ApprovalToken  string `json:"approval_token"`
}

type mcpCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	Meta      struct {
		SiteCreator *mcpCallMeta `json:"sitecreator,omitempty"`
	} `json:"_meta,omitempty"`
}

type mcpContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type mcpCallResult struct {
	Content           []mcpContent    `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError"`
	Meta              map[string]any  `json:"_meta,omitempty"`
}

// mcpProtected enforces authenticated identity, project exposure and CSRF
// resistance for the MCP transport. Identity comes only from the EasyAdmin
// session; tool-level permissions are still evaluated by the central dispatcher.
func (m *Module) mcpProtected(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m == nil || m.auth == nil {
			httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AUTH_UNAVAILABLE", "认证服务未就绪")
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			httpapi.WriteError(w, r, http.StatusMethodNotAllowed, "SITECREATOR_METHOD_NOT_ALLOWED", "MCP 端点只接受 POST")
			return
		}
		if !isJSONContentType(r.Header.Get("Content-Type")) {
			httpapi.WriteError(w, r, http.StatusUnsupportedMediaType, "SITECREATOR_CONTENT_TYPE_INVALID", "Content-Type 必须为 application/json")
			return
		}
		if !mcpOriginAllowed(r) {
			httpapi.WriteError(w, r, http.StatusForbidden, "AUTH_CSRF_INVALID", "请求来源校验失败")
			return
		}
		rawCookie := ""
		if cookie, err := r.Cookie(auth.CookieName); err == nil {
			rawCookie = cookie.Value
		}
		principal, err := m.auth.Authenticate(r.Context(), rawCookie)
		if err != nil {
			httpapi.WriteAppError(w, r, err)
			return
		}
		if !auth.Has(principal.Perms, PermissionRead) {
			httpapi.WriteError(w, r, http.StatusForbidden, "AUTH_FORBIDDEN", "没有权限执行该操作")
			return
		}
		next.ServeHTTP(w, r.WithContext(contextWithPrincipal(r, principal)))
	})
}

func isJSONContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	return err == nil && mediaType == "application/json"
}

// mcpOriginAllowed blocks cross-origin browser requests while allowing
// non-browser MCP clients that do not send Origin/Referer headers.
func mcpOriginAllowed(r *http.Request) bool {
	if strings.TrimSpace(r.Header.Get("Origin")) == "" && strings.TrimSpace(r.Header.Get("Referer")) == "" {
		return true
	}
	return sameOrigin(r)
}

// handleMCP serves JSON-RPC 2.0 over HTTP for a stateless MCP endpoint. Every
// tools/call request is dispatched through the same central dispatcher used by
// run-scoped executors and therefore shares policy, approval, idempotency, audit
// and event behaviour.
func (m *Module) handleMCP(w http.ResponseWriter, r *http.Request) {
	if m.toolDispatcher == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AGENT_UNAVAILABLE", "Agent Tool Dispatcher 未就绪")
		return
	}
	if _, ok := m.currentProject(); !ok {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_PROJECT_UNAVAILABLE", "站点项目标识未配置")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAgentRequestBodyBytes))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httpapi.WriteError(w, r, http.StatusRequestEntityTooLarge, "SITECREATOR_REQUEST_TOO_LARGE", "MCP 请求体超过大小限制")
			return
		}
		writeMCPError(w, nil, mcpCodeParseError, "MCP 请求体读取失败", nil)
		return
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		writeMCPError(w, nil, mcpCodeInvalidRequest, "MCP 请求必须是单个 JSON-RPC 对象", nil)
		return
	}
	var request mcpRequest
	if err := json.Unmarshal(trimmed, &request); err != nil {
		writeMCPError(w, nil, mcpCodeParseError, "MCP 请求不是有效 JSON", nil)
		return
	}
	if request.JSONRPC != mcpJSONRPCVersion || strings.TrimSpace(request.Method) == "" {
		writeMCPError(w, request.ID, mcpCodeInvalidRequest, "MCP 请求缺少 JSON-RPC 2.0 字段", nil)
		return
	}
	if header := strings.TrimSpace(r.Header.Get(mcpProtocolHeader)); header != "" && header != MCPProtocolVersion {
		writeMCPError(w, request.ID, mcpCodeInvalidParams, "不支持的 MCP 协议版本",
			map[string]any{"supported": []string{MCPProtocolVersion}, "received": header})
		return
	}
	if len(bytes.TrimSpace(request.ID)) == 0 || strings.HasPrefix(request.Method, "notifications/") {
		// Notifications are acknowledged without a response body once the
		// envelope has been validated.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	result, rpcErr := m.dispatchMCP(r, request.Method, request.Params)
	if rpcErr != nil {
		writeMCPError(w, request.ID, rpcErr.Code, rpcErr.Message, rpcErr.Data)
		return
	}
	writeMCPResult(w, request.ID, result)
}

func (m *Module) dispatchMCP(r *http.Request, method string, params json.RawMessage) (any, *mcpError) {
	switch method {
	case "initialize":
		return m.mcpInitialize(params)
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return m.mcpListTools(), nil
	case "tools/call":
		return m.mcpCallTool(r, params)
	default:
		return nil, &mcpError{Code: mcpCodeMethodNotFound, Message: "未知的 MCP 方法：" + method}
	}
}

func (m *Module) mcpInitialize(raw json.RawMessage) (any, *mcpError) {
	var params mcpInitializeParams
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, &mcpError{Code: mcpCodeInvalidParams, Message: "initialize 参数不是有效 JSON"}
		}
	}
	if params.ProtocolVersion != MCPProtocolVersion {
		return nil, &mcpError{
			Code:    mcpCodeInvalidParams,
			Message: "不支持的 MCP 协议版本",
			Data:    map[string]any{"supported": []string{MCPProtocolVersion}, "received": params.ProtocolVersion},
		}
	}
	return mcpInitializeResult{
		ProtocolVersion: MCPProtocolVersion,
		Capabilities:    map[string]any{"tools": map[string]any{"listChanged": false}},
		ServerInfo:      mcpServerInfo{Name: "sitecreator", Version: "0.3.0"},
		Instructions:    "SiteCreator 只发布已注册且经权限策略、审批与审计约束的 Tool。tools/call 必须在 _meta.sitecreator 中提供当前项目下 active 状态的 session_id；写操作需要 idempotency_key；需审批的动作需要 approval_token。",
	}, nil
}

// mcpListTools publishes the frozen, validated Tool Registry. The registry is
// explicit and empty by default, so no hidden or unrestricted capability leaks.
func (m *Module) mcpListTools() any {
	specs := m.tools.List()
	tools := make([]mcpTool, 0, len(specs))
	for _, spec := range specs {
		inputSchema := spec.InputSchema
		if len(inputSchema) == 0 {
			inputSchema = json.RawMessage(`{"type":"object"}`)
		}
		tools = append(tools, mcpTool{
			Name:         spec.Name,
			Description:  spec.Description,
			InputSchema:  inputSchema,
			OutputSchema: spec.OutputSchema,
			Annotations: &mcpToolAnnotations{
				ReadOnlyHint:    spec.Effect == agent.EffectRead,
				DestructiveHint: spec.Effect == agent.EffectDestructive,
				IdempotentHint:  spec.Idempotent,
				OpenWorldHint:   spec.Effect == agent.EffectExternal,
			},
			Meta: map[string]any{"sitecreator": map[string]any{
				"tool_version":      spec.Version,
				"effect":            string(spec.Effect),
				"requires_approval": spec.RequiresApproval,
			}},
		})
	}
	return mcpToolsListResult{Tools: tools}
}

func (m *Module) mcpCallTool(r *http.Request, raw json.RawMessage) (any, *mcpError) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, &mcpError{Code: mcpCodeInvalidParams, Message: "tools/call 需要 params"}
	}
	var params mcpCallParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, &mcpError{Code: mcpCodeInvalidParams, Message: "tools/call 参数不是有效 JSON"}
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return nil, &mcpError{Code: mcpCodeInvalidParams, Message: "工具名称不能为空"}
	}
	if _, ok := m.tools.Spec(name); !ok {
		return nil, &mcpError{Code: mcpCodeInvalidParams, Message: "未知的工具：" + name}
	}
	principal := principalFromContext(r.Context())
	if principal == nil || principal.User == nil {
		return nil, &mcpError{Code: mcpCodeInvalidRequest, Message: "缺少已认证的身份上下文"}
	}
	if params.Meta.SiteCreator == nil || strings.TrimSpace(params.Meta.SiteCreator.SessionID) == "" {
		return nil, &mcpError{Code: mcpCodeInvalidParams, Message: "tools/call 需要在 _meta.sitecreator.session_id 中绑定已存在的 Agent Session"}
	}
	project, ok := m.currentProject()
	if !ok {
		return nil, &mcpError{Code: mcpCodeInternalError, Message: "站点项目标识未配置"}
	}
	ctx := r.Context()
	meta := params.Meta.SiteCreator
	sessionID := strings.TrimSpace(meta.SessionID)
	session, err := m.agentRepo.GetSession(ctx, project, sessionID)
	if err != nil {
		if errors.Is(err, agent.ErrNotFound) {
			return nil, &mcpError{Code: mcpCodeInvalidParams, Message: "Agent Session 不存在或不属于当前项目"}
		}
		return nil, &mcpError{Code: mcpCodeInternalError, Message: "读取 Agent Session 失败"}
	}
	if session.Status != agent.SessionActive {
		return nil, &mcpError{Code: mcpCodeInvalidParams, Message: "Agent Session 不是 active 状态"}
	}
	runID := strings.TrimSpace(meta.RunID)
	if runID == "" {
		runID = "mcp:" + sessionID
	}
	arguments := bytes.TrimSpace(params.Arguments)
	if len(arguments) == 0 || bytes.Equal(arguments, []byte("null")) {
		arguments = []byte(`{}`)
	}
	scope := agent.ToolScope{
		ProjectID: project,
		SessionID: sessionID,
		RunID:     runID,
		ActorKind: agent.EventActorHuman,
		ActorID:   principal.User.Username,
	}
	result, dispatchErr := m.toolDispatcher.Dispatch(ctx, scope, agent.ToolInvocation{
		Name:           name,
		IdempotencyKey: strings.TrimSpace(meta.IdempotencyKey),
		Arguments:      json.RawMessage(arguments),
		ApprovalToken:  strings.TrimSpace(meta.ApprovalToken),
	})
	outcome := "succeeded"
	if dispatchErr != nil {
		outcome = "failed"
	}
	m.recordAudit(ctx, r, "sitecreator.agent.mcp.tool_call", "agent_tool", name, "通过 MCP 调用 Agent Tool",
		map[string]any{"session_id": sessionID, "run_id": runID, "outcome": outcome})
	if dispatchErr != nil {
		return mcpErrorResult(dispatchErr), nil
	}
	return mcpSuccessResult(result)
}

func mcpSuccessResult(result agent.ToolResult) (any, *mcpError) {
	out := mcpCallResult{Content: []mcpContent{}, IsError: false}
	data := bytes.TrimSpace(result.Data)
	if len(data) == 0 {
		out.Content = append(out.Content, mcpContent{Type: "text", Text: "{}"})
		return out, nil
	}
	if len(data) > mcpMaxResultBytes {
		return nil, &mcpError{
			Code:    mcpCodeInternalError,
			Message: "工具结果超过 MCP 大小限制",
			Data:    map[string]any{"limit_bytes": mcpMaxResultBytes},
		}
	}
	out.Content = append(out.Content, mcpContent{Type: "text", Text: string(data)})
	if data[0] == '{' && json.Valid(data) {
		out.StructuredContent = json.RawMessage(data)
	}
	return out, nil
}

func mcpErrorResult(err error) mcpCallResult {
	code := "TOOL_EXECUTION_FAILED"
	message := clipMCPMessage(err.Error())
	switch {
	case errors.Is(err, agent.ErrToolPolicyDenied):
		code, message = "POLICY_DENIED", "权限策略拒绝了该工具调用"
	case errors.Is(err, agent.ErrToolApprovalRequired):
		code, message = "APPROVAL_REQUIRED", "该动作需要有效的人工审批令牌"
	case errors.Is(err, agent.ErrToolIdempotencyConflict):
		code, message = "IDEMPOTENCY_CONFLICT", "幂等键已被另一份不同输入使用"
	case errors.Is(err, agent.ErrToolExecutionInProgress):
		code, message = "EXECUTION_IN_PROGRESS", "相同幂等键的工具调用正在执行"
	case errors.Is(err, agent.ErrToolExecutionFailed):
		code, message = "EXECUTION_FAILED", "相同幂等键的上一次工具调用失败或未完成"
	case errors.Is(err, agent.ErrToolReplayUnavailable):
		code, message = "REPLAY_UNAVAILABLE", "上一次工具结果已不可重放"
	}
	return mcpCallResult{
		Content: []mcpContent{{Type: "text", Text: message}},
		IsError: true,
		Meta:    map[string]any{"sitecreator": map[string]any{"error_code": code}},
	}
}

func clipMCPMessage(value string) string {
	const limit = 512
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func writeMCPResult(w http.ResponseWriter, id json.RawMessage, result any) {
	response := mcpResponse{JSONRPC: mcpJSONRPCVersion, ID: id, Result: result}
	encoded, err := json.Marshal(response)
	if err != nil || len(encoded) > mcpMaxResponseBytes {
		writeMCPError(w, id, mcpCodeInternalError, "MCP 响应超过大小限制", nil)
		return
	}
	writeMCPBody(w, encoded)
}

func writeMCPError(w http.ResponseWriter, id json.RawMessage, code int, message string, data any) {
	if len(bytes.TrimSpace(id)) == 0 {
		id = json.RawMessage("null")
	}
	response := mcpResponse{JSONRPC: mcpJSONRPCVersion, ID: id, Error: &mcpError{Code: code, Message: message, Data: data}}
	encoded, err := json.Marshal(response)
	if err != nil {
		http.Error(w, "MCP error encoding failed", http.StatusInternalServerError)
		return
	}
	writeMCPBody(w, encoded)
}

func writeMCPBody(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
