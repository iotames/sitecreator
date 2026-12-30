package factory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/audit"
	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/httpapi"
	easytasks "github.com/iotames/easyadmin/infra/tasks"
	"github.com/iotames/easyadmin/kernel/module"
	agenttask "github.com/iotames/sitecreator/internal/agenttask"
	"github.com/iotames/sitecreator/lib/agent"
)

const (
	maxAgentRequestBodyBytes = 1 << 20
	defaultRunListLimit      = 50
	maxRunListLimit          = 200
)

type principalContextKey struct{}

func principalFromContext(ctx context.Context) *system.Principal {
	principal, _ := ctx.Value(principalContextKey{}).(*system.Principal)
	return principal
}

func contextWithPrincipal(r *http.Request, principal *system.Principal) context.Context {
	return context.WithValue(r.Context(), principalContextKey{}, principal)
}

func unsafeMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

func (m *Module) protected(permission string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m == nil || m.auth == nil {
			httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AUTH_UNAVAILABLE", "认证服务未就绪")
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
		if unsafeMethod(r.Method) {
			if strings.TrimSpace(r.Header.Get("X-Requested-With")) != "fetch" || !sameOrigin(r) {
				httpapi.WriteError(w, r, http.StatusForbidden, "AUTH_CSRF_INVALID", "请求来源校验失败，请刷新页面后重试")
				return
			}
		}
		if !auth.Has(principal.Perms, permission) {
			httpapi.WriteError(w, r, http.StatusForbidden, "AUTH_FORBIDDEN", "没有权限执行该操作")
			return
		}
		next.ServeHTTP(w, r.WithContext(contextWithPrincipal(r, principal)))
	})
}

func sameOrigin(r *http.Request) bool {
	raw := strings.TrimSpace(r.Header.Get("Origin"))
	if raw == "" {
		raw = strings.TrimSpace(r.Header.Get("Referer"))
	}
	if raw == "" {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return strings.EqualFold(parsed.Scheme, scheme) && strings.EqualFold(parsed.Host, r.Host)
}

func (m *Module) registerAgentRuntimeRoutes(reg module.Registrar) error {
	routes := []struct {
		pattern string
		perm    string
		handler http.Handler
	}{
		{"GET /api/sitecreator/agent/profiles", PermissionRead, http.HandlerFunc(m.listProfiles)},
		{"POST /api/sitecreator/agent/profiles", PermissionWrite, http.HandlerFunc(m.createProfile)},
		{"GET /api/sitecreator/agent/sessions", PermissionRead, http.HandlerFunc(m.listSessions)},
		{"POST /api/sitecreator/agent/sessions", PermissionWrite, http.HandlerFunc(m.createSession)},
		{"GET /api/sitecreator/agent/runs", PermissionRead, http.HandlerFunc(m.listRuns)},
		{"POST /api/sitecreator/agent/runs", PermissionWrite, http.HandlerFunc(m.submitRun)},
		{"GET /api/sitecreator/agent/runs/{taskNo}", PermissionRead, http.HandlerFunc(m.getRun)},
		{"POST /api/sitecreator/agent/runs/{taskNo}/retry", PermissionWrite, http.HandlerFunc(m.retryRun)},
	}
	for _, route := range routes {
		if err := reg.Handle(route.pattern, m.protected(route.perm, route.handler)); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) currentProject() (string, bool) {
	if m == nil || m.projectKey == nil {
		return "", false
	}
	project := strings.TrimSpace(m.projectKey())
	return project, project != ""
}

func (m *Module) requireProject(w http.ResponseWriter, r *http.Request) (string, bool) {
	project, ok := m.currentProject()
	if !ok {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_PROJECT_UNAVAILABLE", "站点项目标识未配置")
		return "", false
	}
	return project, true
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxAgentRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "请求体不是有效 JSON")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

func randomID(prefix string) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(raw[:]), nil
}

func (m *Module) listProfiles(w http.ResponseWriter, r *http.Request) {
	project, ok := m.requireProject(w, r)
	if !ok {
		return
	}
	if m.agentRepo == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AGENT_UNAVAILABLE", "Agent 仓储未就绪")
		return
	}
	profiles, err := m.agentRepo.ListProfiles(r.Context(), project)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_AGENT_STORAGE_FAILED", "读取 Agent Profile 失败")
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": profiles})
}

type createProfileRequest struct {
	Key         string          `json:"key"`
	Role        string          `json:"role"`
	ExecutorKey string          `json:"executor_key"`
	PolicyRef   string          `json:"policy_ref,omitempty"`
	Config      json.RawMessage `json:"config,omitempty"`
}

func (m *Module) createProfile(w http.ResponseWriter, r *http.Request) {
	project, ok := m.requireProject(w, r)
	if !ok {
		return
	}
	if m.agentRepo == nil || m.executors == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AGENT_UNAVAILABLE", "Agent 服务未就绪")
		return
	}
	var request createProfileRequest
	if !decodeJSONBody(w, r, &request) {
		return
	}
	request.Key = strings.TrimSpace(request.Key)
	request.Role = strings.TrimSpace(request.Role)
	request.ExecutorKey = strings.TrimSpace(request.ExecutorKey)
	if _, ok := m.executors.Lookup(request.ExecutorKey); !ok {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_AGENT_EXECUTOR_UNKNOWN", "指定的 Executor 未注册")
		return
	}
	profiles, err := m.agentRepo.ListProfiles(r.Context(), project)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_AGENT_STORAGE_FAILED", "读取 Agent Profile 失败")
		return
	}
	for _, existing := range profiles {
		if existing.Key == request.Key {
			httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_AGENT_PROFILE_EXISTS", "同名 Agent Profile 已存在")
			return
		}
	}
	profileID, err := randomID("profile")
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_AGENT_ID_FAILED", "生成 Agent Profile ID 失败")
		return
	}
	now := time.Now().UTC()
	profile := agent.AgentProfile{
		ID: profileID, ProjectID: project, Key: request.Key, Role: request.Role,
		ExecutorKey: request.ExecutorKey, PolicyRef: strings.TrimSpace(request.PolicyRef),
		Status: agent.ProfileActive, Config: request.Config, ConfigVersion: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := m.agentRepo.CreateProfile(r.Context(), profile); err != nil {
		writeAgentOperationError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.agent.profile.create", "agent_profile", profile.ID, "创建 Agent Profile", map[string]any{"key": profile.Key, "executor_key": profile.ExecutorKey})
	httpapi.WriteOK(w, r, profile)
}

func (m *Module) listSessions(w http.ResponseWriter, r *http.Request) {
	project, ok := m.requireProject(w, r)
	if !ok {
		return
	}
	if m.agentRepo == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AGENT_UNAVAILABLE", "Agent 仓储未就绪")
		return
	}
	sessions, err := m.agentRepo.ListSessions(r.Context(), project)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_AGENT_STORAGE_FAILED", "读取 Agent Session 失败")
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": sessions})
}

type createSessionRequest struct {
	ProfileID string `json:"profile_id"`
	Summary   string `json:"summary,omitempty"`
}

func (m *Module) createSession(w http.ResponseWriter, r *http.Request) {
	project, ok := m.requireProject(w, r)
	if !ok {
		return
	}
	if m.agentRepo == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AGENT_UNAVAILABLE", "Agent 仓储未就绪")
		return
	}
	var request createSessionRequest
	if !decodeJSONBody(w, r, &request) {
		return
	}
	request.ProfileID = strings.TrimSpace(request.ProfileID)
	if request.ProfileID == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "profile_id 不能为空")
		return
	}
	profile, err := m.agentRepo.GetProfile(r.Context(), project, request.ProfileID)
	if err != nil {
		writeAgentOperationError(w, r, err)
		return
	}
	if profile.Status != agent.ProfileActive {
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_AGENT_PROFILE_DISABLED", "Agent Profile 已停用")
		return
	}
	if m.executors != nil {
		if _, ok := m.executors.Lookup(profile.ExecutorKey); !ok {
			httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_AGENT_EXECUTOR_UNKNOWN", "Profile 绑定的 Executor 未注册")
			return
		}
	}
	sessionID, err := randomID("session")
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_AGENT_ID_FAILED", "生成 Agent Session ID 失败")
		return
	}
	eventID, err := randomID("evt")
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_AGENT_ID_FAILED", "生成 Agent 事件 ID 失败")
		return
	}
	principal := principalFromContext(r.Context())
	actorID := "sitecreator"
	if principal != nil && principal.User != nil {
		actorID = principal.User.Username
	}
	now := time.Now().UTC()
	session := agent.AgentSession{
		ID: sessionID, ProjectID: project, ProfileID: profile.ID, ExecutorKey: profile.ExecutorKey,
		Status: agent.SessionActive, ContextVersion: 1, Summary: strings.TrimSpace(request.Summary),
		CreatedAt: now, UpdatedAt: now,
	}
	event, err := m.agentRepo.CreateSession(r.Context(), session, agent.AgentEventDraft{
		ID: eventID, ProjectID: project, SessionID: sessionID, EventType: "session.started",
		SchemaVersion: 1, ActorKind: agent.EventActorHuman, ActorID: actorID,
		Payload: json.RawMessage(`{}`), OccurredAt: now,
	})
	if err != nil {
		writeAgentOperationError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.agent.session.create", "agent_session", session.ID, "创建 Agent Session", map[string]any{"profile_id": profile.ID})
	httpapi.WriteOK(w, r, map[string]any{"session": session, "event": event})
}

type submitRunRequest struct {
	SessionID string `json:"session_id"`
	Prompt    string `json:"prompt"`
}

func (m *Module) submitRun(w http.ResponseWriter, r *http.Request) {
	project, ok := m.requireProject(w, r)
	if !ok {
		return
	}
	if m.runTasks == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AGENT_UNAVAILABLE", "Agent 运行服务未就绪")
		return
	}
	var request submitRunRequest
	if !decodeJSONBody(w, r, &request) {
		return
	}
	principal := principalFromContext(r.Context())
	if principal == nil || principal.User == nil {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "AUTH_REQUIRED", "请先登录")
		return
	}
	submission, err := m.runTasks.Submit(r.Context(), agenttask.SubmitRequest{
		ProjectID: project, SessionID: strings.TrimSpace(request.SessionID), Prompt: request.Prompt,
		InitiatorKind: agent.EventActorHuman, InitiatorID: principal.User.Username,
	})
	if err != nil {
		writeAgentOperationError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.agent.run.submit", "agent_run", submission.RunID, "提交 Agent Run", map[string]any{"task_no": submission.TaskNo, "session_id": request.SessionID})
	httpapi.WriteOK(w, r, map[string]any{"task_no": submission.TaskNo, "run_id": submission.RunID})
}

func (m *Module) listRuns(w http.ResponseWriter, r *http.Request) {
	project, ok := m.requireProject(w, r)
	if !ok {
		return
	}
	if m.agentRepo == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AGENT_UNAVAILABLE", "Agent 仓储未就绪")
		return
	}
	sessionID := strings.TrimSpace(r.URL.Query().Get("session_id"))
	if sessionID == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "session_id 不能为空")
		return
	}
	limit, ok := parseLimit(r.URL.Query().Get("limit"))
	if !ok {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "limit 必须是 1 到 200 的整数")
		return
	}
	links, err := m.agentRepo.ListTaskLinks(r.Context(), project, sessionID, limit)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_AGENT_STORAGE_FAILED", "读取 Agent Run 失败")
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": links})
}

func (m *Module) getRun(w http.ResponseWriter, r *http.Request) {
	project, ok := m.requireProject(w, r)
	if !ok {
		return
	}
	if m.agentRepo == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AGENT_UNAVAILABLE", "Agent 仓储未就绪")
		return
	}
	taskNo := strings.TrimSpace(r.PathValue("taskNo"))
	if taskNo == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "taskNo 不能为空")
		return
	}
	link, err := m.agentRepo.GetTaskLinkByTaskNo(r.Context(), taskNo)
	if err != nil {
		writeAgentOperationError(w, r, err)
		return
	}
	if link.ProjectID != project {
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_AGENT_NOT_FOUND", "Agent Run 不存在")
		return
	}
	events, err := m.agentRepo.ListEventsByCorrelationID(r.Context(), link.ProjectID, link.SessionID, link.RunID, 200)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "SITECREATOR_AGENT_STORAGE_FAILED", "读取 Agent Run 事件失败")
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"link": link, "events": events})
}

func (m *Module) retryRun(w http.ResponseWriter, r *http.Request) {
	project, ok := m.requireProject(w, r)
	if !ok {
		return
	}
	if m.runTasks == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "SITECREATOR_AGENT_UNAVAILABLE", "Agent 运行服务未就绪")
		return
	}
	taskNo := strings.TrimSpace(r.PathValue("taskNo"))
	if taskNo == "" {
		httpapi.WriteError(w, r, http.StatusBadRequest, "SITECREATOR_REQUEST_INVALID", "taskNo 不能为空")
		return
	}
	principal := principalFromContext(r.Context())
	if principal == nil || principal.User == nil {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "AUTH_REQUIRED", "请先登录")
		return
	}
	submission, err := m.runTasks.Retry(r.Context(), agenttask.RetryRequest{
		ProjectID: project, TaskNo: taskNo,
		InitiatorKind: agent.EventActorHuman, InitiatorID: principal.User.Username,
	})
	if err != nil {
		writeAgentOperationError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.agent.run.retry", "agent_run", submission.RunID, "重试 Agent Run", map[string]any{"previous_task_no": taskNo, "task_no": submission.TaskNo})
	httpapi.WriteOK(w, r, map[string]any{"task_no": submission.TaskNo, "run_id": submission.RunID})
}

func parseLimit(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultRunListLimit, true
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > maxRunListLimit {
		return 0, false
	}
	return value, true
}

func writeAgentOperationError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, agent.ErrNotFound):
		httpapi.WriteError(w, r, http.StatusNotFound, "SITECREATOR_AGENT_NOT_FOUND", "Agent 资源不存在")
	case errors.Is(err, agent.ErrConflict), errors.Is(err, easytasks.ErrBusyPersist):
		httpapi.WriteError(w, r, http.StatusConflict, "SITECREATOR_AGENT_CONFLICT", "Agent 资源状态冲突或已有运行中的任务")
	default:
		httpapi.WriteError(w, r, http.StatusUnprocessableEntity, "SITECREATOR_AGENT_OPERATION_REJECTED", "Agent 操作被拒绝")
	}
}

func (m *Module) recordAudit(ctx context.Context, r *http.Request, action, targetType, targetID, summary string, detail map[string]any) {
	principal := principalFromContext(r.Context())
	if principal == nil || principal.User == nil || m.audit == nil {
		return
	}
	event := audit.Event{
		ActorID:    &principal.User.ID,
		ActorName:  principal.User.Username,
		Action:     action,
		Outcome:    audit.OutcomeSuccess,
		TargetType: targetType,
		TargetID:   targetID,
		Summary:    summary,
		IP:         requestIP(r),
		UserAgent:  r.UserAgent(),
		RequestID:  httpapi.RequestIDFrom(r),
	}
	if len(detail) > 0 {
		if encoded, err := json.Marshal(detail); err == nil {
			event.DetailJSON = string(encoded)
		}
	}
	_ = m.audit.Record(ctx, event)
}

func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
